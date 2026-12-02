// The page's side of smart sorting: owns the worker (started on demand, stopped
// when idle so the model does not keep GPU memory) and works through the photos
// the Go side has queued.

import { api, errorText, type Label } from '../lib/api';
import type { Decision } from './match';
import type { LabelRefs, Reply, Request, Results } from './protocol';

const IDLE_MS = 2 * 60_000;
/** Loading the model can take long on a slow disk or GPU. */
const LOAD_TIMEOUT_MS = 3 * 60_000;
const JOB_TIMEOUT_MS = 60_000;
/** Larger "photos" are not worth reading into memory. */
const MAX_PHOTO_BYTES = 150 << 20;

let worker: Worker | undefined;
let nextId = 1;
let idleTimer: ReturnType<typeof setTimeout> | undefined;
const waiting = new Map<number, (reply: Reply) => void>();

function stopWorker(reason: string): void {
  clearTimeout(idleTimer);
  worker?.terminate();
  worker = undefined;
  for (const [id, done] of [...waiting]) done({ id, ok: false, error: reason });
}

function send<T extends Request['type']>(request: Extract<Request, { type: T }>, timeout = JOB_TIMEOUT_MS): Promise<Results[T]> {
  clearTimeout(idleTimer);
  if (!worker) {
    worker = new Worker(new URL('./worker.ts', import.meta.url), { type: 'module' });
    worker.onmessage = ({ data }: MessageEvent<Reply>) => waiting.get(data.id)?.(data);
    worker.onerror = (event) => stopWorker(event.message || '分類程式停止運作');
  }
  const id = nextId++;
  const current = worker;
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => stopWorker('分類逾時'), timeout);
    waiting.set(id, (reply) => {
      clearTimeout(timer);
      waiting.delete(id);
      if (waiting.size === 0) idleTimer = setTimeout(() => stopWorker(''), IDLE_MS);
      if (reply.ok) resolve(reply.result as Results[T]);
      else reject(new Error(reply.error));
    });
    current.postMessage({ id, request });
  });
}

/** Whether this computer can run the model. */
export async function hasWebGPU(): Promise<boolean> {
  const gpu = (navigator as Navigator & { gpu?: { requestAdapter(): Promise<unknown> } }).gpu;
  try {
    return Boolean(await gpu?.requestAdapter());
  } catch {
    return false;
  }
}

/** Shrinks a picked picture to the JPEG that is stored as a reference. */
export async function thumbnail(file: File): Promise<Uint8Array<ArrayBuffer>> {
  return send({ type: 'thumbnail', photo: await readFile(file) });
}

/** Where `file` would go with these labels. Moves nothing. */
export async function tryPhoto(file: File, labels: LabelRefs[]): Promise<Decision> {
  const photo = await readFile(file);
  await send({ type: 'load' }, LOAD_TIMEOUT_MS);
  return send({ type: 'classify', photo, labels });
}

async function readFile(file: File): Promise<Uint8Array<ArrayBuffer>> {
  if (file.size > MAX_PHOTO_BYTES) throw new Error('這個檔案太大了');
  return new Uint8Array(await file.arrayBuffer());
}

export const refUrl = (id: string): string => `/smart/ref?id=${id}`;

export function labelRefs(label: Label): LabelRefs {
  return { name: label.name, texts: label.texts, images: label.images.map((id) => ({ key: id, url: refUrl(id) })) };
}

async function readStored(hash: string, size: number): Promise<Uint8Array<ArrayBuffer>> {
  if (size > MAX_PHOTO_BYTES) throw new Error('photo is too large');
  const photo = new Uint8Array(size);
  for (let offset = 0; offset < size; ) {
    const response = await fetch(`/smart/file?hash=${hash}&off=${offset}`);
    if (!response.ok) throw new Error('could not read the photo');
    const chunk = new Uint8Array(await response.arrayBuffer());
    if (chunk.length === 0 || offset + chunk.length > size) throw new Error('the photo changed while reading');
    photo.set(chunk, offset);
    offset += chunk.length;
  }
  return photo;
}

let running = false;
let again = false;

/**
 * Classifies queued photos until none are left. Safe to call at any time; a
 * call while it runs makes it look once more. Rejects when the model cannot
 * run, which leaves the photos queued.
 */
export async function runQueue(): Promise<void> {
  if (running) {
    again = true;
    return;
  }
  running = true;
  try {
    do {
      again = false;
      await drain();
    } while (again);
  } finally {
    running = false;
  }
}

async function drain(): Promise<void> {
  let previous = '';
  for (let job = await api.nextSmartJob(); job; job = await api.nextSmartJob()) {
    // The same photo twice in a row means its result could not be saved.
    if (job.hash === previous) throw new Error('無法儲存分類結果，請檢查輸出資料夾');
    previous = job.hash;

    await send({ type: 'load' }, LOAD_TIMEOUT_MS);
    let category = '';
    let failed = false;
    try {
      const photo = await readStored(job.hash, job.size);
      // Read the labels per photo, so an edit applies to the next one.
      const labels = (await api.listLabels()).map(labelRefs);
      category = (await send({ type: 'classify', photo, labels })).category;
    } catch (err) {
      console.warn('smart sorting:', errorText(err));
      failed = true;
    }
    try {
      await api.finishSmartJob(job.hash, category, failed);
    } catch (err) {
      console.warn('smart sorting:', errorText(err));
    }
  }
}
