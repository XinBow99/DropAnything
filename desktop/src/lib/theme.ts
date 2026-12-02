/**
 * Light/dark theme. The choice is saved in the Go settings (so the native
 * title bar can follow it) and mirrored to localStorage, which the inline
 * script in index.html reads before first paint to avoid a flash of the wrong
 * theme. app.css maps <meta name="color-scheme"> to the color-scheme property.
 */
import type { Settings } from './api';

export type Theme = Settings['theme'];

/** localStorage key, also used by the inline script in index.html. */
export const storageKey = 'color-scheme';

/** The <meta name="color-scheme"> content for a theme. */
export function colorSchemeFor(theme: Theme): string {
  return theme === 'light' || theme === 'dark' ? theme : 'light dark';
}

/** Applies theme to the page and remembers it for the next start. */
export function applyTheme(theme: Theme): void {
  const meta = document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]');
  if (meta) meta.content = colorSchemeFor(theme);
  try {
    if (theme === 'light' || theme === 'dark') localStorage.setItem(storageKey, theme);
    else localStorage.removeItem(storageKey);
  } catch {
    // Storage unavailable: the theme still applies, it just isn't remembered
    // before the settings load next time.
  }
}

/** Whether the OS is in dark mode right now, for the 跟隨系統 hint. */
export function systemIsDark(): boolean {
  return window.matchMedia('(prefers-color-scheme: dark)').matches;
}
