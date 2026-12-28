import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  ApplicationRow,
  DueView,
  FollowupDraft,
  FollowupInput,
  FollowupKind,
  MailClient,
  RoundLists,
  RoundView,
} from '../lib/api';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

// The backend lists the longest due first (D29); the view keeps that order.
const nudge: DueView = {
  kind: 'applied_nudge',
  appId: 1,
  roundId: 0,
  company: 'Acme',
  role: 'Dev',
  interviewer: '',
  dueSince: '2026-11-02T00:00:00Z',
  daysSince: 8,
};
const thanks: DueView = { ...nudge, kind: 'thank_you', appId: 2, roundId: 5, company: 'Globex', daysSince: 0 };
const flagged: DueView = { ...nudge, kind: 'thank_you', appId: 3, roundId: 6, company: 'Initech' };

const draftFor = (d: DueView, problems: string[] = []): FollowupDraft => ({
  kind: d.kind,
  appId: d.appId,
  roundId: d.roundId,
  to: '',
  subject: `About ${d.company}`,
  body: `Hello ${d.company}`,
  due: { kind: d.kind, roundId: d.roundId },
  model: '',
  edited: false,
  problems,
  warnings: [],
});

const api = {
  listApplications: vi.fn<() => Promise<ApplicationRow[]>>(() => Promise.resolve([])),
  interviewLists: vi.fn<() => Promise<RoundLists>>(() => Promise.resolve({ upcoming: [], past: [] })),
  followupsDue: vi.fn<() => Promise<DueView[]>>(),
  followupDraft: vi.fn<(k: FollowupKind, appId: number, roundId: number) => Promise<FollowupDraft>>(),
  saveFollowupDraft: vi.fn<(d: FollowupInput) => Promise<FollowupDraft>>(),
  openCompose: vi.fn<(d: FollowupInput, c: MailClient) => Promise<void>>(() => Promise.resolve()),
  logFollowup: vi.fn<(d: FollowupInput, s: 'sent' | 'skipped') => Promise<void>>(() => Promise.resolve()),
};
vi.mock('../lib/api', () => ({ api }));

const { default: Interviews } = await import('./Interviews.svelte');
const { openInterviews } = await import('../lib/stores/interviewsIntent');
const { mailClient } = await import('../lib/stores/mailClient');
const { wallClock } = await import('../lib/interviews');
const { dueStore } = await import('../lib/stores/due');

async function followUps(user: ReturnType<typeof userEvent.setup>): Promise<HTMLElement> {
  render(Interviews);
  await user.click(await screen.findByRole('tab', { name: /^Follow-ups/ }));
  return screen.getByRole('tabpanel', { name: /^Follow-ups/ });
}

beforeEach(() => {
  vi.clearAllMocks();
  mailClient.set('gmail');
  api.followupsDue.mockResolvedValue([nudge, thanks, flagged]);
  api.followupDraft.mockImplementation((_k, appId) => {
    const d = [nudge, thanks, flagged].find((x) => x.appId === appId) ?? nudge;
    return Promise.resolve(draftFor(d, d === flagged ? ['Fill in {interviewer} before sending.'] : []));
  });
  api.saveFollowupDraft.mockImplementation((d) => Promise.resolve({ ...d, edited: false, problems: [], warnings: [] }));
});

describe('R73 Interviews has Upcoming, Follow-ups and Past', () => {
  it('three sub-tabs, Upcoming first; Follow-ups counts what is due', async () => {
    render(Interviews);
    const tabs = screen.getAllByRole('tab').map((t) => t.textContent.trim());
    expect(tabs[0]).toBe('Upcoming');
    expect(tabs[2]).toBe('Past');
    expect(await screen.findByRole('tab', { name: 'Follow-ups (3)' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Upcoming' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('tabpanel', { name: 'Upcoming' })).toHaveTextContent(/no upcoming interviews/i);
  });

  it('nudges and thank-yous are one list, longest due first', async () => {
    const user = userEvent.setup();
    const panel = await followUps(user);
    const items = await within(panel).findAllByRole('article');
    expect(items.map((a) => a.getAttribute('aria-label'))).toEqual([
      'Follow-up: Acme',
      'Thank-you: Globex',
      'Thank-you: Initech',
    ]);
  });

  it('Write opens the draft in place, inside its item, not beside the list or over it', async () => {
    const user = userEvent.setup();
    const panel = await followUps(user);
    const acme = await within(panel).findByRole('article', { name: 'Follow-up: Acme' });
    await user.click(within(acme).getByRole('button', { name: 'Write' }));
    expect(await within(acme).findByRole('textbox', { name: 'Subject' })).toHaveValue('About Acme');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(screen.queryByRole('complementary')).not.toBeInTheDocument();
    await user.click(within(acme).getByRole('button', { name: 'Hide draft' }));
    expect(within(acme).queryByRole('textbox', { name: 'Subject' })).not.toBeInTheDocument();
  });

  it("R45 Home's follow-ups due opens Interviews on Follow-ups, once", async () => {
    openInterviews({ tab: 'followups' });
    const first = render(Interviews);
    expect(screen.getByRole('tab', { name: /^Follow-ups/ })).toHaveAttribute('aria-selected', 'true');
    first.unmount();
    render(Interviews);
    expect(screen.getByRole('tab', { name: 'Upcoming' })).toHaveAttribute('aria-selected', 'true');
  });
});

describe('R29 the Follow-ups sub-tab', () => {
  it('Open all due confirms, then the Sent? prompt logs an event', async () => {
    const user = userEvent.setup();
    const panel = await followUps(user);
    await user.click(await within(panel).findByRole('button', { name: /open all due \(3\)/i }));

    // Nothing opens until the user confirms.
    expect(api.openCompose).not.toHaveBeenCalled();
    const confirm = screen.getByRole('alertdialog', { name: /open all due/i });
    expect(confirm).toHaveTextContent('3 compose windows will open in Gmail.');
    await user.click(within(confirm).getByRole('button', { name: /^open all$/i }));

    expect(api.openCompose).toHaveBeenCalledTimes(2);
    expect(api.openCompose.mock.calls.map((c) => c[0].appId).sort()).toEqual([1, 2]);
    expect(api.openCompose.mock.calls.every((c) => c[1] === 'gmail')).toBe(true);
    // The flagged draft isn't opened; the user is told why.
    expect(await screen.findByText(/initech.*fill in \{interviewer\}/i)).toBeInTheDocument();

    const acme = screen.getByRole('article', { name: /acme/i });
    const prompt = within(acme).getByRole('group', { name: /sent\?/i });
    await user.click(within(prompt).getByRole('button', { name: /^sent$/i }));
    expect(api.logFollowup).toHaveBeenCalledWith(
      expect.objectContaining({ kind: 'applied_nudge', appId: 1, subject: 'About Acme', body: 'Hello Acme' }),
      'sent',
    );
  });

  it('Open all sends the drafts as edited', async () => {
    const user = userEvent.setup();
    const panel = await followUps(user);
    const globex = await within(panel).findByRole('article', { name: /globex/i });
    await user.click(within(globex).getByRole('button', { name: 'Write' }));
    const subject = await within(globex).findByRole('textbox', { name: 'Subject' });
    await user.clear(subject);
    await user.type(subject, 'Thank you');
    await user.click(within(panel).getByRole('button', { name: /open all due/i }));
    await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: /^open all$/i }));
    expect(api.openCompose).toHaveBeenCalledWith(expect.objectContaining({ appId: 2, subject: 'Thank you' }), 'gmail');
  });

  it('Cancel opens nothing', async () => {
    const user = userEvent.setup();
    const panel = await followUps(user);
    await user.click(await within(panel).findByRole('button', { name: /open all due/i }));
    await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: /cancel/i }));
    expect(api.openCompose).not.toHaveBeenCalled();
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
  });

  it('one draft: edit, open in the chosen client, then skip logs skipped', async () => {
    const user = userEvent.setup();
    const panel = await followUps(user);
    await user.selectOptions(within(panel).getByRole('combobox', { name: /send with/i }), 'mailto');
    const globex = await within(panel).findByRole('article', { name: /globex/i });
    await user.click(within(globex).getByRole('button', { name: /write/i }));
    const to = await within(globex).findByRole('textbox', { name: /^to/i });
    await user.type(to, 'grace@example.com');
    await user.click(within(globex).getByRole('button', { name: /open in your mail app/i }));
    expect(api.openCompose).toHaveBeenCalledWith(expect.objectContaining({ appId: 2, to: 'grace@example.com' }), 'mailto');

    const prompt = within(globex).getByRole('group', { name: /sent\?/i });
    await user.click(within(prompt).getByRole('button', { name: /skip/i }));
    expect(api.logFollowup).toHaveBeenCalledWith(expect.objectContaining({ appId: 2, roundId: 5 }), 'skipped');
  });

  it('Not yet keeps it due and offers Skip again', async () => {
    const user = userEvent.setup();
    const panel = await followUps(user);
    const acme = await within(panel).findByRole('article', { name: /acme/i });
    await user.click(within(acme).getByRole('button', { name: 'Write' }));
    await user.click(await within(acme).findByRole('button', { name: 'Open in Gmail' }));
    await user.click(within(within(acme).getByRole('group', { name: /sent\?/i })).getByRole('button', { name: 'Not yet' }));
    expect(within(acme).queryByRole('group', { name: /sent\?/i })).not.toBeInTheDocument();
    expect(within(acme).getByRole('button', { name: 'Skip' })).toBeInTheDocument();
    expect(api.logFollowup).not.toHaveBeenCalled();
  });

  it('a failed open says why on its item and asks nothing', async () => {
    const user = userEvent.setup();
    api.openCompose.mockRejectedValueOnce('Gmail could not be opened.');
    const panel = await followUps(user);
    const acme = await within(panel).findByRole('article', { name: /acme/i });
    await user.click(within(acme).getByRole('button', { name: 'Write' }));
    await user.click(await within(acme).findByRole('button', { name: 'Open in Gmail' }));
    expect(await within(acme).findByRole('alert')).toHaveTextContent('Gmail could not be opened.');
    expect(within(acme).queryByRole('group', { name: /sent\?/i })).not.toBeInTheDocument();
  });

  it('shows when nothing is due', async () => {
    const user = userEvent.setup();
    api.followupsDue.mockResolvedValue([]);
    const panel = await followUps(user);
    expect(await within(panel).findByText(/nothing is due/i)).toBeInTheDocument();
    expect(within(panel).queryByRole('button', { name: /open all due/i })).not.toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Follow-ups' })).toBeInTheDocument();
  });
});

describe('R84 any follow-up from Interviews › Follow-ups', () => {
  const job = (id: number, company: string, role: string): ApplicationRow => ({
    id,
    company,
    role,
    location: '',
    url: '',
    stage: 'interviewing',
    source: 'clip',
    materials: 'letter',
    letterVersion: 0,
    notes: '',
    draftWaiting: false,
    createdAt: '2026-11-01T09:00:00Z',
    appliedAt: '2026-11-01T09:00:00Z',
  });
  const round = (id: number, appId: number, kind: string, local: string): RoundView => ({
    id,
    appId,
    company: appId === 1 ? 'Acme' : 'Globex',
    role: 'Dev',
    stage: 'interviewing',
    local,
    zone: 'UTC',
    startsAt: `${local}:00Z`,
    endsAt: `${local}:00Z`,
    durationMin: 60,
    kind,
    location: '',
    link: '',
    interviewers: [],
    prepNotes: '',
    postNotes: '',
    outcome: '',
    questions: [],
  });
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

  const acme = job(1, 'Acme', 'Dev');
  const globex = job(2, 'Globex', 'Designer');
  // Acme has one round; Globex has two, one coming up and one past.
  const acmeScreen = round(23, 1, 'phone', '2026-11-05T10:00');
  const globexVideo = round(21, 2, 'video', '2026-11-20T15:00');
  const globexPanel = round(22, 2, 'panel', '2026-11-03T09:00');

  const startForm = (panel: HTMLElement): Promise<HTMLElement> =>
    within(panel).findByRole('form', { name: 'Write a follow-up' });
  async function write(
    user: ReturnType<typeof userEvent.setup>,
    panel: HTMLElement,
    appId: number,
    kind: FollowupKind,
    roundId?: number,
  ): Promise<void> {
    const start = await startForm(panel);
    await user.selectOptions(within(start).getByRole('combobox', { name: 'Job' }), String(appId));
    await user.selectOptions(within(start).getByRole('combobox', { name: 'Kind' }), kind);
    if (roundId !== undefined) await user.selectOptions(within(start).getByRole('combobox', { name: 'Round' }), String(roundId));
    await user.click(within(start).getByRole('button', { name: 'Write' }));
  }

  beforeEach(() => {
    api.followupsDue.mockResolvedValue([]);
    api.listApplications.mockResolvedValue([acme, globex]);
    api.interviewLists.mockResolvedValue({ upcoming: [globexVideo], past: [acmeScreen, globexPanel] });
    api.followupDraft.mockImplementation((kind, appId, roundId) => Promise.resolve(drafted(kind, appId, roundId)));
  });
  afterEach(() => {
    api.listApplications.mockResolvedValue([]);
    api.interviewLists.mockResolvedValue({ upcoming: [], past: [] });
  });

  it('R84: Interviews › Follow-ups starts any kind for a chosen job', async () => {
    const user = userEvent.setup();
    const panel = await followUps(user);
    expect(await within(panel).findByText(/nothing is due/i)).toBeInTheDocument();
    const start = await startForm(panel);
    const jobPicker = within(start).getByRole('combobox', { name: 'Job' });
    expect(within(jobPicker).getAllByRole('option').map((o) => o.textContent)).toEqual([
      'Choose a job',
      'Acme · Dev',
      'Globex · Designer',
    ]);
    expect(jobPicker).toHaveValue('0');
    // No job, no rounds to offer.
    expect(within(start).queryByRole('combobox', { name: 'Round' })).not.toBeInTheDocument();

    await user.selectOptions(jobPicker, '2');
    await user.selectOptions(within(start).getByRole('combobox', { name: 'Kind' }), 'thank_you');
    const roundPicker = within(start).getByRole('combobox', { name: 'Round' });
    expect(within(roundPicker).getAllByRole('option').map((o) => o.textContent)).toEqual([
      'No round',
      `Video · ${wallClock(globexVideo.local)}`,
      `Panel · ${wallClock(globexPanel.local)}`,
    ]);
    await user.selectOptions(roundPicker, '22');
    await user.click(within(start).getByRole('button', { name: 'Write' }));

    expect(api.followupDraft).toHaveBeenCalledWith('thank_you', 2, 22);
    const item = await within(panel).findByRole('article', { name: 'Thank-you: Globex' });
    expect(await within(item).findByRole('textbox', { name: 'Subject' })).toHaveValue('thank_you subject');
    expect(within(item).getByRole('combobox', { name: 'Kind' })).toHaveValue('thank_you');
    expect(item).toHaveTextContent('Designer');
    // Nothing is due still, and the start control stays below the list.
    expect(within(panel).getByText(/nothing is due/i)).toBeInTheDocument();
    expect(item.compareDocumentPosition(start) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('R84: the job picker names each job by its company and role', async () => {
    const user = userEvent.setup();
    api.listApplications.mockResolvedValue([acme, job(3, '', 'Analyst'), job(4, 'Initech', ''), job(5, '', '')]);
    const panel = await followUps(user);
    const start = await startForm(panel);
    expect(
      within(within(start).getByRole('combobox', { name: 'Job' }))
        .getAllByRole('option')
        .map((o) => o.textContent),
    ).toEqual(['Choose a job', 'Acme · Dev', 'Analyst', 'Initech', 'Untitled application']);
  });

  it('R84: Write waits for a job', async () => {
    const user = userEvent.setup();
    const panel = await followUps(user);
    const start = await startForm(panel);
    const button = within(start).getByRole('button', { name: 'Write' });
    expect(button).toBeDisabled();
    await user.click(button);
    expect(api.followupDraft).not.toHaveBeenCalled();

    const jobPicker = within(start).getByRole('combobox', { name: 'Job' });
    await user.selectOptions(jobPicker, '1');
    expect(button).toBeEnabled();
    await user.selectOptions(jobPicker, '0');
    expect(button).toBeDisabled();
    expect(within(panel).queryByRole('article')).not.toBeInTheDocument();
  });

  it("R84: changing the job drops a round that isn't its own", async () => {
    const user = userEvent.setup();
    const panel = await followUps(user);
    const start = await startForm(panel);
    const jobPicker = within(start).getByRole('combobox', { name: 'Job' });
    await user.selectOptions(jobPicker, '2');
    await user.selectOptions(within(start).getByRole('combobox', { name: 'Kind' }), 'check_in');
    await user.selectOptions(within(start).getByRole('combobox', { name: 'Round' }), '21');

    await user.selectOptions(jobPicker, '1');
    const roundPicker = within(start).getByRole('combobox', { name: 'Round' });
    expect(within(roundPicker).getAllByRole('option').map((o) => o.textContent)).toEqual([
      'No round',
      `Phone · ${wallClock(acmeScreen.local)}`,
    ]);
    expect(roundPicker).toHaveValue('0');
    await user.click(within(start).getByRole('button', { name: 'Write' }));
    expect(api.followupDraft).toHaveBeenCalledWith('check_in', 1, 0);
    expect(await within(panel).findByRole('article', { name: 'Check-in: Acme' })).toBeInTheDocument();
  });

  it('R84: a started follow-up for a due item opens the due one', async () => {
    const user = userEvent.setup();
    api.followupsDue.mockResolvedValue([nudge]);
    const panel = await followUps(user);
    const due = await within(panel).findByRole('article', { name: 'Follow-up: Acme' });
    expect(within(due).queryByRole('textbox', { name: 'Subject' })).not.toBeInTheDocument();

    await write(user, panel, 1, 'applied_nudge');
    expect(await within(due).findByRole('textbox', { name: 'Subject' })).toHaveValue('applied_nudge subject');
    expect(within(panel).getAllByRole('article')).toEqual([due]);
    expect(api.followupDraft).toHaveBeenCalledTimes(1);
    expect(api.followupDraft).toHaveBeenCalledWith('applied_nudge', 1, 0);
  });

  it('R84: a started follow-up that falls due is listed once', async () => {
    const user = userEvent.setup();
    const panel = await followUps(user);
    await write(user, panel, 1, 'applied_nudge');
    await within(panel).findByRole('article', { name: 'Follow-up: Acme' });

    api.followupsDue.mockResolvedValue([nudge]);
    await dueStore.refresh();
    expect(await within(panel).findByRole('button', { name: 'Open all due (1)' })).toBeInTheDocument();
    expect(within(panel).getAllByRole('article')).toHaveLength(1);
  });

  it("R84: a started follow-up isn't counted in Open all due", async () => {
    const user = userEvent.setup();
    api.followupsDue.mockResolvedValue([nudge]);
    const panel = await followUps(user);
    await within(panel).findByRole('article', { name: 'Follow-up: Acme' });
    await write(user, panel, 2, 'custom');
    const started = await within(panel).findByRole('article', { name: 'Custom follow-up: Globex' });
    expect(await within(started).findByRole('textbox', { name: 'Subject' })).toHaveValue('custom subject');
    // The started one is listed after the due one.
    expect(within(panel).getAllByRole('article').map((a) => a.getAttribute('aria-label'))).toEqual([
      'Follow-up: Acme',
      'Custom follow-up: Globex',
    ]);
    expect(screen.getByRole('tab', { name: 'Follow-ups (1)' })).toBeInTheDocument();

    await user.click(within(panel).getByRole('button', { name: 'Open all due (1)' }));
    const confirm = screen.getByRole('alertdialog', { name: /open all due/i });
    expect(confirm).toHaveTextContent('1 compose window will open in Gmail.');
    await user.click(within(confirm).getByRole('button', { name: /^open all$/i }));
    expect(api.openCompose).toHaveBeenCalledTimes(1);
    expect(api.openCompose).toHaveBeenCalledWith(expect.objectContaining({ kind: 'applied_nudge', appId: 1 }), 'gmail');
  });

  it("R84: a started follow-up that's sent leaves the list", async () => {
    const user = userEvent.setup();
    const panel = await followUps(user);
    await write(user, panel, 1, 'custom');
    const item = await within(panel).findByRole('article', { name: 'Custom follow-up: Acme' });
    await user.click(await within(item).findByRole('button', { name: 'Open in Gmail' }));
    await user.click(within(within(item).getByRole('group', { name: /sent\?/i })).getByRole('button', { name: 'Sent' }));
    expect(api.logFollowup).toHaveBeenCalledWith(expect.objectContaining({ kind: 'custom', appId: 1, roundId: 0 }), 'sent');
    await vi.waitFor(() => expect(within(panel).queryByRole('article')).not.toBeInTheDocument());
    expect(within(panel).getByRole('form', { name: 'Write a follow-up' })).toBeInTheDocument();
  });

  it('R84: no start control without a live job', async () => {
    const user = userEvent.setup();
    api.listApplications.mockResolvedValue([]);
    const panel = await followUps(user);
    expect(await within(panel).findByText(/nothing is due/i)).toBeInTheDocument();
    expect(within(panel).queryByRole('form', { name: 'Write a follow-up' })).not.toBeInTheDocument();
  });

  it('R84: no start control until the due list has loaded', async () => {
    const user = userEvent.setup();
    api.followupsDue.mockRejectedValue('Follow-ups could not be read.');
    const panel = await followUps(user);
    expect(await within(panel).findByText('Follow-ups could not be read.')).toBeInTheDocument();
    expect(within(panel).queryByRole('form', { name: 'Write a follow-up' })).not.toBeInTheDocument();

    // Once the list loads the control shows: the jobs were there all along.
    api.followupsDue.mockResolvedValue([]);
    await dueStore.refresh();
    expect(await startForm(panel)).toBeInTheDocument();
  });
});
