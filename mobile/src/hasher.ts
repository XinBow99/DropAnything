// A small pool of hash workers. Each worker hashes one file at a time; callers
// beyond the pool size wait their turn, which keeps memory and CPU bounded
// when a user picks 1000 files at once.

import type { HashRequest, HashResponse } from './hash-protocol';
import { createLimiter } from './queue';

type ProgressFn = (done: number, total: number) => void;

interface Pending {
  resolve(hash: string): void;
  reject(err: Error): void;
  onProgress: ProgressFn;
}

export interface Hasher {
  hash(file: File, onProgress: ProgressFn): Promise<string>;
}

export function createHasher(poolSize: number): Hasher {
  const idle: Worker[] = [];
  const pending = new Map<number, Pending>();
  const limit = createLimiter(poolSize);
  let nextId = 0;

  for (let i = 0; i < poolSize; i++) {
    const worker = new Worker(new URL('./hash.worker.ts', import.meta.url), { type: 'module' });
    worker.addEventListener('message', (event: MessageEvent<HashResponse>) => {
      const msg = event.data;
      const job = pending.get(msg.id);
      if (!job) return;
      if (msg.type === 'progress') {
        job.onProgress(msg.done, msg.total);
        return;
      }
      pending.delete(msg.id);
      if (msg.type === 'done') job.resolve(msg.hash);
      else job.reject(new Error(msg.message));
    });
    idle.push(worker);
  }

  return {
    hash(file, onProgress) {
      return limit(async () => {
        // The limiter guarantees a free worker here.
        const worker = idle.pop()!;
        try {
          return await new Promise<string>((resolve, reject) => {
            const id = nextId++;
            pending.set(id, { resolve, reject, onProgress });
            const request: HashRequest = { id, file };
            worker.postMessage(request);
          });
        } finally {
          idle.push(worker);
        }
      });
    },
  };
}
