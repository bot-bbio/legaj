import { render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  ApplicationRow,
  ApproveAllResult,
  DocumentVersion,
  Draft,
  GenerateResult,
  Materials,
  ReviewItem,
  SettingsView,
} from '../lib/api';
import type { EntityChange } from '../lib/events';

// A controllable change feed, so a test can play the backend finishing a job.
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

const row = (
  id: number,
  company: string,
  stage: string,
  materials: Materials = 'letter',
  extra: Partial<ApplicationRow> = {},
): ApplicationRow => ({
  id,
  company,
  role: `Role ${id}`,
  location: '',
  url: '',
  stage,
  source: 'clip',
  materials,
  letterVersion: 0,
  notes: '',
  draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z',
  appliedAt: '',
  ...extra,
});
const drafted = (id: number, company: string): ApplicationRow => row(id, company, 'lead', 'letter', { draftWaiting: true });

const item = (appId: number, company: string, status: ReviewItem['status'], reason = ''): ReviewItem => ({
  appId,
  company,
  role: `Role ${appId}`,
  status,
  reason,
  model: status === 'draft' ? 'gemini-3.1-flash-lite' : '',
});

/** Settings with Skip review on or off (R99: on by default; R52's tests run with it off). */
const settingsView = (skipReview: boolean): SettingsView => ({
  settings: { models: [], skipReview, defaultMaterials: 'letter', followUpDays: 7, updateCheck: true, startWithWindows: false, appearance: 'system' },
  key: { saved: true, masked: '••••abcd' },
});

const api = {
  getSettings: vi.fn<() => Promise<SettingsView>>(() => Promise.resolve(settingsView(false))),
  saveSettings: vi.fn<(s: SettingsView['settings']) => Promise<SettingsView>>((s) => Promise.resolve({ settings: s, key: { saved: true, masked: '••••abcd' } })),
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
  followupsDue: vi.fn(() => Promise.resolve([])),
  generateLetters: vi.fn<(ids: number[]) => Promise<GenerateResult>>(),
  reviewQueue: vi.fn<() => Promise<ReviewItem[]>>(),
  approveLetter: vi.fn<(id: number) => Promise<DocumentVersion>>(),
  approveAll: vi.fn<(ids: number[]) => Promise<ApproveAllResult>>(),
  dismissJob: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  setMaterials: vi.fn<(id: number, m: Materials) => Promise<ApplicationRow>>(),
  openLetter: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  showLetterFolder: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  getDraft: vi.fn<(id: number) => Promise<Draft>>(),
  saveDraft: vi.fn<(id: number, d: Draft) => Promise<Draft>>((_id, d) => Promise.resolve(d)),
};
const draft: Draft = {
  rev: 1,
  salutation: 'Dear Hiring Team,',
  opening: 'I am applying to Acme.',
  body: ['At Babbage & Co I wrote the first algorithm.', 'I would bring the same care to Acme.'],
  closing: 'I would welcome a conversation.',
  signOff: 'Sincerely,',
  tooLong: false,
};
vi.mock('../lib/api', () => ({ api }));

const { default: Pipeline } = await import('./Pipeline.svelte');
const { openPipeline } = await import('../lib/stores/pipelineIntent');
const { jobRoute, navigate, route } = await import('../lib/stores/route');

const select = async (company: string): Promise<void> => {
  const box = await screen.findByRole('checkbox', { name: new RegExp(`^select ${company},`, 'i') });
  await userEvent.click(box);
};
const back = (): Promise<void> => userEvent.click(screen.getByRole('button', { name: '← Back to Pipeline' }));

describe('R23/R43/R52 generate and review inside Pipeline', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    navigate('pipeline');
    listeners.clear();
    api.listApplications.mockResolvedValue([row(7, 'Acme', 'lead'), row(8, 'Globex', 'lead', 'answers')]);
    api.reviewQueue.mockResolvedValue([]);
    api.getDraft.mockResolvedValue(draft);
    api.generateLetters.mockImplementation((ids) => Promise.resolve({ queued: ids, skipped: [] }));
    api.approveLetter.mockImplementation((id) =>
      Promise.resolve({ documentId: 1, appId: id, version: 1, path: `documents/${id}_Acme/Acme_Cover_Letter_v1.pdf` }),
    );
  });

  it('a per-row Generate click enqueues one job (U6)', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: /generate letter for acme/i }));
    expect(api.generateLetters).toHaveBeenCalledTimes(1);
    expect(api.generateLetters).toHaveBeenCalledWith([7]);
  });

  it('R43/R52 lead to approved PDF in ≤2 clicks, on the job page, without leaving Pipeline', async () => {
    const user = userEvent.setup();
    let clicks = 0;
    const click = async (el: Element): Promise<void> => {
      clicks++;
      await user.click(el);
    };
    render(Pipeline);

    api.reviewQueue.mockResolvedValue([item(7, 'Acme', 'running')]);
    await click(await screen.findByRole('button', { name: /generate letter for acme/i }));
    const letter = await screen.findByRole('tabpanel', { name: 'Letter' });
    expect(await within(letter).findByText(/drafting/i)).toBeInTheDocument();

    // The background job finishes: Go reports a job change.
    api.reviewQueue.mockResolvedValue([item(7, 'Acme', 'draft')]);
    emit({ entity: 'job', ids: [7] });
    expect(await within(letter).findByText('Written by gemini-3.1-flash-lite.')).toBeInTheDocument();
    await click(await within(letter).findByRole('button', { name: /^approve letter$/i }));

    expect(api.approveLetter).toHaveBeenCalledWith(7);
    expect(await within(letter).findByText(/saved as version 1/i)).toBeInTheDocument();
    expect(clicks).toBeLessThanOrEqual(2);
    expect(get(route)).toBe('pipeline');
    expect(screen.getByRole('heading', { level: 1, name: 'Acme · Role 7' })).toBeInTheDocument();
  });

  it('no Review panel or Review button is left beside the table', async () => {
    api.reviewQueue.mockResolvedValue([item(7, 'Acme', 'draft')]);
    render(Pipeline);
    await screen.findByRole('checkbox', { name: /^select acme,/i });
    expect(screen.queryByRole('complementary')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Review' })).toBeNull();
  });

  it('each row follows its letter: Drafting…, then Review; a failure says so and opens why', async () => {
    const user = userEvent.setup();
    api.reviewQueue.mockResolvedValue([item(7, 'Acme', 'running')]);
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: 'Drafting… for Acme' }));
    expect(await within(screen.getByRole('tabpanel', { name: 'Letter' })).findByText('Drafting your letter…')).toBeInTheDocument();
    await back();

    api.reviewQueue.mockResolvedValue([item(7, 'Acme', 'failed', 'Gemini is busy right now. Try again in a minute.')]);
    emit({ entity: 'job', ids: [7] });
    await user.click(await screen.findByRole('button', { name: 'Letter failed for Acme' }));
    const letter = await screen.findByRole('tabpanel', { name: 'Letter' });
    expect(await within(letter).findByText(/gemini is busy/i)).toBeInTheDocument();
    await user.click(within(letter).getByRole('button', { name: 'Generate again' }));
    expect(api.generateLetters).toHaveBeenCalledWith([7]);
    await user.click(within(letter).getByRole('button', { name: 'Dismiss' }));
    expect(api.dismissJob).toHaveBeenCalledWith(7);
  });

  it('bulk Generate says the drafts are coming and where they show', async () => {
    const user = userEvent.setup();
    api.listApplications.mockResolvedValue([row(7, 'Acme', 'lead'), row(9, 'Initech', 'lead'), row(10, 'Hooli', 'applied')]);
    api.generateLetters.mockResolvedValue({ queued: [7, 9], skipped: [{ appId: 10, reason: 'Only leads get a letter.' }] });
    render(Pipeline);
    await select('Acme');
    await select('Initech');
    await select('Hooli');
    await user.click(screen.getByRole('button', { name: 'Generate letters' }));
    expect(api.generateLetters).toHaveBeenCalledWith([7, 9, 10]);
    expect(
      await screen.findByText('Drafting 2 letters: each row shows Review when its draft is ready. 1 skipped: Only leads get a letter.'),
    ).toBeInTheDocument();
    expect(get(jobRoute)).toBeNull();
  });

  it('R23 Approve all in the bulk bar approves the selected drafts and keeps failures with their reasons', async () => {
    const user = userEvent.setup();
    api.listApplications.mockResolvedValue([drafted(7, 'Acme'), drafted(8, 'Globex'), row(9, 'Initech', 'lead')]);
    api.reviewQueue.mockResolvedValue([item(7, 'Acme', 'draft'), item(8, 'Globex', 'draft'), item(9, 'Initech', 'running')]);
    api.approveAll.mockResolvedValue({
      approved: [{ documentId: 1, appId: 7, version: 1, path: 'p' }],
      failed: [{ appId: 8, reason: 'The letter doesn’t fit on one page. Shorten it and try again.' }],
    });
    render(Pipeline);
    await user.click(await screen.findByRole('checkbox', { name: /select all/i }));
    await user.click(screen.getByRole('button', { name: 'Approve all (2)' }));
    expect(api.approveAll).toHaveBeenCalledWith([7, 8]);
    expect(await screen.findByText(/approved 1 letter/i)).toBeInTheDocument();
    expect(screen.getByText(/globex.*doesn.t fit on one page/i)).toBeInTheDocument();
  });

  it('R22 an approved letter opens from its row, and from its job page right after approval', async () => {
    const user = userEvent.setup();
    api.listApplications.mockResolvedValue([{ ...row(7, 'Acme', 'ready'), letterVersion: 2 }, drafted(8, 'Globex')]);
    api.reviewQueue.mockResolvedValue([item(8, 'Globex', 'draft')]);
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: 'Actions for Acme' }));
    await user.click(within(screen.getByRole('group', { name: 'Actions for Acme' })).getByRole('button', { name: 'Open letter' }));
    expect(api.openLetter).toHaveBeenCalledWith(7);
    await user.click(screen.getByRole('button', { name: 'Actions for Globex' }));
    const globex = screen.getByRole('group', { name: 'Actions for Globex' });
    expect(within(globex).queryByRole('button', { name: 'Open letter' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Review for Globex' }));
    const letter = await screen.findByRole('tabpanel', { name: 'Letter' });
    await user.click(await within(letter).findByRole('button', { name: 'Approve letter' }));
    // The approval lands: the row has version 1 and nothing waits.
    api.listApplications.mockResolvedValue([{ ...row(7, 'Acme', 'ready'), letterVersion: 2 }, { ...row(8, 'Globex', 'lead'), letterVersion: 1 }]);
    api.reviewQueue.mockResolvedValue([]);
    emit({ entity: 'document', ids: [8] });
    expect(await within(letter).findByText('Version 1 is approved.')).toBeInTheDocument();
    await user.click(within(letter).getByRole('button', { name: 'Open letter' }));
    expect(api.openLetter).toHaveBeenLastCalledWith(8);
    await user.click(within(letter).getByRole('button', { name: 'Show in folder' }));
    expect(api.showLetterFolder).toHaveBeenCalledWith(8);
  });
});

describe('R52 Approve & next under "Waiting for review"', () => {
  // Table order (the list's order) differs from both ID order and the queue's.
  const tableOrder = [drafted(9, 'Initech'), row(4, 'Umbrella', 'lead'), drafted(3, 'Hooli'), drafted(7, 'Acme')];

  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    navigate('pipeline');
    listeners.clear();
    let approved = new Set<number>();
    api.listApplications.mockImplementation(() =>
      Promise.resolve(tableOrder.map((r) => (approved.has(r.id) ? { ...r, draftWaiting: false, letterVersion: 1 } : r))),
    );
    api.reviewQueue.mockImplementation(() =>
      Promise.resolve(
        [7, 3, 9].filter((id) => !approved.has(id)).map((id) => item(id, tableOrder.find((r) => r.id === id)?.company ?? '', 'draft')),
      ),
    );
    api.getDraft.mockResolvedValue(draft);
    api.approveLetter.mockImplementation((id) => {
      approved = new Set([...approved, id]);
      setTimeout(() => emit({ entity: 'document', ids: [id] }));
      return Promise.resolve({ documentId: id, appId: id, version: 1, path: 'p' });
    });
  });

  const heading = (): Promise<HTMLElement> => screen.findByRole('heading', { level: 1 });

  it('walks the drafts in table order, from the one opened, then stops', async () => {
    const user = userEvent.setup();
    openPipeline({ waiting: true });
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: 'Review for Hooli' }));
    expect(await heading()).toHaveTextContent('Hooli · Role 3');

    await user.click(await screen.findByRole('button', { name: 'Approve & next' }));
    await waitFor(async () => expect(await heading()).toHaveTextContent('Acme · Role 7'));
    expect(api.approveLetter).toHaveBeenLastCalledWith(3);
    expect(await screen.findByText('Hooli: saved as version 1.')).toBeInTheDocument();

    // Past the end of the table, the walk carries on from the top.
    await user.click(await screen.findByRole('button', { name: 'Approve & next' }));
    await waitFor(async () => expect(await heading()).toHaveTextContent('Initech · Role 9'));
    expect(api.approveLetter).toHaveBeenLastCalledWith(7);

    // The last draft left: plain Approve only.
    expect(await screen.findByRole('button', { name: 'Approve letter' })).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Approve & next' })).toBeNull());
  });

  it('R111: Approve & next follows the order shown', async () => {
    const user = userEvent.setup();
    openPipeline({ waiting: true });
    render(Pipeline);
    // By company: Acme, Hooli, Initech. In the list's own order, Hooli's next is Acme.
    await user.click(await screen.findByRole('button', { name: 'Company' }));
    await user.click(await screen.findByRole('button', { name: 'Review for Hooli' }));
    await user.click(await screen.findByRole('button', { name: 'Approve & next' }));
    await waitFor(async () => expect(await heading()).toHaveTextContent('Initech · Role 9'));
    expect(api.approveLetter).toHaveBeenLastCalledWith(3);
  });

  it('without the filter, a draft has Approve only', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: 'Review for Hooli' }));
    expect(await screen.findByRole('button', { name: 'Approve letter' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Approve & next' })).toBeNull();
  });

  it('R45 Review from Home opens Pipeline on the drafts waiting', async () => {
    openPipeline({ waiting: true });
    render(Pipeline);
    expect(await screen.findByRole('checkbox', { name: /^select initech,/i })).toBeInTheDocument();
    expect(screen.queryByRole('checkbox', { name: /^select umbrella,/i })).toBeNull();
    expect(within(screen.getByRole('group', { name: 'Show' })).getByRole('button', { name: /waiting for review/i })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
  });
});

describe('R99 bulk-first: Skip review on', () => {
  const NOTE = 'Letters go straight to PDF. Look over the first few on their job pages to make sure you like them.';

  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    navigate('pipeline');
    listeners.clear();
    api.getSettings.mockResolvedValue(settingsView(true));
    api.listApplications.mockResolvedValue([row(7, 'Acme', 'lead'), row(9, 'Initech', 'lead')]);
    api.reviewQueue.mockResolvedValue([]);
    api.generateLetters.mockImplementation((ids) => Promise.resolve({ queued: ids, skipped: [] }));
  });

  it('R99: single Generate stays on Pipeline and offers Open', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    // Settings load first: the row's Generate follows Skip review.
    await waitFor(() => expect(api.getSettings).toHaveBeenCalled());
    api.reviewQueue.mockResolvedValue([item(7, 'Acme', 'running')]);
    await user.click(await screen.findByRole('button', { name: /generate letter for acme/i }));
    expect(api.generateLetters).toHaveBeenCalledWith([7]);
    expect(screen.queryByRole('button', { name: 'Letter saved · Open for Acme' })).toBeNull(); // not before the PDF
    emit({ entity: 'job', ids: [7] });
    expect(await screen.findByRole('button', { name: 'Drafting… for Acme' })).toBeInTheDocument();
    expect(get(jobRoute)).toBeNull();
    expect(screen.queryByRole('tabpanel', { name: 'Letter' })).toBeNull();

    // The job made the PDF: the row is Ready with version 1.
    api.reviewQueue.mockResolvedValue([]);
    api.listApplications.mockResolvedValue([row(7, 'Acme', 'ready', 'letter', { letterVersion: 1 }), row(9, 'Initech', 'lead')]);
    emit({ entity: 'document', ids: [7] });
    await user.click(await screen.findByRole('button', { name: 'Letter saved · Open for Acme' }));
    expect(await screen.findByRole('tabpanel', { name: 'Letter' })).toBeInTheDocument();
    expect(get(route)).toBe('pipeline');
    await back();
    expect(screen.queryByRole('button', { name: 'Letter saved · Open for Acme' })).toBeNull(); // opened: done
  });

  it('R99: the one-time note shows once', async () => {
    const user = userEvent.setup();
    const { unmount } = render(Pipeline);
    await waitFor(() => expect(api.getSettings).toHaveBeenCalled());
    await user.click(await screen.findByRole('button', { name: /generate letter for acme/i }));
    expect(await screen.findByText(NOTE)).toBeInTheDocument();
    unmount();
    render(Pipeline);
    await waitFor(() => expect(api.getSettings).toHaveBeenCalledTimes(2));
    await user.click(await screen.findByRole('button', { name: /generate letter for initech/i }));
    expect(api.generateLetters).toHaveBeenCalledTimes(2);
    expect(screen.queryByText(NOTE)).toBeNull();
  });

  it('R99: with Skip review off, there is no note and Generate opens the job page (R52)', async () => {
    const user = userEvent.setup();
    api.getSettings.mockResolvedValue(settingsView(false));
    render(Pipeline);
    await waitFor(() => expect(api.getSettings).toHaveBeenCalled());
    await user.click(await screen.findByRole('button', { name: /generate letter for acme/i }));
    expect(await screen.findByRole('tabpanel', { name: 'Letter' })).toBeInTheDocument();
    expect(screen.queryByText(NOTE)).toBeNull();
    expect(localStorage.length).toBe(0);
  });

  it('R99: bulk Generate with Skip review on says the letters go straight to PDF', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await select('Acme');
    await select('Initech');
    await waitFor(() => expect(screen.getByRole('switch', { name: 'Skip review' })).toBeChecked());
    await user.click(screen.getByRole('button', { name: 'Generate letters' }));
    expect(api.generateLetters).toHaveBeenCalledWith([7, 9]);
    expect(
      await screen.findByText('Making 2 letters straight to PDF. Any that need a look wait under "Waiting for review".'),
    ).toBeInTheDocument();
    expect(screen.getByText(NOTE)).toBeInTheDocument();
    expect(get(jobRoute)).toBeNull();
  });

  it('R99: a bulk Generate that queues nothing says only why, with no note', async () => {
    const user = userEvent.setup();
    api.generateLetters.mockResolvedValue({ queued: [], skipped: [{ appId: 7, reason: 'Only leads get a letter.' }] });
    render(Pipeline);
    await select('Acme');
    await waitFor(() => expect(screen.getByRole('switch', { name: 'Skip review' })).toBeChecked());
    await user.click(screen.getByRole('button', { name: 'Generate letters' }));
    expect(await screen.findByText('1 skipped: Only leads get a letter.')).toBeInTheDocument();
    expect(screen.queryByText(/Making 0/)).toBeNull();
    expect(screen.queryByText(NOTE)).toBeNull();
    expect(localStorage.length).toBe(0);
  });

  it('R99: with Skip review off, bulk Generate keeps the review message and shows no note', async () => {
    const user = userEvent.setup();
    api.getSettings.mockResolvedValue(settingsView(false));
    render(Pipeline);
    await select('Acme');
    await select('Initech');
    expect(await screen.findByRole('switch', { name: 'Skip review' })).not.toBeChecked();
    await user.click(screen.getByRole('button', { name: 'Generate letters' }));
    expect(await screen.findByText('Drafting 2 letters: each row shows Review when its draft is ready.')).toBeInTheDocument();
    expect(screen.queryByText(NOTE)).toBeNull();
    expect(localStorage.length).toBe(0);
  });

  it('R99: the bulk bar switch saves Skip review', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await select('Acme');
    const box = await screen.findByRole('switch', { name: 'Skip review' });
    await waitFor(() => expect(box).toBeChecked());
    api.getSettings.mockResolvedValue(settingsView(false));
    await user.click(box);
    emit({ entity: 'settings', ids: [] }); // Go reports the change
    expect(api.saveSettings).toHaveBeenCalledWith(expect.objectContaining({ skipReview: false, followUpDays: 7, appearance: 'system' }));
    await waitFor(() => expect(box).not.toBeChecked());
  });

  it('R99: a failed letter being drafted again no longer waits (G-LCR5)', async () => {
    const user = userEvent.setup();
    api.listApplications.mockResolvedValue([
      row(7, 'Acme', 'lead', 'letter', { letterFailure: 'Gemini is busy.' }),
      row(8, 'Globex', 'lead', 'letter', { letterFailure: 'Gemini is busy.' }),
      row(9, 'Initech', 'lead', 'letter', { letterFailure: 'Gemini is busy.' }),
    ]);
    api.reviewQueue.mockResolvedValue([item(7, 'Acme', 'running'), item(8, 'Globex', 'queued'), item(9, 'Initech', 'failed', 'Gemini is busy.')]);
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: /^Waiting for review 1/ }));
    expect(await screen.findByRole('checkbox', { name: /^select initech,/i })).toBeInTheDocument();
    expect(screen.queryByRole('checkbox', { name: /^select acme,/i })).toBeNull();
    expect(screen.queryByRole('checkbox', { name: /^select globex,/i })).toBeNull();
  });

  it('R99: a failed letter waits for review with its reason', async () => {
    const user = userEvent.setup();
    api.listApplications.mockResolvedValue([row(7, 'Acme', 'lead', 'letter', { letterFailure: 'Gemini is busy.' }), row(9, 'Initech', 'lead')]);
    api.reviewQueue.mockResolvedValue([item(7, 'Acme', 'failed', 'Gemini is busy.')]);
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: /^Waiting for review 1/ }));
    expect(await screen.findByRole('checkbox', { name: /^select acme,/i })).toBeInTheDocument();
    expect(screen.queryByRole('checkbox', { name: /^select initech,/i })).toBeNull();
    await user.click(screen.getByRole('button', { name: 'Letter failed for Acme' }));
    const letter = await screen.findByRole('tabpanel', { name: 'Letter' });
    expect(within(letter).getByText('Gemini is busy.')).toBeInTheDocument();
    expect(within(letter).getByRole('button', { name: 'Generate again' })).toBeInTheDocument();
  });
});
