import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { get } from 'svelte/store';

import type { Answer, ApplicationRow, Suggestion, WritingReadiness } from '../lib/api';
import { NAV_SECTIONS } from '../lib/nav';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

const row = (id: number, company: string): ApplicationRow => ({
  id,
  company,
  role: `Role ${id}`,
  location: '',
  url: '',
  stage: 'lead',
  source: 'clip',
  materials: 'answers',
  letterVersion: 0,
  notes: '',
  draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z',
  appliedAt: '',
});

const draft: Answer = {
  id: 11,
  appId: 7,
  question: 'Why do you want to work at Acme?',
  answer: '',
  options: ['Option one about Acme.', 'Option two about Acme.', 'Option three about Acme.'],
  status: 'draft',
  inBank: false,
  updated: '2026-11-02T09:00:00Z',
};

const api = {
  listApplications: vi.fn<() => Promise<ApplicationRow[]>>(),
  listAnswers: vi.fn<(appId: number) => Promise<Answer[]>>(),
  generateAnswers: vi.fn<(appId: number, q: string) => Promise<Answer>>(),
  approveAnswer: vi.fn<(id: number, text: string) => Promise<Answer>>(),
  deleteAnswer: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  answerBank: vi.fn<() => Promise<Answer[]>>(),
  suggestAnswers: vi.fn<(q: string) => Promise<Suggestion[]>>(),
  removeFromBank: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  copyText: vi.fn<(text: string) => Promise<void>>(() => Promise.resolve()),
  writingReady: vi.fn<() => Promise<WritingReadiness>>(() => Promise.resolve({ ready: true, reason: '' })),
};
vi.mock('../lib/api', () => ({ api }));

const { default: Pipeline } = await import('./Pipeline.svelte');
const { closeJob, route } = await import('../lib/stores/route');

async function openAnswers(user: ReturnType<typeof userEvent.setup>): Promise<HTMLElement> {
  render(Pipeline);
  await user.click(await screen.findByRole('button', { name: 'Write answers for Acme' }));
  return screen.findByRole('tabpanel', { name: 'Answers' });
}

describe('R25/R74 answers on the job page', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    closeJob();
    api.listApplications.mockResolvedValue([row(7, 'Acme')]);
    api.listAnswers.mockResolvedValue([draft]);
    api.answerBank.mockResolvedValue([]);
    api.suggestAnswers.mockResolvedValue([]);
  });

  it('the copy button copies that option', async () => {
    const user = userEvent.setup();
    const panel = await openAnswers(user);
    await user.click(await within(panel).findByRole('button', { name: /copy option 2/i }));
    expect(api.copyText).toHaveBeenCalledWith('Option two about Acme.');
    expect(await within(panel).findByText(/copied/i)).toBeInTheDocument();
  });

  it('approve, and the answer goes to the bank in Profile', async () => {
    const user = userEvent.setup();
    const approved: Answer = { ...draft, answer: 'Option two about Acme.', status: 'approved', inBank: true };
    api.approveAnswer.mockImplementation(() => {
      api.answerBank.mockResolvedValue([approved]);
      return Promise.resolve(approved);
    });
    const panel = await openAnswers(user);
    await user.click(await within(panel).findByRole('button', { name: /approve option 2/i }));
    expect(api.approveAnswer).toHaveBeenCalledWith(11, 'Option two about Acme.');

    expect(await within(panel).findByText('Approved and saved to your answer bank in Profile.')).toBeInTheDocument();

    // Pipeline has no sub-tabs any more: the bank is a Profile section (R74).
    await user.click(screen.getByRole('button', { name: '← Back to Pipeline' }));
    expect(await screen.findByRole('table', { name: 'Applications' })).toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: /answer bank/i })).toBeNull();
    expect(screen.queryByRole('tablist', { name: 'Pipeline views' })).toBeNull();
  });

  it('the answers fill the job page; no panel sits beside anything', async () => {
    const user = userEvent.setup();
    const panel = await openAnswers(user);
    expect(within(panel).getByRole('textbox', { name: /^question/i })).toBeInTheDocument();
    expect(screen.queryByRole('complementary')).toBeNull();
    expect(screen.queryByRole('button', { name: 'Close' })).toBeNull();
  });

  it('an edited option is approved as edited', async () => {
    const user = userEvent.setup();
    api.approveAnswer.mockResolvedValue({ ...draft, status: 'approved' });
    const panel = await openAnswers(user);
    const box = await within(panel).findByRole('textbox', { name: /option 1/i });
    await user.clear(box);
    await user.type(box, 'My own words about Acme.');
    await user.click(within(panel).getByRole('button', { name: /approve option 1/i }));
    expect(api.approveAnswer).toHaveBeenCalledWith(11, 'My own words about Acme.');
  });

  it('the suggestion appears for a similar question, before generating', async () => {
    const user = userEvent.setup();
    const banked: Answer = {
      ...draft,
      id: 3,
      appId: 0,
      question: 'Why do you want to join Globex?',
      answer: 'A banked answer from before.',
      status: 'approved',
      inBank: true,
    };
    api.suggestAnswers.mockResolvedValue([{ answer: banked, score: 0.6 }]);
    const panel = await openAnswers(user);
    await user.type(within(panel).getByRole('textbox', { name: /^question/i }), 'Why do you want to join Acme?');

    const found = await within(panel).findByRole('region', { name: /from your answer bank/i });
    expect(api.suggestAnswers).toHaveBeenLastCalledWith('Why do you want to join Acme?');
    expect(within(found).getByText('A banked answer from before.')).toBeInTheDocument();
    await user.click(within(found).getByRole('button', { name: /copy/i }));
    expect(api.copyText).toHaveBeenCalledWith('A banked answer from before.');
    expect(api.generateAnswers).not.toHaveBeenCalled();
  });

  it('Generate sends the question; empty means why-this-company', async () => {
    const user = userEvent.setup();
    api.generateAnswers.mockResolvedValue(draft);
    const panel = await openAnswers(user);
    await user.click(within(panel).getByRole('button', { name: /generate answers/i }));
    expect(api.generateAnswers).toHaveBeenCalledWith(7, '');

    await user.type(within(panel).getByRole('textbox', { name: /^question/i }), '  What is your notice period? ');
    await user.click(within(panel).getByRole('button', { name: /generate answers/i }));
    expect(api.generateAnswers).toHaveBeenLastCalledWith(7, 'What is your notice period?');
  });

  it('answers refused for a thin profile link to Profile (R66)', async () => {
    const user = userEvent.setup();
    const thin = 'Your profile needs your name and at least one job, project or summary before LeGaJ can write from it. Add them on the Profile tab.';
    api.writingReady.mockResolvedValue({ ready: false, reason: thin });
    api.generateAnswers.mockRejectedValue(thin);
    const panel = await openAnswers(user);
    await user.click(within(panel).getByRole('button', { name: 'Generate answers' }));
    expect(await within(panel).findByRole('alert')).toHaveTextContent(thin);
    await user.click(await within(panel).findByRole('button', { name: 'Go to Profile' }));
    expect(get(route)).toBe('profile');
  });

  it('R43 the Answer bank never becomes a tab', () => {
    expect(NAV_SECTIONS.map((s) => s.label)).toEqual(['Home', 'Pipeline', 'Interviews', 'Files', 'Profile', 'Settings', 'Help']);
  });
});

describe('R25 regenerated answers', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    closeJob();
    api.listApplications.mockResolvedValue([row(7, 'Acme')]);
    api.answerBank.mockResolvedValue([]);
    api.suggestAnswers.mockResolvedValue([]);
  });

  it('a regenerated question shows its new options, not edits of the old ones', async () => {
    const user = userEvent.setup();
    api.listAnswers.mockResolvedValue([draft]);
    const regenerated: Answer = {
      ...draft,
      options: ['Fresh one.', 'Fresh two.', 'Fresh three.'],
      updated: '2026-11-02T10:00:00Z',
    };
    api.generateAnswers.mockImplementation(() => {
      api.listAnswers.mockResolvedValue([regenerated]);
      return Promise.resolve(regenerated);
    });
    const panel = await openAnswers(user);
    const box = await within(panel).findByRole('textbox', { name: /option 1/i });
    await user.clear(box);
    await user.type(box, 'My edit of the old option.');
    await user.type(within(panel).getByRole('textbox', { name: /^question/i }), 'Why do you want to work at Acme?');
    await user.click(within(panel).getByRole('button', { name: /generate answers/i }));
    expect(await within(panel).findByDisplayValue('Fresh one.')).toBeInTheDocument();
    expect(within(panel).queryByDisplayValue('My edit of the old option.')).not.toBeInTheDocument();
  });
});
