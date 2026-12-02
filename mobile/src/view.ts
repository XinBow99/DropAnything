// All DOM rendering for the page. main.ts decides *what* to show; this module
// decides *how*. Markup lives in index.html (including the row <template>);
// most visual states are switched by CSS from data-* attributes.

import { formatBytes, kindOf, splitName } from './format';

export type State = 'waiting' | 'hashing' | 'checking' | 'queued' | 'uploading' | 'done' | 'skipped' | 'failed';

export interface RowData {
  state: State;
  /** 0–100 for the current phase (hashing or uploading). */
  percent: number;
  /** Why it was skipped or failed. */
  note: string;
  size: number;
}

export interface Row {
  li: HTMLLIElement;
  meta: HTMLElement;
  progress: HTMLProgressElement;
}

export interface Summary {
  total: number;
  done: number;
  skipped: number;
  failed: number;
  pending: number;
  bytesDone: number;
  bytesTotal: number;
  /** Something is hashing or uploading right now. */
  busy: boolean;
}

const STATUS_TEXT: Record<State, string> = {
  waiting: '等待中',
  hashing: '準備中',
  checking: '檢查中',
  queued: '排隊中',
  uploading: '上傳中',
  done: '已傳送',
  skipped: '已略過',
  failed: '失敗',
};

const el = {
  connection: byId('connection'),
  connectionText: byId('connection-text'),
  emptyView: byId('empty-view'),
  errorView: byId('error-view'),
  errorTitle: byId('error-title'),
  errorBody: byId('error-body'),
  errorRetry: byId<HTMLButtonElement>('error-retry'),
  earlier: byId('earlier'),
  transferView: byId('transfer-view'),
  bottomBar: byId('bottom-bar'),
  summary: byId('summary'),
  summaryTitle: byId('summary-title-text'),
  summaryCount: byId('summary-count'),
  summaryBar: byId<HTMLProgressElement>('summary-bar'),
  summaryDetail: byId('summary-detail'),
  keepAwake: byId('keep-awake'),
  retryAll: byId<HTMLButtonElement>('retry-all'),
  files: byId<HTMLUListElement>('files'),
  announcer: byId('announcer'),
  rowTemplate: byId<HTMLTemplateElement>('row-template'),
};

// ---- connection ------------------------------------------------------------

export function setConnection(state: 'connecting' | 'ok' | 'error', text: string): void {
  el.connection.dataset.state = state;
  el.connectionText.textContent = text;
}

export function enablePickers(enabled: boolean): void {
  for (const button of document.querySelectorAll<HTMLButtonElement>('[data-pick]')) {
    button.disabled = !enabled;
  }
}

/** Replaces the page with an explanation; `onRetry` adds a reconnect button. */
export function showError(title: string, body: string, onRetry?: () => void): void {
  el.errorTitle.textContent = title;
  el.errorBody.textContent = body;
  el.errorRetry.hidden = !onRetry;
  el.errorRetry.onclick = onRetry ?? null;
  el.emptyView.hidden = true;
  el.transferView.hidden = true;
  el.bottomBar.hidden = true;
  el.errorView.hidden = false;
}

export function hideError(): void {
  el.errorView.hidden = true;
  el.emptyView.hidden = el.files.childElementCount > 0;
}

/** Shown on the start screen after a reload, e.g. "這次連線已傳送 12 個檔案". */
export function showEarlier(text: string): void {
  el.earlier.textContent = text;
  el.earlier.hidden = text === '';
}

// ---- file rows -------------------------------------------------------------

export function appendRows(rows: Row[]): void {
  const fragment = document.createDocumentFragment();
  for (const row of rows) fragment.append(row.li);
  // One DOM insertion for the whole batch keeps 1000-file picks responsive.
  el.files.append(fragment);
}

export function createRow(file: File, onRetry: () => void): Row {
  const li = el.rowTemplate.content.firstElementChild!.cloneNode(true) as HTMLLIElement;
  const ref = <T extends Element>(name: string) => li.querySelector(`[data-ref="${name}"]`) as T;

  const { base, ext } = splitName(file.name);
  ref<HTMLElement>('base').textContent = base;
  ref<HTMLElement>('ext').textContent = ext;
  li.dataset.kind = kindOf(file.name, file.type);

  const progress = ref<HTMLProgressElement>('progress');
  progress.setAttribute('aria-label', file.name);

  const retry = ref<HTMLButtonElement>('retry');
  retry.setAttribute('aria-label', `重試 ${file.name}`);
  retry.addEventListener('click', onRetry);

  return { li, meta: ref<HTMLElement>('meta'), progress };
}

export function renderRow(row: Row, data: RowData): void {
  row.li.dataset.state = data.state;
  row.progress.value = data.percent;

  let status = STATUS_TEXT[data.state];
  if (data.state === 'hashing' || data.state === 'uploading') status += ` ${data.percent}%`;
  else if ((data.state === 'skipped' || data.state === 'failed') && data.note) status = data.note;
  row.meta.textContent = `${formatBytes(data.size)} · ${status}`;
}

// ---- summary ---------------------------------------------------------------

export type Phase = 'active' | 'done' | 'failed';

export function phaseOf(s: Summary): Phase {
  if (s.pending > 0) return 'active';
  return s.failed > 0 ? 'failed' : 'done';
}

export function renderSummary(s: Summary, onRetryAll: () => void): void {
  if (s.total === 0) return;
  el.emptyView.hidden = true;
  el.transferView.hidden = false;
  el.bottomBar.hidden = false;

  const phase = phaseOf(s);
  el.summary.dataset.phase = phase;
  el.summaryTitle.textContent =
    phase === 'active' ? '傳送中' : phase === 'done' ? '全部完成' : `${s.failed} 個檔案沒有傳成功`;
  el.summaryCount.textContent = `${s.done + s.skipped} / ${s.total}`;
  el.summaryBar.value = s.bytesTotal > 0 ? Math.round((s.bytesDone / s.bytesTotal) * 1000) : phase === 'active' ? 0 : 1000;

  if (phase === 'active') {
    el.summaryDetail.textContent = `${formatBytes(s.bytesDone)} / ${formatBytes(s.bytesTotal)}`;
  } else {
    const parts = [`已傳送 ${s.done} 個`];
    if (s.skipped > 0) parts.push(`略過 ${s.skipped} 個（電腦上已有或重複選取）`);
    el.summaryDetail.textContent = parts.join('，');
  }

  el.keepAwake.hidden = !s.busy;
  el.retryAll.hidden = s.failed === 0;
  el.retryAll.textContent = `重試 ${s.failed} 個失敗的檔案`;
  el.retryAll.onclick = onRetryAll;
}

/** Politely tells screen readers about a milestone (not every percent). */
export function announce(text: string): void {
  el.announcer.textContent = text;
}

// ---- helpers ---------------------------------------------------------------

function byId<T extends HTMLElement = HTMLElement>(id: string): T {
  const found = document.getElementById(id);
  if (!found) throw new Error(`missing #${id}`);
  return found as T;
}
