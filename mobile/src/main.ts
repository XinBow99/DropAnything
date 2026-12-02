// Phase 1: sign in with the one-time token from the QR code, then pick files
// and upload them to the computer with resumable (tus) uploads, a few at a
// time. Hashing and dedup come in the next step.

import { startUpload } from './upload';

type State = 'waiting' | 'uploading' | 'done' | 'failed';

interface Item {
  file: File;
  state: State;
  percent: number;
  error: string;
  row: Row;
}

interface Row {
  li: HTMLLIElement;
  status: HTMLSpanElement;
  progress: HTMLProgressElement;
  retry: HTMLButtonElement;
}

/** Uploads running at once; the spec allows 2–3. */
const MAX_UPLOADS = 3;

const items: Item[] = [];
const queue: Item[] = [];
let active = 0;
let nextRowId = 0;

const listEl = mustGet<HTMLUListElement>('files');
const summaryEl = mustGet<HTMLParagraphElement>('summary');
const connectionEl = mustGet<HTMLParagraphElement>('connection');
const keepAwakeEl = mustGet<HTMLParagraphElement>('keep-awake');
const pickerButtons = [
  wirePicker('pick-media', 'input-media'),
  wirePicker('pick-any', 'input-any'),
];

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
    const item: Item = { file, state: 'waiting', percent: 0, error: '', row: createRow(file) };
    item.row.retry.addEventListener('click', () => retry(item));
    items.push(item);
    added.push(item);
    fragment.append(item.row.li);
  }
  // One DOM insertion for the whole batch keeps 1000-file picks responsive.
  listEl.append(fragment);
  for (const item of added) {
    render(item);
    queue.push(item);
  }
  updateSummary();
  pump();
}

// ---- upload queue ----------------------------------------------------------

function pump(): void {
  while (active < MAX_UPLOADS && queue.length > 0) {
    const item = queue.shift()!;
    active++;
    updateKeepAwake();
    void run(item).finally(() => {
      active--;
      updateKeepAwake();
      pump();
    });
  }
}

function run(item: Item): Promise<void> {
  setState(item, 'uploading');
  return new Promise((resolve) => {
    const fail = (message: string): void => {
      item.error = message;
      setState(item, 'failed');
      resolve();
    };
    startUpload(item.file, {
      onProgress(sent, total) {
        const percent = total > 0 ? Math.floor((sent / total) * 100) : 100;
        // Touch the DOM only when the visible number changes.
        if (percent !== item.percent) {
          item.percent = percent;
          render(item);
        }
      },
      onSuccess() {
        setState(item, 'done');
        resolve();
      },
      onError: fail,
    }).catch(() => fail('無法開始上傳'));
  });
}

function retry(item: Item): void {
  if (item.state !== 'failed') return;
  item.error = '';
  item.percent = 0;
  setState(item, 'waiting');
  queue.push(item);
  pump();
}

function setState(item: Item, state: State): void {
  item.state = state;
  render(item);
  updateSummary();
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
  uploading: '上傳中',
  done: '完成',
  failed: '失敗',
};

function render(item: Item): void {
  const { row, state } = item;
  row.li.dataset.state = state;
  row.status.textContent = state === 'uploading' ? `上傳中 ${item.percent}%` : STATUS_TEXT[state];
  row.progress.hidden = state !== 'uploading';
  row.progress.value = item.percent;
  row.retry.hidden = state !== 'failed';
  if (state === 'failed') {
    row.status.textContent = `失敗：${item.error}`;
  }
}

function updateSummary(): void {
  const counts: Record<State, number> = { waiting: 0, uploading: 0, done: 0, failed: 0 };
  let total = 0;
  for (const item of items) {
    counts[item.state]++;
    total += item.file.size;
  }
  const parts = [`已選 ${items.length} 個檔案，共 ${formatBytes(total)}`, `完成 ${counts.done}`];
  if (counts.uploading + counts.waiting > 0) parts.push(`剩下 ${counts.uploading + counts.waiting}`);
  if (counts.failed > 0) parts.push(`失敗 ${counts.failed}`);
  summaryEl.textContent = parts.join('，');
}

function updateKeepAwake(): void {
  keepAwakeEl.hidden = active === 0;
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
