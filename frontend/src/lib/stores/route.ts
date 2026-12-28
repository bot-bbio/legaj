import { get, writable } from 'svelte/store';

import { DEFAULT_SECTION, type SectionId } from '../nav';

/** The visible top-level section. Any component may navigate (e.g. onboarding's Finish). */
export const route = writable<SectionId>(DEFAULT_SECTION);

/** A job page's sections, in the order of its tabs (R50). */
export const JOB_SECTIONS = [
  { id: 'details', label: 'Details' },
  { id: 'letter', label: 'Letter' },
  { id: 'answers', label: 'Answers' },
  { id: 'interviews', label: 'Interviews' },
  { id: 'files', label: 'Files' },
] as const;

export type JobSection = (typeof JOB_SECTIONS)[number]['id'];

/** The Details fields a click on a table cell lands in (D63). */
export type DetailsField = 'company' | 'role' | 'location' | 'notes';

export function isDetailsField(s: string | null | undefined): s is DetailsField {
  return s === 'company' || s === 'role' || s === 'location' || s === 'notes';
}

/** A job page open inside the Pipeline tab (R50). */
export interface JobRoute {
  readonly id: number;
  readonly section: JobSection;
  /** The Details field to focus, from a click on its cell (D63). */
  readonly focus?: DetailsField;
}

/** The job page in view, or null for the Pipeline table. */
export const jobRoute = writable<JobRoute | null>(null);

// ---- Leaving with unsaved changes asks first (R51)

let unsaved: (() => boolean) | null = null;

/**
 * A move waiting for the user's answer: Discard runs it, Keep editing
 * drops it. The view that holds the edits shows the question.
 */
export const pendingLeave = writable<(() => void) | null>(null);

/** Registers the view whose edits a move would lose; returns the release. */
export function guardLeave(hasUnsaved: () => boolean): () => void {
  unsaved = hasUnsaved;
  return () => {
    if (unsaved === hasUnsaved) unsaved = null;
    pendingLeave.set(null);
  };
}

/**
 * Makes a move that leaves the view in sight, once the user agrees when
 * that view holds unsaved edits. Every move away goes through here (R51).
 */
export function askToLeave(move: () => void): void {
  if (unsaved?.()) {
    pendingLeave.set(move);
    return;
  }
  move();
}

/** Discard the edits and make the move that was waiting. */
export function discardAndLeave(): void {
  const move = get(pendingLeave);
  pendingLeave.set(null);
  move?.();
}

/** Stay, with the edits. */
export function keepEditing(): void {
  pendingLeave.set(null);
}

// ---- Moves

/**
 * Shows a tab. A tab always opens on its own main view, so a job page closes.
 * first runs only if the move is made, just before it: Keep editing drops both.
 */
export function navigate(section: SectionId, first?: () => void): void {
  askToLeave(() => {
    first?.();
    jobRoute.set(null);
    route.set(section);
  });
}

/** Opens a job's page inside the Pipeline tab (R50), on one of its sections. */
export function openJob(id: number, section: JobSection = 'details', focus?: DetailsField): void {
  askToLeave(() => {
    route.set('pipeline');
    jobRoute.set(focus === undefined ? { id, section } : { id, section, focus });
  });
}

/** Back to the Pipeline table, as it was left. */
export function closeJob(): void {
  askToLeave(() => jobRoute.set(null));
}
