import { describe, expect, it } from 'vitest';
import { clockTime, countdown, formatBytes, kindLabel } from './format';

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
