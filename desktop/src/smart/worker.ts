// Runs the smart-sorting model off the main thread. Everything it loads comes
// from this app (model, WebAssembly, photos); the CSP blocks everything else.

import { FilesetResolver, UniversalEmbedder } from '@mediapipe/tasks-retrieval';
import { toJPEG } from './decode';
import { DEFAULTS, OTHER, decide, type Candidate, type Vector } from './match';
import type { ImageRef, LabelRefs, Reply, Request } from './protocol';

// The DOM lib types `self` as a window; this file only runs in a worker.
const scope = self as unknown as {
  postMessage(message: Reply): void;
  onmessage: ((event: MessageEvent<{ id: number; request: Request }>) => void) | null;
};

let embedder: Promise<UniversalEmbedder> | undefined;

async function load(): Promise<UniversalEmbedder> {
  const gpu = (navigator as Navigator & { gpu?: { requestAdapter(): Promise<unknown> } }).gpu;
  if (!(await gpu?.requestAdapter())) throw new Error('這台電腦無法使用 WebGPU');
  const fileset = await FilesetResolver.forRetrievalTasks(new URL('/smart-wasm', location.href).href, true);
  return UniversalEmbedder.createFromOptions(fileset, {
    baseOptions: { modelAssetBuffer: modelStream().getReader() },
    l2Normalize: true,
  });
}

/** The model as a stream of small requests (see chunkSize in cmd/dropanything). */
function modelStream(): ReadableStream<Uint8Array> {
  let offset = 0;
  let size = Infinity;
  return new ReadableStream({
    async pull(controller) {
      if (offset >= size) {
        controller.close();
        return;
      }
      const response = await fetch(`/smart/model?off=${offset}`);
      if (!response.ok) throw new Error('讀不到模型檔案');
      size = Number(response.headers.get('X-Size'));
      const chunk = new Uint8Array(await response.arrayBuffer());
      if (chunk.length === 0) throw new Error('模型檔案不完整');
      offset += chunk.length;
      controller.enqueue(chunk);
    },
  });
}

function model(): Promise<UniversalEmbedder> {
  embedder ??= load().catch((err: unknown) => {
    embedder = undefined; // allow a retry
    throw err;
  });
  return embedder;
}

// Vectors of references, computed once per worker.
const vectors = new Map<string, Vector>();

async function cached(key: string, compute: () => Promise<Vector>): Promise<Vector> {
  let vector = vectors.get(key);
  if (!vector) {
    vector = await compute();
    vectors.set(key, vector);
  }
  return vector;
}

async function embedImage(jpeg: Uint8Array): Promise<Vector> {
  const vector = (await (await model()).embedImage(jpeg)).embeddings[0]?.floatEmbedding;
  if (!vector?.length) throw new Error('the model returned no vector');
  return vector;
}

const textVector = (text: string) =>
  cached(`text:${text}`, async () => {
    const vector = (await (await model()).embedText(text)).embeddings[0]?.floatEmbedding;
    if (!vector?.length) throw new Error('the model returned no vector');
    return vector;
  });

const imageVector = (ref: ImageRef) =>
  cached(`image:${ref.key}`, async () => {
    if (ref.bytes) return embedImage(ref.bytes);
    const response = await fetch(ref.url ?? '');
    if (!response.ok) throw new Error('讀不到參照圖片');
    return embedImage(new Uint8Array(await response.arrayBuffer()));
  });

/** Awaits one after another: the model runs one inference at a time. */
async function each<T>(items: T[], run: (item: T) => Promise<Vector>): Promise<Vector[]> {
  const out: Vector[] = [];
  for (const item of items) out.push(await run(item));
  return out;
}

async function candidate(label: LabelRefs): Promise<Candidate> {
  return {
    name: label.name,
    images: await each(label.images, imageVector),
    texts: await each(label.texts, textVector),
  };
}

async function handle(request: Request): Promise<unknown> {
  switch (request.type) {
    case 'load':
      await model();
      return null;
    case 'thumbnail':
      return toJPEG(request.photo);
    case 'classify': {
      const photo = await embedImage(await toJPEG(request.photo));
      const labels: Candidate[] = [];
      for (const label of request.labels) labels.push(await candidate(label));
      const defaults: Candidate[] = [];
      for (const d of DEFAULTS) defaults.push(await candidate({ ...d, images: [] }));
      return decide(photo, labels, defaults, await textVector(OTHER));
    }
  }
}

// One request at a time, in order.
let queue = Promise.resolve();
scope.onmessage = ({ data: { id, request } }) => {
  queue = queue.then(async () => {
    try {
      scope.postMessage({ id, ok: true, result: await handle(request) });
    } catch (err) {
      scope.postMessage({ id, ok: false, error: err instanceof Error ? err.message : String(err) });
    }
  });
};
