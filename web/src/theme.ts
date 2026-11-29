// Theme state: light (warm paper) and dark (warm charcoal).
//
// The palette itself lives in CSS variables (styles.css), so Tailwind utilities
// follow the active theme without per-component branching. This module owns the
// toggle state: applying `data-theme` on <html>, caching the choice, and
// notifying subscribers.
//
// The cached choice is the source of truth for the browser; the server also
// stores it in the ledger settings so a fresh browser starts on the same side.
// Per design, a theme click must feel instant, so the DOM updates first and the
// save is fire-and-forget.

export type Theme = 'light' | 'dark';

const STORAGE_KEY = 'cn-theme';

let current: Theme = 'light';
const listeners = new Set<() => void>();

function systemTheme(): Theme {
  return typeof window !== 'undefined' && window.matchMedia?.('(prefers-color-scheme: dark)').matches
    ? 'dark'
    : 'light';
}

function storedTheme(): Theme | null {
  try {
    const v = localStorage.getItem(STORAGE_KEY);
    return v === 'light' || v === 'dark' ? v : null;
  } catch {
    return null; // storage unavailable (private mode) — follow the system
  }
}

function applyToDOM(t: Theme) {
  document.documentElement.setAttribute('data-theme', t);
}

// initTheme syncs the module's copy with what the boot snippet already applied
// pre-paint, and arms the OS-preference watcher for users who never chose.
export function initTheme(): Theme {
  current = storedTheme() ?? systemTheme();
  applyToDOM(current);

  if (typeof window !== 'undefined' && !storedTheme()) {
    window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', e => {
      if (storedTheme()) return; // the user chose explicitly meanwhile
      current = e.matches ? 'dark' : 'light';
      applyToDOM(current);
      listeners.forEach(fn => fn());
    });
  }

  // Cross-tab sync: another tab's toggle rewrites the cache and the storage
  // event carries it here, so every open tab agrees without a reload.
  if (typeof window !== 'undefined') {
    window.addEventListener('storage', e => {
      if (e.key !== STORAGE_KEY) return;
      if (e.newValue === 'light' || e.newValue === 'dark') current = e.newValue;
      else current = systemTheme();
      applyToDOM(current);
      listeners.forEach(fn => fn());
    });
  }
  return current;
}

export function getTheme(): Theme {
  return current;
}

export function setTheme(t: Theme): Theme {
  current = t;
  applyToDOM(t);
  try {
    localStorage.setItem(STORAGE_KEY, t);
  } catch {
    // Non-fatal: the toggle still works for this tab session.
  }
  listeners.forEach(fn => fn());
  return current;
}

export function toggleTheme(): Theme {
  return setTheme(current === 'dark' ? 'light' : 'dark');
}

export function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}
