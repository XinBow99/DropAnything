// Calls into the Go side (cmd/dropanything DesktopService) and its events.
// Types mirror the JSON of internal/core and internal/settings.

import { Call, Clipboard, Events } from '@wailsio/runtime';

export type InterfaceKind = 'wifi' | 'hotspot' | 'usb' | 'ethernet' | 'other' | 'virtual';

export interface NetInterface {
  name: string;
  description: string;
  ip: string;
  kind: InterfaceKind;
}

export interface Device {
  id: string;
  name: string;
  addr: string;
  connectedAt: string;
  /** Files the phone picked and asked about. */
  total: number;
  stored: number;
  skipped: number;
  failed: number;
  /** Something is waiting or in flight. */
  active: boolean;
  neededBytes: number;
  receivedBytes: number;
  storedBytes: number;
  /** Bytes per second over the last few seconds. */
  speed: number;
}

export type FileState = 'waiting' | 'uploading' | 'verifying' | 'done' | 'skipped' | 'failed';

export interface FileRow {
  deviceId: string;
  hash: string;
  name: string;
  size: number;
  received: number;
  state: FileState;
  reason?: string;
  path?: string;
  updatedAt: string;
}

export interface Transfers {
  devices: Device[];
  files: FileRow[];
}

/** One stored file, from the output folder's index (internal/dedup.Record). */
export interface HistoryItem {
  hash: string;
  size: number;
  name: string;
  mime?: string;
  path: string;
  storedAt: string;
  /** Smart-sorting category, if the file has one. */
  category?: string;
  /** Set while the model still has to look at the photo, could not, or was not sure. */
  smart?: 'pending' | 'failed' | 'unsure';
}

export interface SmartStatus {
  model: {
    state: 'none' | 'downloading' | 'ready' | 'failed';
    received: number;
    total: number;
    error?: string;
  };
  /** Photos waiting for the model. */
  pending: number;
  failed: number;
}

export interface SmartJob {
  hash: string;
  name: string;
  size: number;
}

/** One of the user's own categories (internal/smart.Label). */
export interface Label {
  id: string;
  name: string;
  /** IDs of stored reference pictures. */
  images: string[];
  texts: string[];
}

export interface LabelInput extends Label {
  /** JPEG pictures to add, base64. */
  newImages: string[];
}

export interface Status {
  running: boolean;
  serverError: string;
  port: number;
  url: string;
  interface: NetInterface;
  autoInterface: boolean;
  outputDir: string;
  outputOk: boolean;
  outputError: string;
  freeBytes: number;
  devices: Device[];
}

export interface QRCode {
  url: string;
  image: string;
  expiresAt: string;
}

export interface Settings {
  outputDir: string;
  port: number;
  interface: string;
  organize: 'date' | 'flat' | 'smart';
  closeToTray: boolean;
  theme: 'system' | 'light' | 'dark';
  firewallGuideSeen: boolean;
}

export interface AppInfo {
  version: string;
  settingsPath: string;
}

export interface FileEvent {
  deviceId: string;
  hash: string;
  name: string;
  size: number;
  path?: string;
  reason?: string;
}

/** Event names emitted by internal/core, with their payloads. */
export interface EventMap {
  'status:changed': Status;
  'qr:changed': QRCode;
  'device:connected': Device;
  'transfer:device': Device;
  'transfer:files': FileRow[];
  'file:done': FileEvent;
  'file:skipped': FileEvent;
  'file:failed': FileEvent;
  'smart:changed': SmartStatus;
}

const call = <T>(method: string, ...args: unknown[]) =>
  Call.ByName(`main.DesktopService.${method}`, ...args) as Promise<T>;

export const api = {
  getStatus: () => call<Status>('GetStatus'),
  getQRCode: () => call<QRCode>('GetQRCode'),
  refreshQRCode: () => call<void>('RefreshQRCode'),
  getTransfers: () => call<Transfers>('GetTransfers'),
  getHistory: () => call<HistoryItem[]>('GetHistory'),
  listInterfaces: () => call<NetInterface[]>('ListInterfaces'),
  setInterface: (name: string) => call<void>('SetInterface', name),
  getSettings: () => call<Settings>('GetSettings'),
  getAppInfo: () => call<AppInfo>('GetAppInfo'),
  saveSettings: (s: Settings) => call<void>('SaveSettings', s),
  getSmartStatus: () => call<SmartStatus>('GetSmartStatus'),
  startModelDownload: () => call<void>('StartModelDownload'),
  cancelModelDownload: () => call<void>('CancelModelDownload'),
  removeModel: () => call<void>('RemoveModel'),
  /** Resolves to null when no photo is waiting. */
  nextSmartJob: () => call<SmartJob | null>('NextSmartJob'),
  finishSmartJob: (hash: string, category: string, failed: boolean) => call<void>('FinishSmartJob', hash, category, failed),
  retrySmart: () => call<void>('RetrySmart'),
  listLabels: () => call<Label[]>('ListLabels'),
  saveLabel: (label: LabelInput) => call<Label>('SaveLabel', label),
  deleteLabel: (id: string) => call<void>('DeleteLabel', id),
  /** Resolves to the chosen folder, or "" when the user cancelled. */
  pickOutputDir: () => call<string>('PickOutputDir'),
  openOutputDir: () => call<void>('OpenOutputDir'),
  revealFile: (path: string) => call<void>('RevealFile', path),
  copyText: (text: string) => Clipboard.SetText(text),
};

/** Subscribes to a Go event; returns the unsubscribe function. */
export function on<K extends keyof EventMap>(name: K, callback: (data: EventMap[K]) => void): () => void {
  return Events.On(name, (event: { data: unknown }) => callback(event.data as EventMap[K]));
}

/** Text of an error rejected by a Go call (the Go error message). */
export function errorText(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === 'object' && err && 'message' in err) return String((err as { message: unknown }).message);
  return String(err);
}
