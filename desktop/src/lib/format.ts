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
  // Whole numbers from 10 up ("38 MB", "412 GB"), one decimal below ("2.4 MB").
  const digits = unit === 0 || value >= 10 ? 0 : 1;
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

/** "38 MB/s"; "—" when nothing is moving. */
export function formatSpeed(bytesPerSecond: number): string {
  return bytesPerSecond > 0 ? `${formatBytes(bytesPerSecond)}/s` : '—';
}

/** Rough time left: "不到 1 分鐘", "約 3 分鐘", "約 1 小時 20 分鐘"; "" when unknown. */
export function formatEta(remainingBytes: number, bytesPerSecond: number): string {
  if (remainingBytes <= 0 || bytesPerSecond <= 0) return '';
  const minutes = Math.ceil(remainingBytes / bytesPerSecond / 60);
  if (minutes <= 1) return '不到 1 分鐘';
  if (minutes < 60) return `約 ${minutes} 分鐘`;
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return rest === 0 ? `約 ${hours} 小時` : `約 ${hours} 小時 ${rest} 分鐘`;
}

const IMAGE_EXT = new Set(['heic', 'heif', 'jpg', 'jpeg', 'png', 'gif', 'webp', 'dng', 'avif', 'tif', 'tiff', 'bmp']);
const VIDEO_EXT = new Set(['mov', 'mp4', 'm4v', '3gp', 'hevc', 'avi', 'mkv', 'webm']);

/** Icon category from the MIME type when known, else the file name. */
export function fileKind(name: string, mime = ''): 'image' | 'video' | 'file' {
  if (mime.startsWith('image/')) return 'image';
  if (mime.startsWith('video/')) return 'video';
  const dot = name.lastIndexOf('.');
  const ext = dot > 0 ? name.slice(dot + 1).toLowerCase() : '';
  if (IMAGE_EXT.has(ext)) return 'image';
  if (VIDEO_EXT.has(ext)) return 'video';
  return 'file';
}

/** Base64 of raw bytes, as Go expects a []byte in JSON. */
export function toBase64(bytes: Uint8Array): string {
  let binary = '';
  for (let i = 0; i < bytes.length; i += 0x8000) binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(binary);
}

/** What the history shows as a file's category; '' shows nothing. */
export function categoryLabel(item: { name: string; mime?: string; category?: string; smart?: string }): string {
  if (item.smart === 'pending') return '等待分類';
  if (item.smart === 'failed') return '無法分類';
  if (item.smart === 'unsure') return '未分類';
  return item.category ?? '';
}

/** 0–100, rounded down so 100 only shows when everything arrived. */
export function percent(done: number, total: number): number {
  if (total <= 0) return 100;
  return Math.min(100, Math.floor((done / total) * 100));
}

/** Local calendar day, "2026-12-02", for grouping. */
export function dayKey(at: string | Date): string {
  const d = new Date(at);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

/** "今天 · 12 月 2 日", "昨天 · 12 月 1 日", "11 月 28 日", or with the year when it differs. */
export function dayLabel(at: string | Date, now: Date = new Date()): string {
  const d = new Date(at);
  const date = d.getFullYear() === now.getFullYear()
    ? `${d.getMonth() + 1} 月 ${d.getDate()} 日`
    : `${d.getFullYear()} 年 ${d.getMonth() + 1} 月 ${d.getDate()} 日`;
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  if (dayKey(d) === dayKey(now)) return `今天 · ${date}`;
  if (dayKey(d) === dayKey(yesterday)) return `昨天 · ${date}`;
  return date;
}

/** "IMG_0001.HEIC" → { base: "IMG_0001", ext: ".HEIC" }; dotfiles have no extension. */
export function splitName(name: string): { base: string; ext: string } {
  const dot = name.lastIndexOf('.');
  if (dot <= 0 || dot === name.length - 1) return { base: name, ext: '' };
  return { base: name.slice(0, dot), ext: name.slice(dot) };
}
