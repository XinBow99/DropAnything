// Messages between the page and hash.worker.ts.

export interface HashRequest {
  id: number;
  file: File;
}

export type HashResponse =
  | { id: number; type: 'progress'; done: number; total: number }
  | { id: number; type: 'done'; hash: string }
  | { id: number; type: 'error'; message: string };
