// Messages between the page (client.ts) and the smart-sorting worker.

import type { Decision } from './match';

/** A reference picture: already stored (url) or only in the editor (bytes). */
export interface ImageRef {
  /** Unique per picture; the worker caches its vector under this key. */
  key: string;
  url?: string;
  bytes?: Uint8Array<ArrayBuffer>;
}

export interface LabelRefs {
  name: string;
  images: ImageRef[];
  texts: string[];
}

export type Request =
  /** Loads the model. */
  | { type: 'load' }
  | { type: 'classify'; photo: Uint8Array<ArrayBuffer>; labels: LabelRefs[] }
  /** Shrinks a picture (also HEIC) to a JPEG; needs no model. */
  | { type: 'thumbnail'; photo: Uint8Array<ArrayBuffer> };

export interface Results {
  load: null;
  classify: Decision;
  thumbnail: Uint8Array<ArrayBuffer>;
}

export type Reply = { id: number; ok: true; result: unknown } | { id: number; ok: false; error: string };
