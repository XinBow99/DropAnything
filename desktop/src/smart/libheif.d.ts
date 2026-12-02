// The part of libheif-js (LGPL-3.0, see THIRD_PARTY_NOTICES.md) that decode.ts uses.
declare module 'libheif-js/libheif-wasm/libheif-bundle.mjs' {
  export interface HeifImage {
    get_width(): number;
    get_height(): number;
    display(target: ImageData, done: (result: ImageData | null) => void): void;
    free(): void;
  }
  export interface HeifDecoder {
    decode(data: Uint8Array): HeifImage[];
  }
  export interface LibHeif {
    HeifDecoder: new () => HeifDecoder;
  }
  export default function libheif(): LibHeif | Promise<LibHeif>;
}
