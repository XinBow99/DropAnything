// Phase 1: sign in with the one-time token from the QR code, then pick files
// and list what the browser actually hands us (name, MIME type, size,
// lastModified). Hashing and uploading come in later steps; this list already
// shows whether iOS converted HEIC to JPEG.

interface Picked {
  file: File;
  status: string;
}

const picked: Picked[] = [];

const listEl = mustGet<HTMLUListElement>('files');
const summaryEl = mustGet<HTMLParagraphElement>('summary');
const connectionEl = mustGet<HTMLParagraphElement>('connection');
const pickerButtons = [
  wirePicker('pick-media', 'input-media'),
  wirePicker('pick-any', 'input-any'),
];

void connect();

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
  for (const file of files) {
    const item: Picked = { file, status: '等待' };
    picked.push(item);
    fragment.append(renderRow(item));
  }
  // One DOM insertion for the whole batch keeps 1000-file picks responsive.
  listEl.append(fragment);
  updateSummary();
}

function renderRow({ file, status }: Picked): HTMLLIElement {
  const li = document.createElement('li');
  li.className = 'file';

  const name = document.createElement('span');
  name.className = 'file-name';
  name.textContent = file.name;

  const statusEl = document.createElement('span');
  statusEl.className = 'file-status';
  statusEl.textContent = status;

  const meta = document.createElement('span');
  meta.className = 'file-meta';
  meta.textContent = [
    file.type || '未知類型',
    formatBytes(file.size),
    new Date(file.lastModified).toLocaleString('zh-TW'),
  ].join(' · ');

  li.append(name, statusEl, meta);
  return li;
}

function updateSummary(): void {
  const total = picked.reduce((sum, p) => sum + p.file.size, 0);
  summaryEl.textContent = `已選 ${picked.length} 個檔案，共 ${formatBytes(total)}`;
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
