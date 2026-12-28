import { writable, type Readable } from 'svelte/store';

import { navigate } from './route';

/** Settings' tabs (R112), in order. */
export const SETTINGS_TABS = [
  { id: 'basic', label: 'Basic' },
  { id: 'logistics', label: 'Logistics' },
] as const;
export type SettingsTab = (typeof SETTINGS_TABS)[number]['id'];

/** The parts a link can lead to, and the tab that holds each one. */
export const SETTINGS_PARTS = {
  preferences: 'basic',
  clipper: 'basic',
  setup: 'basic',
  folder: 'logistics',
  key: 'logistics',
  models: 'logistics',
} as const satisfies Record<string, SettingsTab>;
export type SettingsPart = keyof typeof SETTINGS_PARTS;

const pending = writable<SettingsPart | null>(null);

/**
 * The part Settings should show next. Settings listens to it, not only as it
 * opens: the reinstall banner also shows on Settings itself.
 */
export const settingsIntent: Readable<SettingsPart | null> = { subscribe: pending.subscribe };

/** Goes to Settings, on the tab that holds the part, scrolled to it. */
export function openSettings(part: SettingsPart): void {
  navigate('settings', () => pending.set(part));
}

/** Settings has shown the part, or has closed: the next visit opens plain. */
export function clearSettingsIntent(): void {
  pending.set(null);
}
