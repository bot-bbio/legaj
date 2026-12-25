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
  switchFollowup: vi.fn<(d: FollowupInput, k: FollowupKind) => Promise<FollowupDraft>>(),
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
        model: '',
        edited: false,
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

  it('with nothing due for this job, the follow-ups section shows only the start control (R84)', async () => {
    api.followupsDue.mockResolvedValue([otherJob]);
    render(JobInterviews, { row: acme });
    expect(await screen.findByText('None scheduled.')).toBeInTheDocument();
    const section = screen.getByRole('region', { name: 'Follow-ups' });
    expect(within(section).getByRole('form', { name: 'Write a follow-up' })).toBeInTheDocument();
    expect(within(section).queryByRole('article')).not.toBeInTheDocument();
    expect(within(section).queryByRole('combobox', { name: /send with/i })).not.toBeInTheDocument();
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

describe('R84 any follow-up from the job page', () => {
  const drafted = (kind: string, appId: number, roundId: number): FollowupDraft => ({
    kind,
    appId,
    roundId,
    to: '',
    subject: `${kind} subject`,
    body: `${kind} body`,
    due: { kind: 'none', roundId: 0 },
    model: '',
    edited: false,
    problems: [],
    warnings: [],
  });
  const video = round(5, 'UTC');
  const phone: RoundView = { ...round(6, 'UTC'), kind: 'phone', local: '2026-10-20T09:00' };
  const checkIn: DueView = { ...nudge, kind: 'check_in', roundId: 5, interviewer: 'Grace Hopper', daysSince: 9 };

  const startForm = (): Promise<HTMLElement> => screen.findByRole('form', { name: 'Write a follow-up' });
  async function write(user: ReturnType<typeof userEvent.setup>, kind: FollowupKind, roundId?: number): Promise<void> {
    const start = await startForm();
    await user.selectOptions(within(start).getByRole('combobox', { name: 'Kind' }), kind);
    if (roundId !== undefined) await user.selectOptions(within(start).getByRole('combobox', { name: 'Round' }), String(roundId));
    await user.click(within(start).getByRole('button', { name: 'Write' }));
  }

  beforeEach(() => {
    vi.clearAllMocks();
    mailClient.set('gmail');
    api.followupsDue.mockResolvedValue([otherJob]);
    api.interviewLists.mockResolvedValue({ upcoming: [], past: [] });
    api.followupDraft.mockImplementation((kind, appId, roundId) => Promise.resolve(drafted(kind, appId, roundId)));
    api.switchFollowup.mockImplementation((d, kind) =>
      Promise.resolve(drafted(kind, d.appId, kind === 'applied_nudge' ? 0 : d.roundId)),
    );
  });
  afterEach(() => {
    api.interviewLists.mockResolvedValue({ upcoming: [], past: [] });
  });

  it('R84: any kind starts on a job with no round', async () => {
    const user = userEvent.setup();
    render(JobInterviews, { row: acme });
    const start = await startForm();
    expect(within(start).getAllByRole('option').map((o) => o.textContent)).toEqual([
      'Applied nudge',
      'Thank-you',
      'Check-in',
      'Custom',
    ]);
    expect(within(start).getByRole('combobox', { name: 'Kind' })).toHaveValue('applied_nudge');
    expect(within(start).queryByRole('combobox', { name: 'Round' })).not.toBeInTheDocument();
    expect(screen.queryByRole('article')).not.toBeInTheDocument();

    const labels: [FollowupKind, string][] = [
      ['applied_nudge', 'Follow-up'],
      ['thank_you', 'Thank-you'],
      ['check_in', 'Check-in'],
      ['custom', 'Custom follow-up'],
    ];
    for (const [kind, label] of labels) {
      await write(user, kind);
      expect(api.followupDraft).toHaveBeenLastCalledWith(kind, 1, 0);
      const item = await screen.findByRole('article', { name: `${label}: Acme` });
      expect(await within(item).findByRole('textbox', { name: 'Subject' })).toHaveValue(`${kind} subject`);
      expect(within(item).getByRole('combobox', { name: 'Kind' })).toHaveValue(kind);
      // A started follow-up isn't due: no "Applied …", "No news …" or "Interview ended …" line.
      expect(item).not.toHaveTextContent(/Applied \d|No news|Interview ended/);
    }
    expect(screen.getAllByRole('article')).toHaveLength(4);

    // Write on a kind and round that already has a composer opens that one.
    const custom = screen.getByRole('article', { name: 'Custom follow-up: Acme' });
    await user.click(within(custom).getByRole('button', { name: 'Hide draft' }));
    expect(within(custom).queryByRole('textbox', { name: 'Subject' })).not.toBeInTheDocument();
    await write(user, 'custom');
    expect(await within(custom).findByRole('textbox', { name: 'Subject' })).toBeInTheDocument();
    expect(screen.getAllByRole('article')).toHaveLength(4);
    expect(api.followupDraft).toHaveBeenCalledTimes(4);
  });

  it("R84: the job page's start control has no job picker", async () => {
    const user = userEvent.setup();
    api.interviewLists.mockResolvedValue({ upcoming: [video], past: [phone] });
    render(JobInterviews, { row: acme });
    const start = await startForm();
    const roundPicker = await within(start).findByRole('combobox', { name: 'Round' });
    expect(within(start).queryByRole('combobox', { name: 'Job' })).not.toBeInTheDocument();
    expect(within(start).getAllByRole('combobox')).toEqual([within(start).getByRole('combobox', { name: 'Kind' }), roundPicker]);
    // It's about this job already: Write is ready at once, with this job's id.
    const button = within(start).getByRole('button', { name: 'Write' });
    expect(button).toBeEnabled();
    await write(user, 'check_in', 6);
    expect(api.followupDraft).toHaveBeenCalledWith('check_in', 1, 6);
    expect(await screen.findByRole('article', { name: 'Check-in: Acme' })).toBeInTheDocument();
  });

  it('R84: a check-in due item opens its draft', async () => {
    api.followupsDue.mockResolvedValue([checkIn, otherJob]);
    render(JobInterviews, { row: acme });
    const item = await screen.findByRole('article', { name: 'Check-in: Acme' });
    expect(await within(item).findByRole('textbox', { name: 'Subject' })).toHaveValue('check_in subject');
    expect(api.followupDraft).toHaveBeenCalledWith('check_in', 1, 5);
    expect(item).toHaveTextContent('No news for 9 days · Grace Hopper');
    expect(item).not.toHaveTextContent(/Applied \d/);
  });

  it("R84: each due kind's line says why it's due", async () => {
    const thanks: DueView = { ...nudge, kind: 'thank_you', roundId: 5, interviewer: 'Grace Hopper', dueSince: '2026-11-04T01:00:00Z' };
    api.followupsDue.mockResolvedValue([nudge, thanks]);
    render(JobInterviews, { row: acme });
    const n = await screen.findByRole('article', { name: 'Follow-up: Acme' });
    expect(n).toHaveTextContent('Applied 7 days ago');
    const t = await screen.findByRole('article', { name: 'Thank-you: Acme' });
    const ended = new Date(thanks.dueSince).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
    expect(t).toHaveTextContent(`Interview ended ${ended} · Grace Hopper`);
    expect(t).not.toHaveTextContent(/Applied \d/);
  });

  it('R84: a thank-you starts with the chosen round', async () => {
    const user = userEvent.setup();
    api.interviewLists.mockResolvedValue({ upcoming: [video], past: [phone] });
    render(JobInterviews, { row: acme });
    const start = await startForm();
    const roundPicker = await within(start).findByRole('combobox', { name: 'Round' });
    expect(within(roundPicker).getAllByRole('option').map((o) => o.textContent)).toEqual([
      'No round',
      `Video · ${wallClock(video.local)}`,
      `Phone · ${wallClock(phone.local)}`,
    ]);
    await write(user, 'thank_you', 6);
    expect(api.followupDraft).toHaveBeenCalledWith('thank_you', 1, 6);
    expect(await screen.findByRole('article', { name: 'Thank-you: Acme' })).toBeInTheDocument();
  });

  it('R84: an applied nudge has no round', async () => {
    const user = userEvent.setup();
    api.interviewLists.mockResolvedValue({ upcoming: [video], past: [phone] });
    render(JobInterviews, { row: acme });
    const start = await startForm();
    const kind = within(start).getByRole('combobox', { name: 'Kind' });
    const roundPicker = await within(start).findByRole('combobox', { name: 'Round' });
    expect(roundPicker).toBeDisabled();
    expect(roundPicker).toHaveValue('0');

    await user.selectOptions(kind, 'check_in');
    expect(roundPicker).toBeEnabled();
    await user.selectOptions(roundPicker, '5');
    await user.selectOptions(kind, 'applied_nudge');
    expect(roundPicker).toBeDisabled();
    expect(roundPicker).toHaveValue('0');
    await user.click(within(start).getByRole('button', { name: 'Write' }));
    expect(api.followupDraft).toHaveBeenCalledWith('applied_nudge', 1, 0);
  });

  it('R84: a started check-in opens the due one', async () => {
    const user = userEvent.setup();
    api.followupsDue.mockResolvedValue([checkIn]);
    api.interviewLists.mockResolvedValue({ upcoming: [video], past: [phone] });
    render(JobInterviews, { row: acme });
    const due = await screen.findByRole('article', { name: 'Check-in: Acme' });
    const subject = await within(due).findByRole('textbox', { name: 'Subject' });
    await user.click(within(due).getByRole('button', { name: 'Hide draft' }));
    expect(subject).not.toBeInTheDocument();

    await write(user, 'check_in', 6);
    expect(await within(due).findByRole('textbox', { name: 'Subject' })).toBeInTheDocument();
    expect(screen.getAllByRole('article')).toHaveLength(1);
    expect(api.followupDraft).toHaveBeenCalledTimes(1);

    // Started with no due one, a second check-in opens the first, whatever its round.
    api.followupsDue.mockResolvedValue([]);
    await user.click(within(due).getByRole('button', { name: 'Skip' }));
    expect(await screen.findByRole('form', { name: 'Write a follow-up' })).toBeInTheDocument();
    await vi.waitFor(() => expect(screen.queryByRole('article')).not.toBeInTheDocument());
    await write(user, 'check_in', 6);
    const started = await screen.findByRole('article', { name: 'Check-in: Acme' });
    await write(user, 'check_in', 0);
    expect(screen.getAllByRole('article')).toEqual([started]);
    expect(api.followupDraft).toHaveBeenCalledTimes(2);
  });

  it("R84: a started follow-up that's sent leaves the list", async () => {
    const user = userEvent.setup();
    render(JobInterviews, { row: acme });
    await write(user, 'custom');
    const item = await screen.findByRole('article', { name: 'Custom follow-up: Acme' });
    await user.click(await within(item).findByRole('button', { name: 'Open in Gmail' }));
    await user.click(within(within(item).getByRole('group', { name: /sent\?/i })).getByRole('button', { name: 'Sent' }));
    expect(api.logFollowup).toHaveBeenCalledWith(expect.objectContaining({ kind: 'custom', appId: 1, roundId: 0 }), 'sent');
    await vi.waitFor(() => expect(screen.queryByRole('article')).not.toBeInTheDocument());

    // Written again, it's a new draft; a skipped one leaves too.
    await write(user, 'custom');
    const again = await screen.findByRole('article', { name: 'Custom follow-up: Acme' });
    expect(api.followupDraft).toHaveBeenCalledTimes(2);
    await within(again).findByRole('textbox', { name: 'Subject' });
    await user.click(within(again).getByRole('button', { name: 'Skip' }));
    expect(api.logFollowup).toHaveBeenLastCalledWith(expect.objectContaining({ kind: 'custom' }), 'skipped');
    await vi.waitFor(() => expect(screen.queryByRole('article')).not.toBeInTheDocument());
  });

  it("R84: a started follow-up switched to another kind takes that kind's place", async () => {
    const user = userEvent.setup();
    render(JobInterviews, { row: acme });
    await write(user, 'custom');
    const item = await screen.findByRole('article', { name: 'Custom follow-up: Acme' });
    await user.selectOptions(await within(item).findByRole('combobox', { name: 'Kind' }), 'thank_you');
    expect(api.switchFollowup).toHaveBeenCalledWith(expect.objectContaining({ kind: 'custom', roundId: 0 }), 'thank_you');
    expect(await within(item).findByDisplayValue('thank_you body')).toBeInTheDocument();
    expect(item).toHaveAccessibleName('Thank-you: Acme');

    // Thank-you with no round is that composer now; custom is free again.
    await write(user, 'thank_you');
    expect(screen.getAllByRole('article')).toEqual([item]);
    await write(user, 'custom');
    expect(await screen.findByRole('article', { name: 'Custom follow-up: Acme' })).toBeInTheDocument();
    expect(screen.getAllByRole('article')).toHaveLength(2);
    expect(api.followupDraft).toHaveBeenLastCalledWith('custom', 1, 0);
  });

  it("R84: a started follow-up can't be switched onto another composer's draft", async () => {
    const user = userEvent.setup();
    api.followupsDue.mockResolvedValue([nudge]);
    render(JobInterviews, { row: acme });
    await screen.findByRole('article', { name: 'Follow-up: Acme' });
    await write(user, 'custom');
    const item = await screen.findByRole('article', { name: 'Custom follow-up: Acme' });
    const kind = await within(item).findByRole('combobox', { name: 'Kind' });
    await user.selectOptions(kind, 'applied_nudge');
    expect(await within(item).findByRole('alert')).toHaveTextContent(
      'This job already has a draft of that kind. Send, skip or edit that one instead.',
    );
    expect(api.switchFollowup).not.toHaveBeenCalled();
    expect(kind).toHaveValue('custom');
    expect(screen.getAllByRole('article')).toHaveLength(2);
  });
});
