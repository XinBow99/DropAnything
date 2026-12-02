import { describe, expect, it } from 'vitest';
import { categoryLabel, clockTime, countdown, dayKey, dayLabel, fileKind, formatBytes, formatEta, formatSpeed, kindLabel, percent, splitName, toBase64 } from './format';

describe('formatBytes', () => {
  it.each([
    [0, '0 B'],
    [1536, '1.5 KB'],
    [2.4 * 1024 ** 2, '2.4 MB'],
    [412 * 1024 ** 3, '412 GB'],
  ])('%d → %s', (bytes, want) => {
    expect(formatBytes(bytes)).toBe(want);
  });
});

describe('countdown', () => {
  const now = new Date('2026-12-02T10:00:00Z');
  it('shows minutes and padded seconds', () => {
    expect(countdown('2026-12-02T10:09:42Z', now)).toBe('9:42');
    expect(countdown('2026-12-02T10:00:05Z', now)).toBe('0:05');
  });
  it('rounds a partial second up and never goes negative', () => {
    expect(countdown('2026-12-02T10:00:00.400Z', now)).toBe('0:01');
    expect(countdown('2026-12-02T09:59:00Z', now)).toBe('0:00');
  });
});

describe('clockTime', () => {
  it('pads hours and minutes', () => {
    const d = new Date(2026, 11, 2, 9, 5);
    expect(clockTime(d)).toBe('09:05');
  });
});

describe('kindLabel', () => {
  it('names known kinds and falls back for unknown ones', () => {
    expect(kindLabel('hotspot')).toBe('手機熱點');
    expect(kindLabel('usb')).toBe('USB 網路共享');
    expect(kindLabel('weird')).toBe('其他網路');
  });
});

describe('formatSpeed / formatEta', () => {
  it('formats speeds and hides zero', () => {
    expect(formatSpeed(38 * 1024 ** 2)).toBe('38 MB/s');
    expect(formatSpeed(0)).toBe('—');
  });
  it('rounds the time left up to whole minutes', () => {
    expect(formatEta(10 * 1024 ** 2, 1024 ** 2)).toBe('不到 1 分鐘'); // 10 s
    expect(formatEta(150 * 1024 ** 2, 1024 ** 2)).toBe('約 3 分鐘'); // 150 s
    expect(formatEta(80 * 60 * 1024 ** 2, 1024 ** 2)).toBe('約 1 小時 20 分鐘');
    expect(formatEta(120 * 60, 1)).toBe('約 2 小時');
  });
  it('is empty when nothing is left or nothing moves', () => {
    expect(formatEta(0, 100)).toBe('');
    expect(formatEta(100, 0)).toBe('');
  });
});

describe('fileKind', () => {
  it.each([
    ['IMG_0001.HEIC', 'image'],
    ['PXL_20261202.mp4', 'video'],
    ['合約.pdf', 'file'],
    ['.hidden', 'file'],
  ])('%s → %s', (name, kind) => {
    expect(fileKind(name)).toBe(kind);
  });
});

describe('percent', () => {
  it('rounds down and caps at 100', () => {
    expect(percent(999, 1000)).toBe(99);
    expect(percent(1000, 1000)).toBe(100);
    expect(percent(5, 0)).toBe(100);
  });
});

describe('fileKind with MIME', () => {
  it('prefers the MIME type over the extension', () => {
    expect(fileKind('photo.bin', 'image/heic')).toBe('image');
    expect(fileKind('clip', 'video/quicktime')).toBe('video');
    expect(fileKind('IMG_1.HEIC', 'application/octet-stream')).toBe('image');
  });
});

describe('dayLabel / dayKey', () => {
  const now = new Date(2026, 11, 2, 15, 0);
  it('names today and yesterday, else the date', () => {
    expect(dayLabel(new Date(2026, 11, 2, 0, 5), now)).toBe('今天 · 12 月 2 日');
    expect(dayLabel(new Date(2026, 11, 1, 23, 59), now)).toBe('昨天 · 12 月 1 日');
    expect(dayLabel(new Date(2026, 10, 28, 9, 0), now)).toBe('11 月 28 日');
    expect(dayLabel(new Date(2025, 11, 31, 9, 0), now)).toBe('2025 年 12 月 31 日');
  });
  it('handles yesterday across a month boundary', () => {
    expect(dayLabel(new Date(2026, 10, 30, 20, 0), new Date(2026, 11, 1, 8, 0))).toBe('昨天 · 11 月 30 日');
  });
  it('keys by local day', () => {
    expect(dayKey(new Date(2026, 0, 5, 23, 0))).toBe('2026-01-05');
  });
});

describe('splitName', () => {
  it.each([
    ['IMG_0001.HEIC', 'IMG_0001', '.HEIC'],
    ['archive.tar.gz', 'archive.tar', '.gz'],
    ['README', 'README', ''],
    ['.profile', '.profile', ''],
  ])('%s', (name, base, ext) => {
    expect(splitName(name)).toEqual({ base, ext });
  });
});

describe('categoryLabel', () => {
  it('shows the category, or where the photo stands with the model', () => {
    expect(categoryLabel({ name: 'a.jpg', category: '食物' })).toBe('食物');
    expect(categoryLabel({ name: 'a.jpg', smart: 'pending' })).toBe('等待分類');
    expect(categoryLabel({ name: 'a.jpg', smart: 'failed' })).toBe('無法分類');
    expect(categoryLabel({ name: 'a.jpg', smart: 'unsure' })).toBe('未分類');
    expect(categoryLabel({ name: 'a.jpg' })).toBe('');
  });
});

describe('toBase64', () => {
  it('encodes bytes, also more than one block', () => {
    expect(toBase64(new Uint8Array([0xff, 0xd8, 0xff]))).toBe('/9j/');
    const big = new Uint8Array(100_000).fill(7);
    expect(Uint8Array.from(atob(toBase64(big)), (c) => c.charCodeAt(0))).toEqual(big);
  });
});
