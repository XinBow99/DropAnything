// Web Worker: computes the BLAKE3-256 hash of a File without blocking the
// page. The file is read in slices, so even a multi-GB video never has to fit
// in memory. Output format matches the server's hashutil (64 hex chars).

import { createBLAKE3, type IHasher } from 'hash-wasm';
import type { HashRequest, HashResponse } from './hash-protocol';

const SLICE_SIZE = 4 * 1024 * 1024;

let hasher: IHasher | undefined;

self.addEventListener('message', (event: MessageEvent<HashRequest>) => {
  void hashFile(event.data);
});

async function hashFile({ id, file }: HashRequest): Promise<void> {
  try {
    hasher ??= await createBLAKE3();
    hasher.init();
    for (let offset = 0; offset < file.size; offset += SLICE_SIZE) {
      const end = Math.min(offset + SLICE_SIZE, file.size);
      const chunk = await file.slice(offset, end).arrayBuffer();
      hasher.update(new Uint8Array(chunk));
      post({ id, type: 'progress', done: end, total: file.size });
    }
    post({ id, type: 'done', hash: hasher.digest('hex') });
  } catch (err) {
    post({ id, type: 'error', message: err instanceof Error ? err.message : String(err) });
  }
}

function post(message: HashResponse): void {
  self.postMessage(message);
}
