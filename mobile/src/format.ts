// Pure formatting helpers for the view. No DOM access, so they are unit-tested.

const IMAGE_EXT = new Set(['heic', 'heif', 'jpg', 'jpeg', 'png', 'gif', 'webp', 'dng', 'avif', 'tif', 'tiff', 'bmp']);
const VIDEO_EXT = new Set(['mov', 'mp4', 'm4v', '3gp', 'hevc', 'avi', 'mkv', 'webm']);

export function formatBytes(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${value.toFixed(unit === 0 ? 0 : 1)} ${units[unit]}`;
}

/** "IMG_0001.HEIC" → { base: "IMG_0001", ext: ".HEIC" }; dotfiles have no extension. */
export function splitName(name: string): { base: string; ext: string } {
  const dot = name.lastIndexOf('.');
  if (dot <= 0 || dot === name.length - 1) return { base: name, ext: '' };
  return { base: name.slice(0, dot), ext: name.slice(dot) };
}

/** Icon category: by MIME type, falling back to the extension (iOS often sends no type). */
export function kindOf(name: string, mime: string): 'image' | 'video' | 'file' {
  if (mime.startsWith('image/')) return 'image';
  if (mime.startsWith('video/')) return 'video';
  const ext = splitName(name).ext.slice(1).toLowerCase();
  if (IMAGE_EXT.has(ext)) return 'image';
  if (VIDEO_EXT.has(ext)) return 'video';
  return 'file';
}
