// Pure display helpers (no DOM, no Wails), unit-tested.

import type { InterfaceKind } from './api';

export function formatBytes(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  // Whole numbers for big values ("412 GB"), one decimal for small ones ("2.4 MB").
  const digits = unit === 0 || value >= 100 ? 0 : 1;
  return `${value.toFixed(digits)} ${units[unit]}`;
}

/** "9:42" for the time left until `expiresAt`; "0:00" once it passed. */
export function countdown(expiresAt: string | Date, now: Date = new Date()): string {
  const ms = Math.max(0, new Date(expiresAt).getTime() - now.getTime());
  const total = Math.ceil(ms / 1000);
  const minutes = Math.floor(total / 60);
  const seconds = total % 60;
  return `${minutes}:${String(seconds).padStart(2, '0')}`;
}

/** "14:02" in the local time zone. */
export function clockTime(at: string | Date): string {
  const d = new Date(at);
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

const KIND_LABEL: Record<InterfaceKind, string> = {
  wifi: 'Wi-Fi',
  hotspot: '手機熱點',
  usb: 'USB 網路共享',
  ethernet: '乙太網路',
  other: '其他網路',
  virtual: '虛擬網卡',
};

export function kindLabel(kind: string): string {
  return KIND_LABEL[kind as InterfaceKind] ?? '其他網路';
}
