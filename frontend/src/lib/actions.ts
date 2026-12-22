import type { ApplicationRow } from './api';

/** One thing a Pipeline row can do, as its actions list it (R48). */
export interface RowAction {
  readonly label: string;
  readonly run: () => void;
}

/** A row's one primary action (R48). */
export type PrimaryKind = 'review' | 'generate' | 'answers' | 'posting' | 'followup' | 'prepare';

/** What the row's ⋯ button lists, in this order. */
export type MenuKind = 'posting' | 'letter' | 'resume' | 'answers' | 'delete';

export const PRIMARY_LABELS: Readonly<Record<PrimaryKind, string>> = {
  review: 'Review',
  generate: 'Generate letter',
  answers: 'Write answers',
  posting: 'Open posting',
  followup: 'Follow up',
  prepare: 'Prepare',
};

export const MENU_LABELS: Readonly<Record<MenuKind, string>> = {
  posting: 'Open posting',
  letter: 'Open letter',
  resume: 'Open resume sent',
  answers: 'Answers',
  delete: 'Delete',
};

/** What a row's actions depend on besides the row itself. */
export interface RowState {
  /** A follow-up for this application is due now (R28). */
  followUpDue: boolean;
}

/**
 * At most one primary action, by stage and state (R48). Lead: Review when a
 * draft waits, else Generate letter, or Write answers when only answers are
 * wanted. Ready: Open posting. Applied: Follow up when one is due.
 * Interviewing: Prepare. The closed stages and Offer: none.
 */
export function primaryAction(row: ApplicationRow, state: RowState): PrimaryKind | null {
  switch (row.stage) {
    case 'lead':
      if (row.draftWaiting) return 'review';
      return row.materials === 'answers' ? 'answers' : 'generate';
    case 'ready':
      return row.url ? 'posting' : null;
    case 'applied':
      return state.followUpDue ? 'followup' : null;
    case 'interviewing':
      return 'prepare';
    default:
      return null;
  }
}

/**
 * The ⋯ list (R48), each only when it applies: the posting when there's a
 * link, the letter once one is approved, the resume sent once applied.
 * The primary action isn't listed twice.
 */
export function menuItems(row: ApplicationRow, primary: PrimaryKind | null): MenuKind[] {
  const out: MenuKind[] = [];
  if (row.url && primary !== 'posting') out.push('posting');
  if (row.letterVersion > 0) out.push('letter');
  if (row.appliedAt !== '') out.push('resume');
  if (primary !== 'answers') out.push('answers');
  out.push('delete');
  return out;
}
