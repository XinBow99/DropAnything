// App-wide state, kept in sync with the Go side through events. Components
// read `app` directly; only the functions here change it.

import { api, errorText, on, type NetInterface, type QRCode, type Status } from './api';

export type Screen = 'connect' | 'transfers' | 'history' | 'settings';

export const app = $state({
  screen: 'connect' as Screen,
  status: null as Status | null,
  qr: null as QRCode | null,
  interfaces: [] as NetInterface[],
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
  await Promise.all([refreshStatus(), refreshQR(), refreshInterfaces()]);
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

/** Runs a user action, turning a rejected Go call into a visible message. */
export async function act(action: () => Promise<unknown>): Promise<void> {
  app.error = '';
  try {
    await action();
  } catch (err) {
    app.error = errorText(err);
  }
}
