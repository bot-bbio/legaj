import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  AppQuestions,
  ApplicationRow,
  DueView,
  FollowupDraft,
  FollowupInput,
  FollowupKind,
  MailClient,
  RoundLists,
  RoundView,
} from '../../lib/api';

vi.mock('../../lib/events', () => ({ onEntityChanged: () => () => {} }));

const acme: ApplicationRow = {
  id: 1,
  company: 'Acme',
  role: 'Dev',
  location: '',
  url: '',
  stage: 'applied',
  source: 'clip',
  materials: 'letter',
  letterVersion: 1,
  notes: '',
  draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z',
  appliedAt: '2026-11-01T09:00:00Z',
};

const nudge: DueView = {
  kind: 'applied_nudge',
  appId: 1,
  roundId: 0,
  company: 'Acme',
  role: 'Dev',
  interviewer: '',
  dueSince: '2026-11-08T09:00:00Z',
  daysSince: 7,
};
const otherJob: DueView = { ...nudge, kind: 'thank_you', appId: 2, roundId: 5, company: 'Globex' };

const api = {
  interviewLists: vi.fn<() => Promise<RoundLists>>(() => Promise.resolve({ upcoming: [], past: [] })),
  followupsDue: vi.fn<() => Promise<DueView[]>>(),
  followupDraft: vi.fn<(k: FollowupKind, appId: number, roundId: number) => Promise<FollowupDraft>>(),
  saveFollowupDraft: vi.fn<(d: FollowupInput) => Promise<FollowupDraft>>(),
  openCompose: vi.fn<(d: FollowupInput, c: MailClient) => Promise<void>>(() => Promise.resolve()),
  logFollowup: vi.fn<(d: FollowupInput, s: 'sent' | 'skipped') => Promise<void>>(() => Promise.resolve()),
  questions: vi.fn<(appId: number) => Promise<AppQuestions>>((appId) =>
    Promise.resolve({ appId, questions: [], hasDescription: true }),
  ),
  suggestQuestions: vi.fn<(appId: number, roundId?: number) => Promise<AppQuestions>>(),
};
vi.mock('../../lib/api', () => ({ api }));

const { default: JobInterviews } = await import('./Interviews.svelte');
const { mailClient } = await import('../../lib/stores/mailClient');
const { userZone, wallClock } = await import('../../lib/interviews');

const round = (id: number, zone: string): RoundView => ({
  id,
  appId: 1,
  company: 'Acme',
  role: 'Dev',
  stage: 'interviewing',
  local: '2026-11-03T18:00',
  zone,
  startsAt: '2026-11-04T00:00:00Z',
  endsAt: '2026-11-04T01:00:00Z',
  durationMin: 60,
  kind: 'video',
  location: '',
  link: '',
  interviewers: [],
  prepNotes: '',
  postNotes: '',
  outcome: '',
  questions: [],
});

describe("R30 the job page's rounds", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.followupsDue.mockResolvedValue([]);
  });
  afterEach(() => {
    api.interviewLists.mockResolvedValue({ upcoming: [], past: [] });
  });

  it("a round in another zone also shows the user's own time, as the Interviews tab does (G3-S1B-5)", async () => {
    const away = userZone() === 'Asia/Tokyo' ? 'Europe/Warsaw' : 'Asia/Tokyo';
    api.interviewLists.mockResolvedValue({ upcoming: [round(5, away), round(6, userZone())], past: [] });
    render(JobInterviews, { row: acme });
    const items = await screen.findAllByRole('listitem');
    expect(items).toHaveLength(2);
    const [first, second] = items;
    expect(first).toHaveTextContent(`(${away})`);
    expect(first).toHaveTextContent(/Your time: /);
    expect(second).not.toHaveTextContent(/Your time/);
  });
});

describe("R73 the job page's follow-ups", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mailClient.set('gmail');
    api.followupsDue.mockResolvedValue([otherJob, nudge]);
    api.followupDraft.mockImplementation((kind, appId, roundId) =>
      Promise.resolve({
        kind,
        appId,
        roundId,
        to: '',
        subject: 'Following up',
        body: 'Hello',
        due: { kind, roundId },
        problems: [],
        warnings: [],
      }),
    );
  });

  it("shows only this job's follow-up, its draft already open, ready to send", async () => {
    const user = userEvent.setup();
    render(JobInterviews, { row: acme });
    const item = await screen.findByRole('article', { name: 'Follow-up: Acme' });
    expect(await within(item).findByRole('textbox', { name: 'Subject' })).toHaveValue('Following up');
    expect(api.followupDraft).toHaveBeenCalledWith('applied_nudge', 1, 0);
    expect(screen.queryByRole('article', { name: /globex/i })).not.toBeInTheDocument();

    await user.click(within(item).getByRole('button', { name: 'Open in Gmail' }));
    expect(api.openCompose).toHaveBeenCalledWith(expect.objectContaining({ appId: 1, subject: 'Following up' }), 'gmail');
    await user.click(within(within(item).getByRole('group', { name: /sent\?/i })).getByRole('button', { name: 'Sent' }));
    expect(api.logFollowup).toHaveBeenCalledWith(expect.objectContaining({ kind: 'applied_nudge', appId: 1 }), 'sent');
  });

  it('the mail client is the one chosen in the Interviews tab', async () => {
    mailClient.set('outlook');
    render(JobInterviews, { row: acme });
    const item = await screen.findByRole('article', { name: 'Follow-up: Acme' });
    expect(await within(item).findByRole('button', { name: 'Open in Outlook.com' })).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: /send with/i })).toHaveValue('outlook');
  });

  it('has no follow-ups section when nothing is due for this job', async () => {
    api.followupsDue.mockResolvedValue([otherJob]);
    render(JobInterviews, { row: acme });
    expect(await screen.findByText('None scheduled.')).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Follow-ups' })).not.toBeInTheDocument();
    expect(api.followupDraft).not.toHaveBeenCalled();
  });

  it('a draft that cannot load says why on its item', async () => {
    api.followupDraft.mockRejectedValue('The follow-up template could not be read.');
    render(JobInterviews, { row: acme });
    const item = await screen.findByRole('article', { name: 'Follow-up: Acme' });
    expect(await within(item).findByRole('alert')).toHaveTextContent('The follow-up template could not be read.');
  });
});

describe('R85 questions to ask on the job page', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.followupsDue.mockResolvedValue([]);
    api.interviewLists.mockResolvedValue({ upcoming: [], past: [] });
    api.questions.mockResolvedValue({ appId: 1, questions: ['Saved question?'], hasDescription: true });
  });

  it('R85: the job page offers questions with no round', async () => {
    const user = userEvent.setup();
    const fresh = Array.from({ length: 8 }, (_, i) => `New question ${i + 1}?`);
    api.suggestQuestions.mockResolvedValue({ appId: 1, questions: fresh, hasDescription: true });
    render(JobInterviews, { row: acme }); // Applied, and no rounds
    const panel = await screen.findByRole('region', { name: 'Questions to ask' });
    expect(await within(panel).findByText('Saved question?')).toBeInTheDocument();
    expect(api.questions).toHaveBeenCalledWith(1);
    expect(within(panel).queryByRole('combobox')).not.toBeInTheDocument();

    await user.click(within(panel).getByRole('button', { name: 'Suggest questions again' }));
    expect(api.suggestQuestions).toHaveBeenCalledWith(1, 0);
    // The new set shows at once, before any refresh.
    expect(await within(panel).findByText('New question 8?')).toBeInTheDocument();
    expect(within(panel).queryByText('Saved question?')).not.toBeInTheDocument();
  });

  it("R85: the job page's picker offers any interview or one of the job's rounds", async () => {
    const user = userEvent.setup();
    const video = round(5, 'UTC');
    const phone: RoundView = { ...round(6, 'UTC'), kind: 'phone', local: '2026-10-20T09:00' };
    const elsewhere: RoundView = { ...round(9, 'UTC'), appId: 2, company: 'Globex', kind: 'panel' };
    api.interviewLists.mockResolvedValue({ upcoming: [video, elsewhere], past: [phone] });
    api.suggestQuestions.mockResolvedValue({ appId: 1, questions: ['Asked?'], hasDescription: true });
    render(JobInterviews, { row: acme });
    const panel = await screen.findByRole('region', { name: 'Questions to ask' });
    const picker = await within(panel).findByRole('combobox', { name: 'Interview' });
    expect(within(picker).getAllByRole('option').map((o) => o.textContent)).toEqual([
      'Any interview',
      `Video · ${wallClock(video.local)}`,
      `Phone · ${wallClock(phone.local)}`,
    ]);
    expect(picker).toHaveValue('0');

    const suggest = within(panel).getByRole('button', { name: /^Suggest questions/ });
    await user.click(suggest);
    expect(api.suggestQuestions).toHaveBeenLastCalledWith(1, 0);
    await user.selectOptions(picker, '6');
    await user.click(suggest);
    expect(api.suggestQuestions).toHaveBeenLastCalledWith(1, 6);
  });
});
