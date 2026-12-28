import { render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  ApplicationRow,
  DocumentVersion,
  Draft,
  GenerateResult,
  LetterFocusPick,
  LetterFocusView,
  ReviewItem,
  WritingReadiness,
} from '../../lib/api';

vi.mock('../../lib/events', () => ({ onEntityChanged: () => () => undefined }));

const row = (id: number, company: string, extra: Partial<ApplicationRow> = {}): ApplicationRow => ({
  id,
  company,
  role: `Role ${id}`,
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
  ...extra,
});

const item = (appId: number, status: string, extra: Partial<ReviewItem> = {}): ReviewItem => ({
  appId,
  company: 'Acme',
  role: 'Analyst',
  status,
  reason: '',
  model: '',
  ...extra,
});

const draft: Draft = {
  rev: 1,
  salutation: 'Dear Hiring Team,',
  opening: 'I am applying to Acme.',
  body: ['I wrote the first algorithm.', 'I would bring the same care.'],
  closing: 'I would welcome a conversation.',
  signOff: 'Sincerely,',
  tooLong: false,
};

const focus = (extra: Partial<LetterFocusView> = {}): LetterFocusView => ({
  kind: '',
  matched: [],
  picked: false,
  pickGone: false,
  emphasisGone: false,
  featured: [],
  count: 2,
  keySkills: [],
  style: 'depth',
  tags: [],
  ...extra,
});

const api = {
  reviewQueue: vi.fn<() => Promise<ReviewItem[]>>(),
  getDraft: vi.fn<(id: number) => Promise<Draft>>(),
  // Like the backend, a save answers with the draft as saved (R72's flag included).
  saveDraft: vi.fn<(id: number, d: Draft) => Promise<Draft>>((_id, d) => Promise.resolve(d)),
  approveLetter: vi.fn<(id: number) => Promise<DocumentVersion>>(),
  generateLetters: vi.fn<(ids: number[]) => Promise<GenerateResult>>(),
  redraftLetter: vi.fn<(id: number) => Promise<GenerateResult>>(),
  dismissJob: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  openLetter: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  showLetterFolder: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  writingReady: vi.fn<() => Promise<WritingReadiness>>(() => Promise.resolve({ ready: true, reason: '' })),
  // The letter's focus (R94): Default, with no tags to pick, unless a test says otherwise.
  letterFocus: vi.fn<(id: number) => Promise<LetterFocusView>>(() => Promise.resolve(focus())),
  setLetterFocus: vi.fn<(id: number, pick: LetterFocusPick) => Promise<LetterFocusView>>(),
};
vi.mock('../../lib/api', () => ({ api }));

const { default: Letter } = await import('./Letter.svelte');
const { closeJob, jobRoute, openJob, route } = await import('../../lib/stores/route');

const THIN = 'Your profile needs your name and at least one job, project or summary before LeGaJ can write from it. Add them on the Profile tab.';

const version = (appId: number, v: number): DocumentVersion => ({ documentId: 10 + appId, appId, version: v, path: '' });

describe('R52 the Letter section', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    closeJob();
    api.getDraft.mockResolvedValue(structuredClone(draft));
    api.generateLetters.mockResolvedValue({ queued: [1], skipped: [] });
  });

  it('shows the model that wrote the draft, and why a draft was kept back', async () => {
    api.reviewQueue.mockResolvedValue([
      item(1, 'draft', { model: 'gemini-3.1-flash-lite', reason: "The letter doesn't fit on one page." }),
    ]);
    render(Letter, { row: row(1, 'Acme', { draftWaiting: true }) });
    expect(await screen.findByText('Written by gemini-3.1-flash-lite.')).toBeInTheDocument();
    expect(screen.getByText("The letter doesn't fit on one page.")).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: 'Approve letter' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Approve & next' })).toBeNull();
  });

  it('names no model for a draft written before models were recorded', async () => {
    api.reviewQueue.mockResolvedValue([item(1, 'draft')]);
    render(Letter, { row: row(1, 'Acme', { draftWaiting: true }) });
    expect(await screen.findByRole('button', { name: 'Approve letter' })).toBeInTheDocument();
    expect(screen.queryByText(/^Written by/)).toBeNull();
  });

  it.each([
    ['queued', 'Waiting to start…'],
    ['running', 'Drafting your letter…'],
  ])('a %s letter shows its progress', async (status, text) => {
    api.reviewQueue.mockResolvedValue([item(1, status)]);
    render(Letter, { row: row(1, 'Acme') });
    expect(await screen.findByText(text)).toBeInTheDocument();
  });

  it('R91: a failed letter shows its reason and Generate again, or is dismissed', async () => {
    const user = userEvent.setup();
    api.reviewQueue.mockResolvedValue([item(1, 'failed', { reason: 'Gemini is unavailable.' })]);
    render(Letter, { row: row(1, 'Acme') });
    expect(await screen.findByText('Gemini is unavailable.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Generate again' }));
    expect(api.generateLetters).toHaveBeenCalledWith([1]);
    await user.click(screen.getByRole('button', { name: 'Dismiss' }));
    expect(api.dismissJob).toHaveBeenCalledWith(1);
    expect(screen.queryByRole('button', { name: 'Go to Profile' })).toBeNull();
  });

  it('R99: a failed letter on an approved one offers Redraft for review, not Generate (G-L5, R2-5)', async () => {
    const user = userEvent.setup();
    // Redraft for review is offered only on an approved letter; its retry must never approve unseen.
    api.reviewQueue.mockResolvedValue([item(1, 'failed', { reason: 'Gemini is busy.' })]);
    api.redraftLetter.mockResolvedValue({ queued: [1], skipped: [] });
    render(Letter, { row: row(1, 'Acme', { stage: 'ready', letterVersion: 1 }) });
    expect(await screen.findByText('Gemini is busy.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Generate again' })).toBeNull();
    await user.click(screen.getByRole('button', { name: 'Redraft for review' }));
    expect(api.redraftLetter).toHaveBeenCalledWith(1);
    expect(api.generateLetters).not.toHaveBeenCalled();
  });

  it('a letter refused for a thin profile links to Profile (R66)', async () => {
    const user = userEvent.setup();
    api.reviewQueue.mockResolvedValue([]);
    api.writingReady.mockResolvedValue({ ready: false, reason: THIN });
    api.generateLetters.mockResolvedValue({ queued: [], skipped: [{ appId: 1, reason: THIN }] });
    render(Letter, { row: row(1, 'Acme') });
    await user.click(await screen.findByRole('button', { name: 'Generate letter' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(THIN);
    await user.click(await screen.findByRole('button', { name: 'Go to Profile' }));
    expect(get(route)).toBe('profile');
  });

  it('a letter job that failed for a thin profile links to Profile, as the queue reports it (R66, G3-S1B-3)', async () => {
    const user = userEvent.setup();
    // Generate queues the job; it's the draft that finds the profile too thin.
    api.reviewQueue.mockResolvedValue([item(1, 'failed', { reason: THIN })]);
    api.writingReady.mockResolvedValue({ ready: false, reason: THIN });
    render(Letter, { row: row(1, 'Acme') });
    expect(await screen.findByText(THIN)).toBeInTheDocument();
    await user.click(await screen.findByRole('button', { name: 'Go to Profile' }));
    expect(get(route)).toBe('profile');
  });

  it('an approved letter opens, or shows in its folder', async () => {
    const user = userEvent.setup();
    api.reviewQueue.mockResolvedValue([]);
    api.showLetterFolder.mockRejectedValueOnce(new Error('The folder is gone.'));
    render(Letter, { row: row(1, 'Acme', { letterVersion: 2 }) });
    expect(await screen.findByText('Version 2 is approved.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Open letter' }));
    expect(api.openLetter).toHaveBeenCalledWith(1);
    await user.click(screen.getByRole('button', { name: 'Show in folder' }));
    expect(api.showLetterFolder).toHaveBeenCalledWith(1);
    expect(await screen.findByRole('alert')).toHaveTextContent('The folder is gone.');
    // The buttons stay, so a failed open can be tried again (R22).
    await user.click(screen.getByRole('button', { name: 'Show in folder' }));
    expect(api.showLetterFolder).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('Approve & next approves this draft, opens the next one and says what was saved', async () => {
    const user = userEvent.setup();
    api.reviewQueue.mockResolvedValue([item(1, 'draft'), item(3, 'draft', { company: 'Initech' })]);
    api.approveLetter.mockResolvedValue(version(1, 1));
    openJob(1, 'letter');
    const view = render(Letter, { row: row(1, 'Acme', { draftWaiting: true }), next: 3 });
    await user.click(await screen.findByRole('button', { name: 'Approve & next' }));
    await waitFor(() => expect(get(jobRoute)).toEqual({ id: 3, section: 'letter' }));
    expect(api.saveDraft).toHaveBeenCalled();
    expect(api.approveLetter).toHaveBeenCalledWith(1);

    await view.rerender({ row: row(3, 'Initech', { draftWaiting: true }), next: undefined });
    expect(await screen.findByRole('status')).toHaveTextContent('Acme: saved as version 1.');
    await waitFor(() => expect(api.getDraft).toHaveBeenLastCalledWith(3));
    expect(screen.queryByRole('button', { name: 'Approve & next' })).toBeNull();
  });

  it('Approve & next goes to the draft that was next when it was pressed', async () => {
    const user = userEvent.setup();
    api.reviewQueue.mockResolvedValue([item(1, 'draft'), item(3, 'draft'), item(5, 'draft')]);
    let finish: (v: DocumentVersion) => void = () => undefined;
    api.approveLetter.mockReturnValue(new Promise((resolve) => (finish = resolve)));
    const view = render(Letter, { row: row(1, 'Acme', { draftWaiting: true }), next: 3 });
    await user.click(await screen.findByRole('button', { name: 'Approve & next' }));
    await waitFor(() => expect(api.approveLetter).toHaveBeenCalledWith(1));
    // The table refreshes while the PDF renders: 3 is no longer next.
    await view.rerender({ row: row(1, 'Acme', { draftWaiting: true }), next: 5 });
    finish(version(1, 1));
    await waitFor(() => expect(get(jobRoute)).toEqual({ id: 3, section: 'letter' }));
  });

  it('the saved note stays with the job it was carried to', async () => {
    const user = userEvent.setup();
    api.reviewQueue.mockResolvedValue([item(1, 'draft'), item(3, 'draft')]);
    api.approveLetter.mockResolvedValue(version(1, 1));
    const view = render(Letter, { row: row(1, 'Acme', { draftWaiting: true }), next: 3 });
    await user.click(await screen.findByRole('button', { name: 'Approve & next' }));
    await waitFor(() => expect(get(jobRoute)?.id).toBe(3));
    await view.rerender({ row: row(7, 'Hooli', { draftWaiting: true }), next: undefined });
    await waitFor(() => expect(api.getDraft).toHaveBeenLastCalledWith(7));
    expect(screen.queryByText(/saved as version/)).toBeNull();
  });

  it('R99: Redraft for review opens an editable draft', async () => {
    const user = userEvent.setup();
    api.reviewQueue.mockResolvedValue([]);
    api.redraftLetter.mockResolvedValue({ queued: [1], skipped: [] });
    render(Letter, { row: row(1, 'Acme', { stage: 'ready', letterVersion: 2 }) });
    expect(await screen.findByText('Version 2 is approved.')).toBeInTheDocument();
    // The redraft is queued; the queue then holds its draft, whatever Skip review says.
    api.reviewQueue.mockResolvedValue([item(1, 'draft')]);
    await user.click(screen.getByRole('button', { name: 'Redraft for review' }));
    expect(api.redraftLetter).toHaveBeenCalledWith(1);
    expect(api.generateLetters).not.toHaveBeenCalled();
    expect(await screen.findByRole('button', { name: 'Approve letter' })).toBeInTheDocument();
  });

  it('R99: a redraft the row can\'t have says why', async () => {
    const user = userEvent.setup();
    api.reviewQueue.mockResolvedValue([]);
    api.redraftLetter.mockResolvedValue({ queued: [], skipped: [{ appId: 1, reason: 'Letters are drafted for Lead and Ready applications only.' }] });
    render(Letter, { row: row(1, 'Acme', { stage: 'applied', letterVersion: 1 }) });
    await user.click(await screen.findByRole('button', { name: 'Redraft for review' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Letters are drafted for Lead and Ready applications only.');
  });

  it('answers-only jobs have no letter; others can generate one', async () => {
    const user = userEvent.setup();
    api.reviewQueue.mockResolvedValue([]);
    api.generateLetters.mockResolvedValue({ queued: [], skipped: [{ appId: 2, reason: 'Upload your resume first.' }] });
    const view = render(Letter, { row: row(1, 'Acme', { materials: 'answers' }) });
    expect(await screen.findByText('This job is set to answers only, so it has no letter.')).toBeInTheDocument();
    await view.rerender({ row: row(2, 'Globex'), next: undefined });
    await user.click(await screen.findByRole('button', { name: 'Generate letter' }));
    expect(api.generateLetters).toHaveBeenCalledWith([2]);
    expect(await screen.findByRole('alert')).toHaveTextContent('Upload your resume first.');
  });
});

/** The focus line, whatever elements split its text. */
const focusLine = (text: string): Promise<HTMLElement> =>
  screen.findByText((_, el) => el?.tagName === 'P' && (el.textContent ?? '').replace(/\s+/g, ' ').trim() === text);

describe('R94 the letter focus on the job page', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    closeJob();
    api.reviewQueue.mockResolvedValue([]);
  });

  it('R94: the job page shows the matched words', async () => {
    api.letterFocus.mockResolvedValue(
      focus({
        kind: 'Research',
        matched: ['research', 'analysis'],
        featured: [{ section: 'experience', id: 'e1', label: 'Research Analyst, Lumen Labs' }],
        tags: ['Research', 'Sales'],
      }),
    );
    render(Letter, { row: row(1, 'Acme') });
    expect(await focusLine('Focus: Research (matched: research, analysis)')).toBeInTheDocument();
    expect(screen.getByText('Features Research Analyst, Lumen Labs.')).toBeInTheDocument();
    expect(api.letterFocus).toHaveBeenCalledWith(1);
    const picker = screen.getByRole('combobox', { name: 'Letter focus' });
    expect(picker).toHaveValue('auto');
    expect([...picker.querySelectorAll('option')].map((o) => o.textContent)).toEqual(['Match the job', 'Research', 'Sales', 'Default']);
  });

  it('R94: a pick sticks', async () => {
    const user = userEvent.setup();
    api.letterFocus.mockResolvedValue(focus({ tags: ['Research', 'Sales'] }));
    api.setLetterFocus.mockImplementation((_id, pick) =>
      Promise.resolve(focus({ kind: pick.tag, picked: !pick.auto, tags: ['Research', 'Sales'] })),
    );
    render(Letter, { row: row(1, 'Acme') });
    expect(await focusLine('Focus: Default')).toBeInTheDocument();
    await user.selectOptions(screen.getByRole('combobox', { name: 'Letter focus' }), 'Sales');
    expect(api.setLetterFocus).toHaveBeenCalledWith(1, { auto: false, tag: 'Sales' });
    expect(await focusLine('Focus: Sales (your pick)')).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Letter focus' })).toHaveValue('tag:Sales');
    await user.selectOptions(screen.getByRole('combobox', { name: 'Letter focus' }), 'Default');
    expect(api.setLetterFocus).toHaveBeenLastCalledWith(1, { auto: false, tag: '' });
    await user.selectOptions(screen.getByRole('combobox', { name: 'Letter focus' }), 'Match the job');
    expect(api.setLetterFocus).toHaveBeenLastCalledWith(1, { auto: true, tag: '' });
  });

  it('R94: a deleted tag says Default', async () => {
    api.letterFocus.mockResolvedValue(focus({ picked: true, pickGone: true, tags: ['Research'] }));
    render(Letter, { row: row(1, 'Acme') });
    expect(
      await focusLine('Focus: Default (the tag you picked is no longer in your profile)'),
    ).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Letter focus' })).toHaveValue('default');
  });

  it('R94: with no tags there is nothing to pick, and an answers-only job has no focus', async () => {
    api.letterFocus.mockResolvedValue(focus());
    const { unmount } = render(Letter, { row: row(1, 'Acme') });
    expect(await focusLine('Focus: Default')).toBeInTheDocument();
    expect(screen.queryByRole('combobox', { name: 'Letter focus' })).not.toBeInTheDocument();
    unmount();
    vi.clearAllMocks();
    render(Letter, { row: row(2, 'Globex', { materials: 'answers' }) });
    await screen.findByText('This job is set to answers only, so it has no letter.');
    expect(api.letterFocus).not.toHaveBeenCalled();
  });
});
