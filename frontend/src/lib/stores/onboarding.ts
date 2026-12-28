import { writable } from 'svelte/store';

import { api, type StepID } from '../api';
import { entityStore } from './entity';
import { askToLeave } from './route';

/**
 * Setup progress (R7). Steps complete as their data appears, so the store
 * listens to every entity a step depends on.
 */
export const onboardingStore = entityStore(['settings', 'resume', 'profile', 'application'], () => api.onboardingState());

const STEPS: readonly string[] = ['key', 'folder', 'resume', 'profile', 'letter', 'clipper'];

export function isStepID(id: string): id is StepID {
  return STEPS.includes(id);
}

/** A wizard step: Welcome, then the setup steps (R65). */
export type WizardStep = 'welcome' | StepID;

/** Whether the wizard is showing, and at which step. */
export const wizard = writable<{ open: boolean; step: WizardStep }>({ open: false, step: 'welcome' });

/** Opens the wizard; first run and "Run setup again" open it at Welcome (R65). */
export function openWizard(step: WizardStep = 'welcome'): void {
  wizard.set({ open: true, step });
}

/**
 * Opens the wizard from inside the app, such as from the setup checklist:
 * like any move away, it asks first when there are unsaved edits (R51).
 */
export function openSetup(step: WizardStep = 'welcome'): void {
  askToLeave(() => openWizard(step));
}

export function closeWizard(): void {
  wizard.set({ open: false, step: 'welcome' });
}
