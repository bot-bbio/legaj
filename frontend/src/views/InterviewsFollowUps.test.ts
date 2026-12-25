import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  ApplicationRow,
  DueView,
  FollowupDraft,
  FollowupInput,
  FollowupKind,
  MailClient,
  RoundLists,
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
