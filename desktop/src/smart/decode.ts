// Turns any photo into a small JPEG for the model. The stored original is never
// touched. The WebView decodes the common formats; HEIC (iPhone) goes through
// libheif, which is only downloaded from the app's own files when needed.

import type { HeifDecoder } from 'libheif-js/libheif-wasm/libheif-bundle.mjs';

/** Longest side; the model works on far fewer pixels. */
const MAX_SIDE = 768;
/** Refuse absurd sizes before allocating memory for their pixels. */
const MAX_PIXELS = 120_000_000;

export async function toJPEG(photo: Uint8Array<ArrayBuffer>): Promise<Uint8Array<ArrayBuffer>> {
  const source = await decode(photo);
  try {
    const scale = Math.min(1, MAX_SIDE / Math.max(source.width, source.height));
    const width = Math.max(1, Math.round(source.width * scale));
    const height = Math.max(1, Math.round(source.height * scale));
    const canvas = new OffscreenCanvas(width, height);
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('canvas is not available');
    ctx.imageSmoothingQuality = 'high';
    ctx.fillStyle = '#fff'; // JPEG has no transparency
    ctx.fillRect(0, 0, width, height);
    ctx.drawImage(source, 0, 0, width, height);
    const blob = await canvas.convertToBlob({ type: 'image/jpeg', quality: 0.9 });
    return new Uint8Array(await blob.arrayBuffer());
  } finally {
    source.close();
  }
}

async function decode(photo: Uint8Array<ArrayBuffer>): Promise<ImageBitmap> {
  if (isHEIF(photo)) return decodeHEIF(photo);
  return createImageBitmap(new Blob([photo])); // applies the EXIF orientation
}

const HEIF_BRANDS = new Set(['heic', 'heix', 'heim', 'heis', 'hevc', 'hevx', 'mif1', 'msf1']);

/** ISOBMFF file whose major brand is a HEIF one (AVIF decodes natively). */
export function isHEIF(photo: Uint8Array): boolean {
  const text = (from: number) => String.fromCharCode(...photo.subarray(from, from + 4));
  return photo.length > 12 && text(4) === 'ftyp' && HEIF_BRANDS.has(text(8));
}

// One decoder for all photos: it frees the previous file when it opens the next.
let decoder: Promise<HeifDecoder> | undefined;

async function decodeHEIF(photo: Uint8Array<ArrayBuffer>): Promise<ImageBitmap> {
  decoder ??= import('libheif-js/libheif-wasm/libheif-bundle.mjs').then(async (m) => new (await m.default()).HeifDecoder());
  const images = (await decoder).decode(photo);
  try {
    const image = images[0];
    if (!image) throw new Error('not a readable HEIC photo');
    const width = image.get_width();
    const height = image.get_height();
    if (width * height > MAX_PIXELS) throw new Error('photo is too large');
    const pixels = new ImageData(width, height);
    await new Promise<void>((resolve, reject) => {
      image.display(pixels, (result) => (result ? resolve() : reject(new Error('could not decode the HEIC photo'))));
    });
    return await createImageBitmap(pixels);
  } finally {
    for (const image of images) image.free();
  }
}
