// Loaded before first paint; a file because the CSP allows no inline scripts.
try {
  document.querySelector('meta[name="color-scheme"]').content = localStorage.getItem('color-scheme') ?? 'light dark';
} catch {}
