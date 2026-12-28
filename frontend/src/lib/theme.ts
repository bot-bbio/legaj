/**
 * The brand theme's mode (R76, R108). LeGaJ 3.0 has one look, Daylight:
 * night mode waits for 3.1 (D120), so NIGHT_MODE is off and every stored
 * choice shows as Light. With it on, System, Light and Dark work as before:
 * style.css gives every colour token two values and `color-scheme` chooses
 * between them, through `data-theme` on <html>.
 */
import { api } from './api';

/** On, this brings night mode back, with Settings' Appearance choice (3.1, D120). */
export const NIGHT_MODE: boolean = false;

export type Appearance = 'system' | 'light' | 'dark';

/** The choices, in the order Settings shows them once night mode is on. */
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
 * change regardless. With night mode off the mode is always Light, and the
 * remembered choice is left alone, for when it's back.
 */
export function applyAppearance(
  value: unknown,
  root: HTMLElement = document.documentElement,
  nightMode: boolean = NIGHT_MODE,
): Appearance {
  const appearance = nightMode ? toAppearance(value) : 'light';
  root.dataset.theme = appearance;
  try {
    api.setWindowTheme(appearance);
  } catch {
    // Not in LeGaJ's window: there's no title bar to theme.
  }
  if (!nightMode) return appearance;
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
