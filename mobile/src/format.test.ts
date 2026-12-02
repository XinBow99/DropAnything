import { describe, expect, it } from 'vitest';
import { formatBytes, kindOf, splitName } from './format';

describe('splitName', () => {
  it.each([
    ['IMG_0001.HEIC', 'IMG_0001', '.HEIC'],
    ['archive.tar.gz', 'archive.tar', '.gz'],
    ['README', 'README', ''],
    ['.profile', '.profile', ''],
    ['trailing.', 'trailing.', ''],
    ['照片 2026.jpg', '照片 2026', '.jpg'],
  ])('%s', (name, base, ext) => {
    expect(splitName(name)).toEqual({ base, ext });
    expect(base + ext).toBe(name); // nothing is lost
  });
});

describe('kindOf', () => {
  it('uses the MIME type first', () => {
    expect(kindOf('a.bin', 'image/heic')).toBe('image');
    expect(kindOf('a.bin', 'video/quicktime')).toBe('video');
  });
  it('falls back to the extension when the browser sends no type', () => {
    expect(kindOf('IMG_0001.HEIC', '')).toBe('image');
    expect(kindOf('IMG_0002.MOV', '')).toBe('video');
    expect(kindOf('notes.pdf', 'application/pdf')).toBe('file');
    expect(kindOf('noext', '')).toBe('file');
  });
});

describe('formatBytes', () => {
  it.each([
    [0, '0 B'],
    [1023, '1023 B'],
    [1024, '1.0 KB'],
    [1536, '1.5 KB'],
    [5 * 1024 ** 3, '5.0 GB'],
  ])('%i → %s', (bytes, want) => {
    expect(formatBytes(bytes)).toBe(want);
  });
});
