// Phase 1: sign in with the one-time token from the QR code, then for each
// picked file: hash it (BLAKE3, in a worker) → ask the computer whether it
// already has it → upload only what is missing, with resumable (tus) uploads.
//
// Phones suspend pages that are locked or in the background, which breaks
// uploads in flight. When the page comes back (or the network does), stalled
// uploads are restarted from the server's offset and network failures are
// retried automatically.

import type { Upload } from 'tus-js-client';
import { ApiError, checkFiles, getStatus, type CheckFile } from './api';
import { createHasher } from './hasher';
import { createBatcher, createLimiter } from './queue';
import { startUpload } from './upload';

type State = 'waiting' | 'hashing' | 'checking' | 'queued' | 'uploading' | 'done' | 'skipped' | 'failed';

interface Item {
  file: File;
  state: State;
  /** 0–100 for the current phase (hashing or uploading). */
  percent: number;
  hash: string;
  note: string;
  row: Row;
  /** The running tus upload, while uploading. */
  tus?: Upload;
  /** Last time the upload made progress (ms since epoch). */
  lastActivity: number;
  /** Failed for a reason that retrying may fix (network, server busy). */
  retryable: boolean;
}

/** When the page returns to the foreground, restart uploads idle this long. */
const RESUME_IDLE_MS = 5_000;
/** While visible, restart an upload that made no progress for this long. */
const STALL_MS = 60_000;

interface Row {
  li: HTMLLIElement;
  status: HTMLSpanElement;
  progress: HTMLProgressElement;
  retry: HTMLButtonElement;
}

/** The spec allows hashing 1–2 files and uploading 2–3 at a time. */
const HASH_CONCURRENCY = 2;
const UPLOAD_CONCURRENCY = 3;

const items: Item[] = [];
/** First item seen per hash, to skip the same content picked twice. */
const byHash = new Map<string, Item>();
let busy = 0;
let nextRowId = 0;

const hasher = createHasher(HASH_CONCURRENCY);
const uploadSlot = createLimiter(UPLOAD_CONCURRENCY);
const checkHash = createBatcher<Item, boolean>(
  async (batch) => {
    const needed = await checkFiles(batch.map(toCheckFile));
    return batch.map((item) => needed.has(item.hash));
  },
  { maxSize: 50, delayMs: 300 },
);

const listEl = mustGet<HTMLUListElement>('files');
const summaryEl = mustGet<HTMLParagraphElement>('summary');
const connectionEl = mustGet<HTMLParagraphElement>('connection');
const keepAwakeEl = mustGet<HTMLParagraphElement>('keep-awake');
const pickerButtons = [
  wirePicker('pick-media', 'input-media'),
  wirePicker('pick-any', 'input-any'),
];

void connect();
wireResume();

// ---- sign-in ---------------------------------------------------------------

async function connect(): Promise<void> {
  const params = new URLSearchParams(location.search);
  const token = params.get('t') ?? '';
  if (params.has('t')) {
    // Remove the one-time token from the address bar and history right away.
    params.delete('t');
    const query = params.toString();
    history.replaceState(null, '', `${location.pathname}${query ? `?${query}` : ''}${location.hash}`);
  }

  let res: Response;
  try {
    // An empty token is fine: a page reload is signed in by its session cookie.
    res = await fetch('/api/session', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ token }),
    });
  } catch {
    setConnection('error', '連不上電腦。請確認手機和電腦在同一個網路，而且電腦上的 DropAnything 還開著。');
    return;
  }

  if (res.ok) {
    setConnection('ok', '已連線，可以選擇檔案。');
    for (const button of pickerButtons) button.disabled = false;
    void showEarlierProgress();
  } else if (res.status === 401) {
    setConnection('error', 'QR code 已失效，請重新掃描電腦上的 QR code。');
  } else {
    setConnection('error', `連線失敗（${res.status}），請重新掃描電腦上的 QR code。`);
  }
}

function setConnection(state: 'ok' | 'error', message: string): void {
  connectionEl.dataset.state = state;
  connectionEl.textContent = message;
}

/** After a page reload the list is empty; say what this session already did. */
async function showEarlierProgress(): Promise<void> {
  try {
    const status = await getStatus();
    if (status.stored + status.skipped + status.failed === 0) return;
    const parts = [`電腦已收到 ${status.stored} 個`, `跳過 ${status.skipped} 個`];
    if (status.failed > 0) parts.push(`失敗 ${status.failed} 個`);
    setConnection('ok', `已連線，可以選擇檔案。這次連線${parts.join('、')}。`);
  } catch {
    // Purely informational; ignore.
  }
}

// ---- resuming after the phone was locked or offline --------------------------

function wireResume(): void {
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') resumeAll();
  });
  window.addEventListener('online', resumeAll);
  // Coming back from the back/forward cache restores the page without reloading it.
  window.addEventListener('pageshow', (event) => {
    if (event.persisted) resumeAll();
  });
  // A connection can also hang silently while the page stays visible.
  setInterval(() => {
    if (document.visibilityState === 'visible') restartStalled(STALL_MS);
  }, 15_000);
}

function resumeAll(): void {
  restartStalled(RESUME_IDLE_MS);
  for (const item of items) {
    if (item.state === 'failed' && item.retryable) retry(item);
  }
}

/** Restarts uploads that made no progress for `idleMs`; tus continues from the server's offset. */
function restartStalled(idleMs: number): void {
  const now = Date.now();
  for (const item of items) {
    const upload = item.tus;
    if (item.state !== 'uploading' || !upload || now - item.lastActivity < idleMs) continue;
    item.lastActivity = now;
    // abort() also cancels a pending retry timer, so start() runs right away.
    void upload.abort().finally(() => upload.start());
  }
}

// ---- picking ---------------------------------------------------------------

function wirePicker(buttonId: string, inputId: string): HTMLButtonElement {
  const button = mustGet<HTMLButtonElement>(buttonId);
  const input = mustGet<HTMLInputElement>(inputId);
  button.addEventListener('click', () => input.click());
  input.addEventListener('change', () => {
    const files = Array.from(input.files ?? []);
    // Reset so picking the same files again still fires `change`.
    input.value = '';
    if (files.length > 0) addFiles(files);
  });
  return button;
}

function addFiles(files: File[]): void {
  const fragment = document.createDocumentFragment();
  const added: Item[] = [];
  for (const file of files) {
    const item: Item = {
      file,
      state: 'waiting',
      percent: 0,
      hash: '',
      note: '',
      row: createRow(file),
      lastActivity: 0,
      retryable: false,
    };
    item.row.retry.addEventListener('click', () => retry(item));
    items.push(item);
    added.push(item);
    fragment.append(item.row.li);
  }
  // One DOM insertion for the whole batch keeps 1000-file picks responsive.
  listEl.append(fragment);
  for (const item of added) {
    render(item);
    void process(item);
  }
  updateSummary();
}

// ---- pipeline --------------------------------------------------------------

/** Takes one item from wherever it is to done / skipped / failed. */
async function process(item: Item): Promise<void> {
  setBusy(+1);
  try {
    if (!item.hash) {
      item.hash = await hasher.hash(item.file, (done, total) => {
        if (item.state !== 'hashing') setState(item, 'hashing');
        setPercent(item, total > 0 ? done / total : 1);
      });
    }

    const first = byHash.get(item.hash);
    if (first && first !== item && first.state !== 'failed') {
      item.note = '和清單中另一個檔案內容相同';
      setState(item, 'skipped');
      return;
    }
    byHash.set(item.hash, item);

    setState(item, 'checking');
    if (!(await checkHash(item))) {
      item.note = '電腦上已經有了';
      setState(item, 'skipped');
      return;
    }

    setState(item, 'queued');
    const duplicate = await uploadSlot(() => upload(item));
    if (duplicate) item.note = '電腦上已經有了';
    setState(item, duplicate ? 'skipped' : 'done');
  } catch (err) {
    if (err instanceof UploadError) {
      item.note = err.message;
      item.retryable = err.retryable;
    } else if (err instanceof ApiError) {
      item.note = err.message;
      item.retryable = err.status === 0 || err.status >= 500;
    } else {
      item.note = '處理失敗';
      item.retryable = false;
    }
    setState(item, 'failed');
  } finally {
    setBusy(-1);
  }
}

class UploadError extends Error {
  constructor(
    message: string,
    readonly retryable: boolean,
  ) {
    super(message);
  }
}

function upload(item: Item): Promise<boolean> {
  item.lastActivity = Date.now();
  setState(item, 'uploading');
  return new Promise<boolean>((resolve, reject) => {
    startUpload(item.file, item.hash, {
      onProgress: (sent, total) => {
        item.lastActivity = Date.now();
        setPercent(item, total > 0 ? sent / total : 1);
      },
      onSuccess: resolve,
      onError: (message, retryable) => reject(new UploadError(message, retryable)),
    }).then(
      (tus) => (item.tus = tus),
      () => reject(new UploadError('無法開始上傳', true)),
    );
  }).finally(() => {
    item.tus = undefined;
  });
}

function retry(item: Item): void {
  if (item.state !== 'failed') return;
  item.note = '';
  item.retryable = false;
  setState(item, 'waiting');
  void process(item);
}

function setState(item: Item, state: State): void {
  item.state = state;
  item.percent = 0;
  render(item);
  updateSummary();
}

function setPercent(item: Item, fraction: number): void {
  const percent = Math.floor(fraction * 100);
  // Touch the DOM only when the visible number changes.
  if (percent === item.percent) return;
  item.percent = percent;
  render(item);
}

function setBusy(delta: number): void {
  busy += delta;
  keepAwakeEl.hidden = busy === 0;
}

function toCheckFile(item: Item): CheckFile {
  return {
    hash: item.hash,
    size: item.file.size,
    name: item.file.name,
    mime: item.file.type,
    lastModified: item.file.lastModified,
  };
}

// ---- rendering -------------------------------------------------------------

function createRow(file: File): Row {
  const li = document.createElement('li');
  li.className = 'file';

  const name = document.createElement('span');
  name.className = 'file-name';
  name.id = `file-${nextRowId++}`;
  name.textContent = file.name;

  const status = document.createElement('span');
  status.className = 'file-status';

  const progress = document.createElement('progress');
  progress.className = 'file-progress';
  progress.max = 100;
  progress.setAttribute('aria-labelledby', name.id);

  const meta = document.createElement('span');
  meta.className = 'file-meta';
  meta.textContent = [
    file.type || '未知類型',
    formatBytes(file.size),
    new Date(file.lastModified).toLocaleString('zh-TW'),
  ].join(' · ');

  const retry = document.createElement('button');
  retry.type = 'button';
  retry.className = 'file-retry';
  retry.textContent = '重傳';
  retry.setAttribute('aria-describedby', name.id);

  li.append(name, status, progress, meta, retry);
  return { li, status, progress, retry };
}

const STATUS_TEXT: Record<State, string> = {
  waiting: '等待',
  hashing: '計算中',
  checking: '檢查中',
  queued: '等待上傳',
  uploading: '上傳中',
  done: '完成',
  skipped: '跳過',
  failed: '失敗',
};

function render(item: Item): void {
  const { row, state } = item;
  const withPercent = state === 'hashing' || state === 'uploading';
  row.li.dataset.state = state;
  row.status.textContent =
    withPercent ? `${STATUS_TEXT[state]} ${item.percent}%`
    : item.note ? `${STATUS_TEXT[state]}：${item.note}`
    : STATUS_TEXT[state];
  row.progress.hidden = !withPercent;
  row.progress.value = item.percent;
  row.retry.hidden = state !== 'failed';
}

function updateSummary(): void {
  const counts = { done: 0, skipped: 0, failed: 0, pending: 0 };
  let total = 0;
  for (const item of items) {
    total += item.file.size;
    if (item.state === 'done' || item.state === 'skipped' || item.state === 'failed') counts[item.state]++;
    else counts.pending++;
  }
  const parts = [`已選 ${items.length} 個檔案，共 ${formatBytes(total)}`, `完成 ${counts.done}`];
  if (counts.skipped > 0) parts.push(`跳過 ${counts.skipped}`);
  if (counts.pending > 0) parts.push(`剩下 ${counts.pending}`);
  if (counts.failed > 0) parts.push(`失敗 ${counts.failed}`);
  summaryEl.textContent = parts.join('，');
}

function formatBytes(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${value.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`;
}

function mustGet<T extends HTMLElement>(id: string): T {
  const el = document.getElementById(id);
  if (!el) throw new Error(`missing #${id}`);
  return el as T;
}
