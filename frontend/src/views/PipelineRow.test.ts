import { render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  Answer,
  ApplicationRow,
  DeleteResult,
  Draft,
  DueView,
  FollowupDraft,
  FollowupKind,
  GenerateResult,
  ReviewItem,
  RoundLists,
  StageResult,
  Suggestion,
} from '../lib/api';
import type { EntityChange } from '../lib/events';

// A controllable change feed, so a test can play the backend's refresh.
const listeners = new Set<(c: EntityChange) => void>();
vi.mock('../lib/events', () => ({
  onEntityChanged: (cb: (c: EntityChange) => void) => {
    listeners.add(cb);
    return () => listeners.delete(cb);
  },
}));
function emit(c: EntityChange): void {
  for (const l of listeners) l(c);
}

const row = (id: number, company: string, stage: string, extra: Partial<ApplicationRow> = {}): ApplicationRow => ({
  id,
  company,
  role: `Role ${id}`,
  location: '',
  url: '',
  stage,
  source: 'clip',
  materials: 'letter',
  letterVersion: 0,
  notes: '',
  draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z',
  appliedAt: '',
  ...extra,
});

const applied = '2026-11-02T09:00:00Z';

const rows: ApplicationRow[] = [
  row(1, 'Acme', 'lead', { draftWaiting: true }),
  row(2, 'Globex', 'lead'),
  row(3, 'Initech', 'lead', { materials: 'answers' }),
  row(4, 'Hooli', 'ready', { url: 'https://jobs.example.com/4', letterVersion: 2 }),
  row(5, 'Wayne', 'applied', { url: 'https://jobs.example.com/5', appliedAt: applied }),
  row(6, 'Stark', 'interviewing', { appliedAt: applied }),
  row(7, 'Pied Piper', 'offer', { appliedAt: applied }),
  row(8, 'Wonka', 'applied', { appliedAt: applied }),
];

const due = (kind: string, appId: number, company: string): DueView => ({
  kind,
  appId,
  roundId: 0,
  company,
  role: '',
  interviewer: '',
  dueSince: '2026-11-09T09:00:00Z',
  daysSince: 7,
});

const api = {
  // The job page's letter focus (R94): Default, no tags to pick.
  letterFocus: vi.fn(() =>
    Promise.resolve({
      kind: '',
      matched: [],
      picked: false,
      pickGone: false,
      emphasisGone: false,
      featured: [],
      count: 2,
      keySkills: [],
      tags: [],
    }),
  ),
  listApplications: vi.fn<() => Promise<ApplicationRow[]>>(),
  followupsDue: vi.fn<() => Promise<DueView[]>>(),
  followupDraft: vi.fn<(k: FollowupKind, appId: number, roundId: number) => Promise<FollowupDraft>>(
    (kind, appId, roundId) =>
      Promise.resolve({
        kind,
        appId,
        roundId,
        to: '',
        subject: 'Following up',
        body: '',
        due: { kind, roundId },
        model: '',
        edited: false,
        problems: [],
        warnings: [],
      }),
  ),
  generateLetters: vi.fn<(ids: number[]) => Promise<GenerateResult>>(),
  reviewQueue: vi.fn<() => Promise<ReviewItem[]>>(),
  listAnswers: vi.fn<(appId: number) => Promise<Answer[]>>(),
  answerBank: vi.fn<() => Promise<Answer[]>>(),
  getDraft: vi.fn<(id: number) => Promise<Draft>>(() => new Promise(() => {})),
  interviewLists: vi.fn<() => Promise<RoundLists>>(() => Promise.resolve({ upcoming: [], past: [] })),
  suggestAnswers: vi.fn<(q: string) => Promise<Suggestion[]>>(),
  openPosting: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  openLetter: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  openResume: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  setStage: vi.fn<(ids: number[], stage: string) => Promise<StageResult>>(),
  deleteApplications: vi.fn<(ids: number[]) => Promise<DeleteResult>>(),
};
vi.mock('../lib/api', () => ({ api }));

const { default: Pipeline } = await import('./Pipeline.svelte');
const { closeJob, jobRoute, navigate, route } = await import('../lib/stores/route');

async function rowOf(company: string): Promise<HTMLElement> {
  const box = await screen.findByRole('checkbox', { name: new RegExp(`^select ${company},`, 'i') });
  const r = box.closest('[role="row"]');
  if (!(r instanceof HTMLElement)) throw new Error(`${company} row missing`);
  return r;
}

/** The row's buttons other than ⋯: its primary action, if any. */
async function primaryOf(company: string): Promise<string[]> {
  const r = await rowOf(company);
  return within(r)
    .getAllByRole('button')
    .filter((b) => b.getAttribute('aria-label') !== `Actions for ${company}`)
    .map((b) => b.textContent.trim());
}

async function menuOf(user: ReturnType<typeof userEvent.setup>, company: string): Promise<string[]> {
  await user.click(within(await rowOf(company)).getByRole('button', { name: `Actions for ${company}` }));
  const group = screen.getByRole('group', { name: `Actions for ${company}` });
  const items = within(group)
    .getAllByRole('button')
    .map((b) => b.textContent.trim());
  await user.keyboard('{Escape}');
  return items;
}

describe('R48 the Actions column', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    listeners.clear();
    closeJob();
    navigate('pipeline');
    api.listApplications.mockResolvedValue(rows);
    api.followupsDue.mockResolvedValue([due('applied_nudge', 5, 'Wayne'), due('thank_you', 8, 'Wonka')]);
    api.generateLetters.mockImplementation((ids) => Promise.resolve({ queued: ids, skipped: [] }));
    api.reviewQueue.mockResolvedValue([]);
    api.listAnswers.mockResolvedValue([]);
    api.answerBank.mockResolvedValue([]);
    api.suggestAnswers.mockResolvedValue([]);
  });

  it('shows at most one primary button, chosen by stage and state', async () => {
    render(Pipeline);
    await screen.findByRole('button', { name: 'Follow up for Wayne' });
    expect(await primaryOf('Acme')).toEqual(['Review']);
    expect(await primaryOf('Globex')).toEqual(['Generate letter']);
    expect(await primaryOf('Initech')).toEqual(['Write answers']);
    expect(await primaryOf('Hooli')).toEqual(['Open posting']);
    expect(await primaryOf('Wayne')).toEqual(['Follow up']);
    expect(await primaryOf('Stark')).toEqual(['Prepare']);
    expect(await primaryOf('Pied Piper')).toEqual([]);
    // A thank-you isn't the applied nudge: Wonka has nothing due.
    expect(await primaryOf('Wonka')).toEqual([]);
  });

  it('a drafted letter turns Generate letter into Review', async () => {
    render(Pipeline);
    await screen.findByRole('button', { name: 'Generate letter for Globex' });
    // A finished draft changes only documents.
    api.listApplications.mockResolvedValue(rows.map((r) => (r.id === 2 ? { ...r, draftWaiting: true } : r)));
    emit({ entity: 'document', ids: [2] });
    expect(await screen.findByRole('button', { name: 'Review for Globex' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Generate letter for Globex' })).not.toBeInTheDocument();
  });

  it('Review opens the job page on its letter', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: 'Review for Acme' }));
    expect(get(jobRoute)).toEqual({ id: 1, section: 'letter' });
    expect(await screen.findByRole('tabpanel', { name: 'Letter' })).toBeInTheDocument();
  });

  it('Generate letter queues that row and opens its letter', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: 'Generate letter for Globex' }));
    expect(api.generateLetters).toHaveBeenCalledWith([2]);
    expect(await screen.findByRole('tabpanel', { name: 'Letter' })).toBeInTheDocument();
    expect(get(jobRoute)).toEqual({ id: 2, section: 'letter' });
  });

  it('a refused Generate letter says why and stays on the table', async () => {
    api.generateLetters.mockResolvedValue({ queued: [], skipped: [{ appId: 2, reason: 'Upload your resume first.' }] });
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: 'Generate letter for Globex' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Upload your resume first.');
    expect(get(jobRoute)).toBeNull();
  });

  it('Write answers opens the job page on its answers', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: 'Write answers for Initech' }));
    expect(get(jobRoute)).toEqual({ id: 3, section: 'answers' });
    // The job page's Answers section, not V2's side panel (R74).
    const panel = await screen.findByRole('tabpanel', { name: 'Answers' });
    expect(within(panel).getByRole('textbox', { name: /^Question/ })).toBeInTheDocument();
    expect(screen.queryByRole('complementary')).toBeNull();
  });

  it('Open posting opens it through the backend', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: 'Open posting for Hooli' }));
    expect(api.openPosting).toHaveBeenCalledWith(4);
  });

  it('Follow up and Prepare open the job page on its interviews', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: 'Follow up for Wayne' }));
    expect(get(jobRoute)).toEqual({ id: 5, section: 'interviews' });
    const panel = await screen.findByRole('tabpanel', { name: 'Interviews' });
    // The job page's composer is open on the follow-up, ready to send (R73).
    const item = await within(panel).findByRole('article', { name: 'Follow-up: Wayne' });
    expect(await within(item).findByRole('textbox', { name: 'Subject' })).toHaveValue('Following up');
    expect(get(route)).toBe('pipeline');

    await user.click(screen.getByRole('button', { name: '← Back to Pipeline' }));
    await user.click(await screen.findByRole('button', { name: 'Prepare for Stark' }));
    expect(get(jobRoute)).toEqual({ id: 6, section: 'interviews' });
  });

  it('⋯ lists only what applies, never the primary action twice', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    expect(await menuOf(user, 'Globex')).toEqual(['Answers', 'Delete']);
    expect(await menuOf(user, 'Initech')).toEqual(['Delete']);
    expect(await menuOf(user, 'Hooli')).toEqual(['Open letter', 'Answers', 'Show in Files', 'Delete']);
    expect(await menuOf(user, 'Wayne')).toEqual(['Open posting', 'Open resume sent', 'Answers', 'Delete']);
  });

  it('the menu’s items do what they say', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    const pick = async (company: string, item: string): Promise<void> => {
      await user.click(within(await rowOf(company)).getByRole('button', { name: `Actions for ${company}` }));
      await user.click(within(screen.getByRole('group', { name: `Actions for ${company}` })).getByRole('button', { name: item }));
    };
    await pick('Wayne', 'Open posting');
    expect(api.openPosting).toHaveBeenCalledWith(5);
    await pick('Hooli', 'Open letter');
    expect(api.openLetter).toHaveBeenCalledWith(4);
    await pick('Wayne', 'Open resume sent');
    expect(api.openResume).toHaveBeenCalledWith(5);
    await pick('Globex', 'Answers');
    expect(get(jobRoute)).toEqual({ id: 2, section: 'answers' });
    // The job page's Answers section, not V2's side panel (R74).
    const panel = await screen.findByRole('tabpanel', { name: 'Answers' });
    expect(within(panel).getByRole('textbox', { name: /^Question/ })).toBeInTheDocument();
    expect(screen.queryByRole('complementary')).toBeNull();
  });

  it('Delete deletes that row alone, with Undo, and leaves the selection be', async () => {
    api.deleteApplications.mockImplementation((ids) => Promise.resolve({ undoId: 'u1', ids: [...ids] }));
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(within(await rowOf('Acme')).getByRole('checkbox'));
    await user.click(within(await rowOf('Globex')).getByRole('button', { name: 'Actions for Globex' }));
    await user.click(within(screen.getByRole('group', { name: 'Actions for Globex' })).getByRole('button', { name: 'Delete' }));
    expect(api.deleteApplications).toHaveBeenCalledWith([2]);
    const toast = await screen.findByText(/deleted 1 application\b/i);
    expect(within(toast.closest('[role="status"]') ?? toast).getByRole('button', { name: /undo/i })).toBeInTheDocument();
    expect(screen.getByText(/1 selected/i)).toBeInTheDocument();
  });

  it('a failed delete says why', async () => {
    api.deleteApplications.mockRejectedValue('LeGaJ couldn’t delete that application.');
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(within(await rowOf('Globex')).getByRole('button', { name: 'Actions for Globex' }));
    await user.click(within(screen.getByRole('group', { name: 'Actions for Globex' })).getByRole('button', { name: 'Delete' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('LeGaJ couldn’t delete that application.');
  });
});

describe('R49 the stage control in each row', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    listeners.clear();
    closeJob();
    api.listApplications.mockResolvedValue(rows);
    api.followupsDue.mockResolvedValue([]);
  });

  it('shows the new stage after one store refresh, without reloading the table', async () => {
    api.setStage.mockResolvedValue({ changed: [2], skipped: [] });
    const user = userEvent.setup();
    render(Pipeline);
    const globex = await rowOf('Globex');
    await user.selectOptions(within(globex).getByRole('combobox', { name: 'Stage for Globex' }), 'applied');
    expect(api.setStage).toHaveBeenCalledWith([2], 'applied');

    // Go saves the move and reports the change: one refresh shows it.
    api.listApplications.mockResolvedValue(rows.map((r) => (r.id === 2 ? { ...r, stage: 'applied', appliedAt: applied } : r)));
    emit({ entity: 'application', ids: [2] });
    const control = (): Element | null =>
      within(globex).getByRole('combobox', { name: 'Stage for Globex' }).closest('.control');
    await waitFor(() => expect(control()?.classList).toContain('stage-applied'));
    expect(api.listApplications).toHaveBeenCalledTimes(2);
    // The same row, updated in place: the table wasn't rebuilt.
    expect(await rowOf('Globex')).toBe(globex);
    expect(await primaryOf('Globex')).toEqual([]);
  });

  it('moves that row to any stage in one action', async () => {
    api.setStage.mockResolvedValue({ changed: [7], skipped: [] });
    const user = userEvent.setup();
    render(Pipeline);
    const stage = within(await rowOf('Pied Piper')).getByRole('combobox', { name: 'Stage for Pied Piper' });
    expect(stage).toHaveValue('offer');
    await user.selectOptions(stage, 'lead');
    expect(api.setStage).toHaveBeenCalledTimes(1);
    expect(api.setStage).toHaveBeenCalledWith([7], 'lead');
  });

  it('shows why a move was refused', async () => {
    api.setStage.mockResolvedValue({ changed: [], skipped: [{ id: 2, reason: 'That application no longer exists.' }] });
    const user = userEvent.setup();
    render(Pipeline);
    const stage = within(await rowOf('Globex')).getByRole('combobox', { name: 'Stage for Globex' });
    await user.selectOptions(stage, 'applied');
    expect(await screen.findByRole('alert')).toHaveTextContent('That application no longer exists.');
    expect(stage).toHaveValue('lead');
  });
});
