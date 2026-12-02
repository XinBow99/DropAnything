// App-wide state, kept in sync with the Go side through events. Components
// read `app` directly; only the functions here change it.

import { api, errorText, on, type Device, type FileRow, type NetInterface, type QRCode, type SmartStatus, type Status } from './api';
import { hasWebGPU, runQueue } from '../smart/client';
import { applyTheme } from './theme';

export type Screen = 'connect' | 'transfers' | 'history' | 'settings';

export const app = $state({
  screen: 'connect' as Screen,
  status: null as Status | null,
  qr: null as QRCode | null,
  interfaces: [] as NetInterface[],
  /** Phones and their files in this run, updated live. */
  transfers: {
    devices: {} as Record<string, Device>,
    files: {} as Record<string, FileRow>,
  },
  smart: null as SmartStatus | null,
  /** Why classifying stopped; the photos stay queued. */
  smartError: '',
  /** Whether the model can run here; null until checked. */
  gpu: null as boolean | null,
  /** Last error from an action the user took, shown until the next action. */
  error: '',
});

let started = false;

/** Loads the initial state and subscribes to updates. Safe to call twice. */
export async function start(): Promise<void> {
  if (started) return;
  started = true;
  on('status:changed', (s) => (app.status = s));
  on('qr:changed', (q) => (app.qr = q));
  on('transfer:device', (d) => (app.transfers.devices[d.id] = d));
  on('transfer:files', (rows) => rows.forEach(putFile));
  on('smart:changed', putSmart);
  await Promise.all([refreshStatus(), refreshQR(), refreshInterfaces(), refreshTransfers(), syncTheme(), startSmart()]);
}

async function startSmart(): Promise<void> {
  app.gpu = await hasWebGPU();
  try {
    putSmart(await api.getSmartStatus());
  } catch (err) {
    app.error = errorText(err);
  }
}

function putSmart(status: SmartStatus): void {
  app.smart = status;
  // After a problem, wait for the user instead of failing on every new photo.
  if (status.pending > 0 && !app.smartError) kickSmart();
}

/** Classifies the waiting photos, if the model is there and can run. */
export function kickSmart(): void {
  app.smartError = '';
  if (app.gpu !== true || app.smart?.model.state !== 'ready') return;
  runQueue().catch((err: unknown) => (app.smartError = errorText(err)));
}

/** Applies the saved theme; localStorage only covers the first paint. */
async function syncTheme(): Promise<void> {
  try {
    applyTheme((await api.getSettings()).theme);
  } catch {
    // Keep whatever the page shows; the settings screen reports load errors.
  }
}

/** Key of a file row: one phone's file, stable across retries. */
export const fileKey = (f: Pick<FileRow, 'deviceId' | 'hash'>) => `${f.deviceId}/${f.hash}`;

function putFile(row: FileRow): void {
  app.transfers.files[fileKey(row)] = row;
}

async function refreshTransfers(): Promise<void> {
  try {
    const t = await api.getTransfers();
    for (const d of t.devices) app.transfers.devices[d.id] = d;
    t.files.forEach(putFile);
  } catch (err) {
    app.error = errorText(err);
  }
}

/** Phones in the order they connected. */
export function deviceList(): Device[] {
  return Object.values(app.transfers.devices).sort((a, b) => a.connectedAt.localeCompare(b.connectedAt));
}

export async function refreshStatus(): Promise<void> {
  try {
    app.status = await api.getStatus();
  } catch (err) {
    app.error = errorText(err);
  }
}

async function refreshQR(): Promise<void> {
  try {
    app.qr = await api.getQRCode();
  } catch {
    // No network or server yet; the status explains why and qr:changed follows.
    app.qr = null;
  }
}

export async function refreshInterfaces(): Promise<void> {
  try {
    app.interfaces = await api.listInterfaces();
  } catch (err) {
    app.error = errorText(err);
  }
}

/**
 * Runs a user action, turning a rejected Go call into a visible message.
 * Resolves to whether it succeeded.
 */
export async function act(action: () => Promise<unknown>): Promise<boolean> {
  app.error = '';
  try {
    await action();
    return true;
  } catch (err) {
    app.error = errorText(err);
    return false;
  }
}
