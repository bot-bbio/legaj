import { render, screen, within } from '@testing-library/svelte';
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

const row = (id: number, company: string, stage: string, materials: Materials = 'letter'): ApplicationRow => ({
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
});

const item = (appId: number, company: string, status: ReviewItem['status'], reason = ''): ReviewItem => ({
  appId,
  company,
  role: `Role ${appId}`,
  status,
  reason,
});

const api = {
  listApplications: vi.fn<() => Promise<ApplicationRow[]>>(),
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
  whyOptions: ['Why A about Acme.', 'Why B about Acme.', 'Why C about Acme.'],
  chosenWhy: 0,
  body: ['At Babbage & Co I wrote the first algorithm.'],
  closing: 'I would welcome a conversation.',
  signOff: 'Sincerely,',
  tooLong: false,
};
vi.mock('../lib/api', () => ({ api }));

const { default: Pipeline } = await import('./Pipeline.svelte');
const { openPipeline } = await import('../lib/stores/pipelineIntent');
const { navigate, route } = await import('../lib/stores/route');

describe('R23/R43 generate and review inside Pipeline', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    navigate('pipeline');
    listeners.clear();
    api.listApplications.mockResolvedValue([row(7, 'Acme', 'lead'), row(8, 'Globex', 'lead', 'answers')]);
    api.reviewQueue.mockResolvedValue([]);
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
    api.getDraft.mockResolvedValue(draft);
    render(Pipeline);

    api.reviewQueue.mockResolvedValue([item(7, 'Acme', 'running')]);
    await click(await screen.findByRole('button', { name: /generate letter for acme/i }));
    const letter = await screen.findByRole('tabpanel', { name: 'Letter' });
    expect(await within(letter).findByText(/drafting/i)).toBeInTheDocument();

    // The background job finishes: Go reports a job change.
    api.reviewQueue.mockResolvedValue([item(7, 'Acme', 'draft')]);
    emit({ entity: 'job', ids: [7] });
    await click(await within(letter).findByRole('button', { name: /^approve letter$/i }));

    expect(api.approveLetter).toHaveBeenCalledWith(7);
    expect(await within(letter).findByText(/saved as version 1/i)).toBeInTheDocument();
    expect(clicks).toBeLessThanOrEqual(2);
    expect(get(route)).toBe('pipeline');
    expect(screen.getByRole('heading', { level: 1, name: 'Acme · Role 7' })).toBeInTheDocument();
  });

  it('Approve all approves every draft and keeps failures with their reasons', async () => {
    const user = userEvent.setup();
    api.reviewQueue.mockResolvedValue([
      item(7, 'Acme', 'draft'),
      item(8, 'Globex', 'draft'),
      item(9, 'Initech', 'running'),
    ]);
    api.approveAll.mockResolvedValue({
      approved: [{ documentId: 1, appId: 7, version: 1, path: 'p' }],
      failed: [{ appId: 8, reason: 'The letter doesn’t fit on one page. Shorten it and try again.' }],
    });
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: /^review/i }));
    const panel = await screen.findByRole('complementary', { name: /review/i });
    await user.click(await within(panel).findByRole('button', { name: /approve all \(2\)/i }));

    expect(api.approveAll).toHaveBeenCalledWith([7, 8]);
    expect(await within(panel).findByText(/approved 1 letter/i)).toBeInTheDocument();
    expect(within(panel).getByText(/globex.*doesn.t fit on one page/i)).toBeInTheDocument();
  });

  it('a failed generation shows its reason and can be retried or dismissed', async () => {
    const user = userEvent.setup();
    api.reviewQueue.mockResolvedValue([item(8, 'Globex', 'failed', 'Gemini is busy right now. Try again in a minute.')]);
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: /^review/i }));
    const entry = await screen.findByRole('listitem', { name: /globex/i });
    expect(entry).toHaveTextContent(/gemini is busy/i);
    await user.click(within(entry).getByRole('button', { name: /retry/i }));
    expect(api.generateLetters).toHaveBeenCalledWith([8]);
    await user.click(within(entry).getByRole('button', { name: /dismiss/i }));
    expect(api.dismissJob).toHaveBeenCalledWith(8);
  });

  it('R26 the materials choice is set per row', async () => {
    const user = userEvent.setup();
    api.setMaterials.mockResolvedValue(row(7, 'Acme', 'lead', 'both'));
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: 'Actions for Acme' }));
    const choice = within(screen.getByRole('group', { name: 'Actions for Acme' })).getByRole('combobox', { name: /materials for acme/i });
    expect(choice).toHaveValue('letter');
    await user.selectOptions(choice, 'both');
    expect(api.setMaterials).toHaveBeenCalledWith(7, 'both');
  });

  it('R22 an approved letter can be opened from its row and right after approval', async () => {
    const user = userEvent.setup();
    api.listApplications.mockResolvedValue([{ ...row(7, 'Acme', 'ready'), letterVersion: 2 }, row(8, 'Globex', 'lead')]);
    api.reviewQueue.mockResolvedValue([item(8, 'Globex', 'draft')]);
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: 'Actions for Acme' }));
    await user.click(within(screen.getByRole('group', { name: 'Actions for Acme' })).getByRole('button', { name: 'Open letter' }));
    expect(api.openLetter).toHaveBeenCalledWith(7);
    await user.click(screen.getByRole('button', { name: 'Actions for Globex' }));
    const globex = screen.getByRole('group', { name: 'Actions for Globex' });
    expect(within(globex).queryByRole('button', { name: 'Open letter' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /^review/i }));
    const panel = await screen.findByRole('complementary', { name: /review/i });
    const entry = await within(panel).findByRole('listitem', { name: /globex/i });
    await user.click(within(entry).getByRole('button', { name: /^approve$/i }));
    await user.click(await within(panel).findByRole('button', { name: /^open$/i }));
    expect(api.openLetter).toHaveBeenLastCalledWith(8);
    await user.click(within(panel).getByRole('button', { name: /show in folder/i }));
    expect(api.showLetterFolder).toHaveBeenCalledWith(8);
  });
});

describe('R22 open after approval', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    navigate('pipeline');
    listeners.clear();
    api.listApplications.mockResolvedValue([row(8, 'Globex', 'lead')]);
    api.reviewQueue.mockResolvedValue([item(8, 'Globex', 'draft')]);
    api.approveLetter.mockImplementation((id) => Promise.resolve({ documentId: 1, appId: id, version: 1, path: 'p' }));
  });

  it('keeps Open and Show in folder after a failed open, so the user can retry', async () => {
    const user = userEvent.setup();
    api.openLetter.mockRejectedValueOnce('Windows couldn’t open that. Check that a PDF viewer is installed.');
    render(Pipeline);
    await user.click(await screen.findByRole('button', { name: /^review/i }));
    const panel = await screen.findByRole('complementary', { name: /review/i });
    const entry = await within(panel).findByRole('listitem', { name: /globex/i });
    await user.click(within(entry).getByRole('button', { name: /^approve$/i }));
    await user.click(await within(panel).findByRole('button', { name: /^open$/i }));
    expect(await within(panel).findByText(/pdf viewer/i)).toBeInTheDocument();
    await user.click(within(panel).getByRole('button', { name: /^open$/i }));
    expect(api.openLetter).toHaveBeenCalledTimes(2);
  });
});

describe('R45 Review from Home', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    navigate('pipeline');
    api.listApplications.mockResolvedValue([row(8, 'Globex', 'lead')]);
    api.reviewQueue.mockResolvedValue([item(8, 'Globex', 'draft')]);
  });

  it('opens Pipeline with the Review panel showing the drafts', async () => {
    openPipeline({ review: true });
    render(Pipeline);
    const panel = await screen.findByRole('complementary', { name: 'Review' });
    expect(await within(panel).findByText(/globex/i)).toBeInTheDocument();
  });
});
