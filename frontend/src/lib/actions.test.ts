import { describe, expect, it } from 'vitest';

import {
  PRIMARY_LABELS,
  letterJobOf,
  menuItems,
  primaryAction,
  type MenuKind,
  type PrimaryKind,
  type RowState,
} from './actions';
import type { ApplicationRow } from './api';

const row = (over: Partial<ApplicationRow>): ApplicationRow => ({
  id: 1,
  company: 'Acme',
  role: 'Dev',
  location: '',
  url: '',
  stage: 'lead',
  source: 'clip',
  materials: 'letter',
  letterVersion: 0,
  notes: '',
  draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z',
  appliedAt: '',
  ...over,
});

const APPLIED = '2026-11-02T09:00:00Z';

describe('R48 the primary action, for every stage and state', () => {
  const cases: [string, Partial<ApplicationRow>, boolean, PrimaryKind | null][] = [
    ['Lead, letter wanted', { stage: 'lead', materials: 'letter' }, false, 'generate'],
    ['Lead, letter and answers wanted', { stage: 'lead', materials: 'both' }, false, 'generate'],
    ['Lead, nothing chosen yet', { stage: 'lead', materials: '' }, false, 'generate'],
    ['Lead, answers only', { stage: 'lead', materials: 'answers' }, false, 'answers'],
    ['Lead, a draft waiting', { stage: 'lead', materials: 'letter', draftWaiting: true }, false, 'review'],
    ['Lead, a draft waiting, answers only', { stage: 'lead', materials: 'answers', draftWaiting: true }, false, 'review'],
    ['Ready with a link', { stage: 'ready', url: 'https://jobs.example.com/1' }, false, 'posting'],
    ['Ready without a link', { stage: 'ready' }, false, null],
    ['Applied, nothing due', { stage: 'applied', appliedAt: APPLIED }, false, null],
    ['Applied, a follow-up due', { stage: 'applied', appliedAt: APPLIED }, true, 'followup'],
    ['Interviewing', { stage: 'interviewing', appliedAt: APPLIED }, false, 'prepare'],
    ['Interviewing, a follow-up due', { stage: 'interviewing', appliedAt: APPLIED }, true, 'prepare'],
    ['Offer', { stage: 'offer', appliedAt: APPLIED }, true, null],
    ['Rejected', { stage: 'rejected', appliedAt: APPLIED }, true, null],
    ['Withdrawn', { stage: 'withdrawn', appliedAt: APPLIED }, true, null],
    ['Ghosted', { stage: 'ghosted', appliedAt: APPLIED }, true, null],
  ];
  it.each(cases)('%s', (_name, over, due, want) => {
    expect(primaryAction(row(over), { followUpDue: due })).toBe(want);
  });
});

describe('R48 the ⋯ list, each item only when it applies', () => {
  const cases: [string, Partial<ApplicationRow>, MenuKind[]][] = [
    ['a new Lead', { stage: 'lead' }, ['answers', 'delete']],
    ['a Lead with a link', { stage: 'lead', url: 'https://jobs.example.com/1' }, ['posting', 'answers', 'delete']],
    ['answers only: Write answers is the button', { stage: 'lead', materials: 'answers' }, ['delete']],
    ['Ready: the link is the button', { stage: 'ready', url: 'https://x.example/1', letterVersion: 1 }, ['letter', 'answers', 'files', 'delete']],
    [
      'Applied with everything',
      { stage: 'applied', url: 'https://x.example/1', letterVersion: 2, appliedAt: APPLIED },
      ['posting', 'letter', 'resume', 'answers', 'files', 'delete'],
    ],
    ['Ghosted, applied, no link', { stage: 'ghosted', appliedAt: APPLIED }, ['resume', 'answers', 'delete']],
  ];
  it.each(cases)('%s', (_name, over, want) => {
    const r = row(over);
    expect(menuItems(r, primaryAction(r, { followUpDue: false }))).toEqual(want);
  });
});

describe('R48/R52 a Lead follows its letter job, which the Review panel used to show', () => {
  const cases: [string, Partial<ApplicationRow>, RowState['letterJob'], PrimaryKind | null][] = [
    ['queued', { stage: 'lead' }, 'queued', 'drafting'],
    ['being written', { stage: 'lead' }, 'running', 'drafting'],
    ['being written again over a waiting draft', { stage: 'lead', draftWaiting: true }, 'running', 'drafting'],
    ['failed', { stage: 'lead' }, 'failed', 'failed'],
    ['failed, answers only', { stage: 'lead', materials: 'answers' }, 'failed', 'failed'],
    ['failed after drafting: the draft is there to review', { stage: 'lead', draftWaiting: true }, 'failed', 'review'],
    ['no job', { stage: 'lead' }, undefined, 'generate'],
    ['moved on from Lead while drafting', { stage: 'ready', url: 'https://x.example/1' }, 'running', 'posting'],
  ];
  it.each(cases)('%s', (_name, over, job, want) => {
    expect(primaryAction(row(over), { followUpDue: false, letterJob: job })).toBe(want);
  });

  it('says what is happening', () => {
    expect(PRIMARY_LABELS.drafting).toBe('Drafting\u2026');
    expect(PRIMARY_LABELS.failed).toBe('Letter failed');
  });

  it.each([
    ['queued', 'queued'],
    ['running', 'running'],
    ['failed', 'failed'],
    ['draft', undefined],
    ['done', undefined],
  ] as const)('a %s item is the job %s', (status, want) => {
    expect(letterJobOf(status)).toBe(want);
  });
});
