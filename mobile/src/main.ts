// Phase 1: sign in with the one-time token from the QR code, then for each
// picked file: hash it (BLAKE3, in a worker) → ask the computer whether it
// already has it → upload only what is missing, with resumable (tus) uploads.
//
// Phones suspend pages that are locked or in the background, which breaks
// uploads in flight. When the page comes back (or the network does), stalled
// uploads are restarted from the server's offset and network failures are
// retried automatically.
//
// Rendering lives in view.ts; this module owns the pipeline and its state.

import type { Upload } from 'tus-js-client';
import { ApiError, checkFiles, getStatus, type CheckFile } from './api';
import { createHasher } from './hasher';
import { createBatcher, createLimiter } from './queue';
import { startUpload } from './upload';
import * as view from './view';
import type { State } from './view';

interface Item {
  file: File;
  state: State;
  /** 0–100 for the current phase (hashing or uploading). */
  percent: number;
  hash: string;
  note: string;
  row: view.Row;
  /** The running tus upload, while uploading. */
  tus?: Upload;
  /** Last time the upload made progress (ms since epoch). */
  lastActivity: number;
  /** Failed for a reason that retrying may fix (network, server busy). */
  retryable: boolean;
}

/** The spec allows hashing 1–2 files and uploading 2–3 at a time. */
const HASH_CONCURRENCY = 2;
const UPLOAD_CONCURRENCY = 3;
/** When the page returns to the foreground, restart uploads idle this long. */
const RESUME_IDLE_MS = 5_000;
/** While visible, restart an upload that made no progress for this long. */
const STALL_MS = 60_000;

const items: Item[] = [];
/** First item seen per hash, to skip the same content picked twice. */
const byHash = new Map<string, Item>();
let busy = 0;
let lastPhase: view.Phase | undefined;
let summaryQueued = false;

const hasher = createHasher(HASH_CONCURRENCY);
const uploadSlot = createLimiter(UPLOAD_CONCURRENCY);
const checkHash = createBatcher<Item, boolean>(
  async (batch) => {
    const needed = await checkFiles(batch.map(toCheckFile));
    return batch.map((item) => needed.has(item.hash));
  },
  { maxSize: 50, delayMs: 300 },
);

wirePickers();
wireResume();
void connect();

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

  view.setConnection('connecting', '連線中');
  let res: Response;
  try {
    // An empty token is fine: a page reload is signed in by its session cookie.
    res = await fetch('/api/session', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ token }),
    });
  } catch {
    view.setConnection('error', '未連線');
    view.showError(
      '連不上電腦',
      '請確認手機和電腦在同一個網路，而且電腦上的 DropAnything 還開著。',
      () => {
        view.hideError();
        void connect();
      },
    );
    return;
  }

  if (res.ok) {
    view.setConnection('ok', '已連線');
    view.hideError();
    view.enablePickers(true);
    void showEarlierProgress();
  } else {
    view.setConnection('error', '未連線');
    view.showError(
      res.status === 401 ? 'QR code 已失效' : '無法連線',
      '請重新掃描電腦上顯示的 QR code。',
    );
  }
}

/** After a page reload the list is empty; say what this session already did. */
async function showEarlierProgress(): Promise<void> {
  try {
    const status = await getStatus();
    const received = status.stored + status.skipped;
    if (received > 0) view.showEarlier(`這次連線已處理 ${received} 個檔案`);
  } catch {
    // Purely informational; ignore.
  }
}

// ---- picking ---------------------------------------------------------------

function wirePickers(): void {
  const inputs = {
    media: document.getElementById('input-media') as HTMLInputElement,
    any: document.getElementById('input-any') as HTMLInputElement,
  };
  for (const input of Object.values(inputs)) {
    input.addEventListener('change', () => {
      const files = Array.from(input.files ?? []);
      // Reset so picking the same files again still fires `change`.
      input.value = '';
      if (files.length > 0) addFiles(files);
    });
  }
  for (const button of document.querySelectorAll<HTMLButtonElement>('[data-pick]')) {
    const input = button.dataset.pick === 'media' ? inputs.media : inputs.any;
    button.addEventListener('click', () => input.click());
  }
}

function addFiles(files: File[]): void {
  const added = files.map((file) => {
    const item: Item = {
      file,
      state: 'waiting',
      percent: 0,
      hash: '',
      note: '',
      row: view.createRow(file, () => retry(item)),
      lastActivity: 0,
      retryable: false,
    };
    return item;
  });
  items.push(...added);
  view.appendRows(added.map((item) => item.row));
  for (const item of added) {
    renderItem(item);
    void process(item);
  }
  scheduleSummary();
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
      // Once the first copy is on the computer, that is what the user cares about.
      item.note = first.state === 'done' || first.state === 'skipped' ? '電腦上已經有了' : '和另一個檔案內容相同';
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

function retryAllFailed(): void {
  for (const item of items) retry(item);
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
    const tus = item.tus;
    if (item.state !== 'uploading' || !tus || now - item.lastActivity < idleMs) continue;
    item.lastActivity = now;
    // abort() also cancels a pending retry timer, so start() runs right away.
    void tus.abort().finally(() => tus.start());
  }
}

// ---- state → view ------------------------------------------------------------

function setState(item: Item, state: State): void {
  item.state = state;
  item.percent = 0;
  renderItem(item);
  scheduleSummary();
}

function setPercent(item: Item, fraction: number): void {
  const percent = Math.floor(fraction * 100);
  // Touch the DOM only when the visible number changes.
  if (percent === item.percent) return;
  item.percent = percent;
  renderItem(item);
  if (item.state === 'uploading') scheduleSummary();
}

function setBusy(delta: number): void {
  busy += delta;
  scheduleSummary();
}

function renderItem(item: Item): void {
  view.renderRow(item.row, { state: item.state, percent: item.percent, note: item.note, size: item.file.size });
}

/** Coalesces summary updates to at most one per frame. */
function scheduleSummary(): void {
  if (summaryQueued) return;
  summaryQueued = true;
  requestAnimationFrame(() => {
    summaryQueued = false;
    const summary = summarize();
    view.renderSummary(summary, retryAllFailed);
    announcePhase(summary);
  });
}

function summarize(): view.Summary {
  const s: view.Summary = {
    total: items.length,
    done: 0,
    skipped: 0,
    failed: 0,
    pending: 0,
    bytesDone: 0,
    bytesTotal: 0,
    busy: busy > 0,
  };
  for (const item of items) {
    const size = item.file.size;
    s.bytesTotal += size;
    if (item.state === 'done' || item.state === 'skipped') {
      s[item.state]++;
      s.bytesDone += size;
    } else if (item.state === 'failed') {
      s.failed++;
    } else {
      s.pending++;
      if (item.state === 'uploading') s.bytesDone += (size * item.percent) / 100;
    }
  }
  return s;
}

function announcePhase(s: view.Summary): void {
  const phase = view.phaseOf(s);
  if (s.total === 0 || phase === lastPhase) return;
  lastPhase = phase;
  if (phase === 'active') view.announce(`開始傳送 ${s.pending} 個檔案`);
  else if (phase === 'done') view.announce(`全部完成，已傳送 ${s.done} 個，略過 ${s.skipped} 個`);
  else view.announce(`${s.failed} 個檔案沒有傳成功`);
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
