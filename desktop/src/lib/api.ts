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
  stored: number;
  skipped: number;
  failed: number;
  storedBytes: number;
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
  organize: 'date' | 'flat';
  closeToTray: boolean;
  firewallGuideSeen: boolean;
}

export interface FileEvent {
  deviceId: string;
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
  'file:done': FileEvent;
  'file:skipped': FileEvent;
  'file:failed': FileEvent;
}

const call = <T>(method: string, ...args: unknown[]) =>
  Call.ByName(`main.DesktopService.${method}`, ...args) as Promise<T>;

export const api = {
  getStatus: () => call<Status>('GetStatus'),
  getQRCode: () => call<QRCode>('GetQRCode'),
  refreshQRCode: () => call<void>('RefreshQRCode'),
  listInterfaces: () => call<NetInterface[]>('ListInterfaces'),
  setInterface: (name: string) => call<void>('SetInterface', name),
  getSettings: () => call<Settings>('GetSettings'),
  saveSettings: (s: Settings) => call<void>('SaveSettings', s),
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
