import type { ApplicationRow } from './api';

/** One thing a Pipeline row can do, as its actions list it (R48). */
export interface RowAction {
  readonly label: string;
  readonly run: () => void;
}

/** A row's one primary action (R48). */
export type PrimaryKind =
  | 'saved'
  | 'drafting'
  | 'failed'
  | 'review'
  | 'generate'
  | 'answers'
  | 'posting'
  | 'followup'
  | 'prepare';

/** What the row's ⋯ button lists, in this order. */
export type MenuKind = 'posting' | 'letter' | 'resume' | 'answers' | 'files' | 'delete';

export const PRIMARY_LABELS: Readonly<Record<PrimaryKind, string>> = {
  saved: 'Letter saved · Open',
  drafting: 'Drafting…',
  failed: 'Letter failed',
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
  files: 'Show in Files',
  delete: 'Delete',
};

/** What a row's actions depend on besides the row itself. */
export interface RowState {
  /** A follow-up for this application is due now (R28). */
  followUpDue: boolean;
  /** Its letter job, while one is waiting, drafting, or failed (R23). */
  letterJob?: 'queued' | 'running' | 'failed' | undefined;
  /** This session's single Generate made its PDF straight away (R99), not yet opened. */
  saved?: boolean;
}

/** A review item's status as a row's letter job; a waiting draft isn't one. */
export function letterJobOf(status: string): RowState['letterJob'] {
  return status === 'queued' || status === 'running' || status === 'failed' ? status : undefined;
}

/**
 * At most one primary action, by stage and state (R48). Lead: Drafting…
 * while its letter is queued or being written, Review when a draft waits,
 * Letter failed when the last try failed (each opens the Letter section),
 * else Generate letter, or Write answers when only answers are wanted. Ready: Open posting. Applied: Follow up when one is due.
 * Interviewing: Prepare. The closed stages and Offer: none. Whatever the
 * stage, Letter saved · Open first, once a single Generate with Skip review
 * on has made the PDF (R99: a letter-only Lead is Ready by then).
 */
export function primaryAction(row: ApplicationRow, state: RowState): PrimaryKind | null {
  if (state.saved === true) return 'saved';
  switch (row.stage) {
    case 'lead':
      if (state.letterJob === 'queued' || state.letterJob === 'running') return 'drafting';
      if (row.draftWaiting) return 'review';
      if (state.letterJob === 'failed') return 'failed';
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
 * link, the letter and Show in Files once one is approved, the resume
 * sent once applied. The primary action isn't listed twice.
 */
export function menuItems(row: ApplicationRow, primary: PrimaryKind | null): MenuKind[] {
  const out: MenuKind[] = [];
  if (row.url && primary !== 'posting') out.push('posting');
  if (row.letterVersion > 0) out.push('letter');
  if (row.appliedAt !== '') out.push('resume');
  if (primary !== 'answers') out.push('answers');
  if (row.letterVersion > 0) out.push('files');
  out.push('delete');
  return out;
}
