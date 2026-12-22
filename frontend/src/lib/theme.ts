/**
 * The brand theme's mode (R76, D53). Settings › Appearance picks System,
 * Light or Dark. style.css gives every colour token a light and a dark
 * value and lets `color-scheme` choose between them, so System follows
 * Windows with no script at all; Light and Dark pin a mode through
 * `data-theme` on <html>.
 */
import { api } from './api';

export type Appearance = 'system' | 'light' | 'dark';

/** The choices, in the order Settings shows them. */
export const APPEARANCES: readonly { id: Appearance; label: string }[] = [
  { id: 'system', label: 'System' },
  { id: 'light', label: 'Light' },
  { id: 'dark', label: 'Dark' },
];

// The last choice, kept so the next start paints in it before the
// settings load.
const STORAGE_KEY = 'legaj.appearance';

/** Anything but Light or Dark is System, the default. */
export function toAppearance(value: unknown): Appearance {
  return value === 'light' || value === 'dark' ? value : 'system';
}

/**
 * Shows the app in the given mode, and the window's title bar with it. A
 * title bar that can't follow keeps Windows' own theme; the app's colours
 * change regardless.
 */
export function applyAppearance(value: unknown, root: HTMLElement = document.documentElement): Appearance {
  const appearance = toAppearance(value);
  root.dataset.theme = appearance;
  try {
    api.setWindowTheme(appearance);
  } catch {
    // Not in LeGaJ's window: there's no title bar to theme.
  }
  try {
    localStorage.setItem(STORAGE_KEY, appearance);
  } catch {
    // Storage is off: the next start paints System until the settings load.
  }
  return appearance;
}

/** The mode chosen last time, for the first paint. */
export function rememberedAppearance(): Appearance {
  try {
    return toAppearance(localStorage.getItem(STORAGE_KEY));
  } catch {
    return 'system';
  }
}
