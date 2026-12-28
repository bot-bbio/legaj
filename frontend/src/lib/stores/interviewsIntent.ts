import { get, writable } from 'svelte/store';

import { navigate } from './route';

/** The Interviews tab's sub-tabs (R73). */
export type InterviewsTab = 'upcoming' | 'followups' | 'past';

export const INTERVIEWS_TABS: readonly { id: InterviewsTab; label: string }[] = [
  { id: 'upcoming', label: 'Upcoming' },
  { id: 'followups', label: 'Follow-ups' },
  { id: 'past', label: 'Past' },
];

/** How Interviews should open when another tab sends the user there (R45). */
export interface InterviewsIntent {
  tab: InterviewsTab;
}

const pending = writable<InterviewsIntent | null>(null);

/** Switches to Interviews, on the sub-tab the intent names. */
export function openInterviews(intent: InterviewsIntent): void {
  pending.set(intent);
  navigate('interviews');
}

/** Interviews takes the intent once, as it opens; a later visit opens on Upcoming. */
export function takeInterviewsIntent(): InterviewsIntent | null {
  const intent = get(pending);
  pending.set(null);
  return intent;
}
