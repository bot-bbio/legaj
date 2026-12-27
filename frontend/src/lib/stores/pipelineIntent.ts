import { get, writable } from 'svelte/store';

import type { Stage } from '../api';
import { navigate } from './route';

/** How Pipeline should open when another tab sends the user there (R45). */
export interface PipelineIntent {
  /** Show only this stage's rows. */
  stage?: Stage;
  /** Show only the rows with a letter waiting for review. */
  waiting?: boolean;
  /** Open with Paste job ready to fill in (R110). */
  paste?: boolean;
}

const pending = writable<PipelineIntent | null>(null);

/** Switches to Pipeline, opened as the intent says. */
export function openPipeline(intent: PipelineIntent): void {
  pending.set(intent);
  navigate('pipeline');
}

/** Pipeline takes the intent once, as it opens; a later visit opens plain. */
export function takePipelineIntent(): PipelineIntent | null {
  const intent = get(pending);
  pending.set(null);
  return intent;
}
