import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { DueView, FollowupDraft, FollowupInput, FollowupKind, MailClient, RoundLists } from '../lib/api';
import type { EntityChange } from '../lib/events';

// Change events reach every store listening, as Go's would (R3).
const listeners = new Set<(c: EntityChange) => void>();
vi.mock('../lib/events', () => ({
  onEntityChanged: (cb: (c: EntityChange) => void) => {
    listeners.add(cb);
    return () => listeners.delete(cb);
  },
}));
const changed = (entity: EntityChange['entity']): void => listeners.forEach((cb) => cb({ entity, ids: [] }));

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

const draftFor = (d: DueView): FollowupDraft => ({
  kind: d.kind,
  appId: d.appId,
  roundId: d.roundId,
  to: '',
  subject: `About ${d.company}`,
  body: `Hello ${d.company}`,
  due: { kind: d.kind, roundId: d.roundId },
  model: '',
  edited: false,
  problems: [],
  warnings: [],
});

const api = {
  listApplications: vi.fn(() => Promise.resolve([])),
  interviewLists: vi.fn<() => Promise<RoundLists>>(() => Promise.resolve({ upcoming: [], past: [] })),
  followupsDue: vi.fn<() => Promise<DueView[]>>(),
  followupDraft: vi.fn<(k: FollowupKind, appId: number, roundId: number) => Promise<FollowupDraft>>(),
  saveFollowupDraft: vi.fn<(d: FollowupInput) => Promise<FollowupDraft>>(),
  openCompose: vi.fn<(d: FollowupInput, c: MailClient) => Promise<void>>(() => Promise.resolve()),
  logFollowup: vi.fn<(d: FollowupInput, s: 'sent' | 'skipped') => Promise<void>>(() => Promise.resolve()),
  gmailAccount: vi.fn<() => Promise<string>>(),
};
vi.mock('../lib/api', () => ({ api }));

const { default: Interviews } = await import('./Interviews.svelte');
const { mailClient } = await import('../lib/stores/mailClient');

async function followUps(user: ReturnType<typeof userEvent.setup>): Promise<HTMLElement> {
  render(Interviews);
  await user.click(await screen.findByRole('tab', { name: /^Follow-ups/ }));
  return screen.getByRole('tabpanel', { name: /^Follow-ups/ });
}

async function openAcme(user: ReturnType<typeof userEvent.setup>): Promise<HTMLElement> {
  const panel = await followUps(user);
  const acme = await within(panel).findByRole('article', { name: 'Follow-up: Acme' });
  await user.click(within(acme).getByRole('button', { name: 'Write' }));
  await within(acme).findByRole('textbox', { name: 'Message' });
  return acme;
}

async function openAll(user: ReturnType<typeof userEvent.setup>): Promise<HTMLElement> {
  const panel = screen.getByRole('tabpanel', { name: /^Follow-ups/ });
  await user.click(await within(panel).findByRole('button', { name: 'Open all due (2)' }));
  return screen.getByRole('alertdialog', { name: 'Open all due follow-ups?' });
}

async function says(el: HTMLElement, text: string): Promise<void> {
  await vi.waitFor(() => expect(el).toHaveTextContent(text));
}

beforeEach(() => {
  vi.clearAllMocks();
  mailClient.set('gmail');
  api.followupsDue.mockResolvedValue([nudge, thanks]);
  api.followupDraft.mockImplementation((_k, appId) => Promise.resolve(draftFor(appId === 2 ? thanks : nudge)));
  api.saveFollowupDraft.mockImplementation((d) => Promise.resolve({ ...d, edited: false, problems: [], warnings: [] }));
  api.gmailAccount.mockResolvedValue('ada.work@gmail.com');
});

describe('R107 the open button names the Gmail account', () => {
  it('R107: the open button names the account the draft opens in', async () => {
    const user = userEvent.setup();
    const acme = await openAcme(user);
    await user.click(await within(acme).findByRole('button', { name: 'Open in Gmail as ada.work@gmail.com' }));
    expect(api.openCompose).toHaveBeenCalledWith(expect.objectContaining({ appId: 1 }), 'gmail');
  });

  it("R107: Open all due's confirmation names it too", async () => {
    const user = userEvent.setup();
    await followUps(user);
    await says(await openAll(user), '2 compose windows will open in Gmail as ada.work@gmail.com.');
  });

  it('R107: with no account both read as before', async () => {
    const user = userEvent.setup();
    api.gmailAccount.mockResolvedValue('');
    const acme = await openAcme(user);
    await vi.waitFor(() => expect(api.gmailAccount).toHaveBeenCalled());
    expect(await within(acme).findByRole('button', { name: 'Open in Gmail' })).toBeInTheDocument();
    await says(await openAll(user), '2 compose windows will open in Gmail.');
  });

  it('R107: an account that cannot be read is no account', async () => {
    const user = userEvent.setup();
    api.gmailAccount.mockRejectedValue('LeGaJ could not read its settings.');
    const acme = await openAcme(user);
    await vi.waitFor(() => expect(api.gmailAccount).toHaveBeenCalled());
    expect(await within(acme).findByRole('button', { name: 'Open in Gmail' })).toBeInTheDocument();
    await says(await openAll(user), '2 compose windows will open in Gmail.');
  });

  it('R107: other mail clients ignore it', async () => {
    const user = userEvent.setup();
    mailClient.set('outlook');
    const acme = await openAcme(user);
    await vi.waitFor(() => expect(api.gmailAccount).toHaveBeenCalled());
    expect(await within(acme).findByRole('button', { name: 'Open in Outlook.com' })).toBeInTheDocument();
    await says(await openAll(user), '2 compose windows will open in Outlook.com.');
  });

  it('R107: the label follows a change to the setting or the profile', async () => {
    const user = userEvent.setup();
    const acme = await openAcme(user);
    expect(await within(acme).findByRole('button', { name: 'Open in Gmail as ada.work@gmail.com' })).toBeInTheDocument();

    api.gmailAccount.mockResolvedValue('ada@gmail.com');
    changed('settings');
    expect(await within(acme).findByRole('button', { name: 'Open in Gmail as ada@gmail.com' })).toBeInTheDocument();

    api.gmailAccount.mockResolvedValue('');
    changed('profile');
    expect(await within(acme).findByRole('button', { name: 'Open in Gmail' })).toBeInTheDocument();

    // A change to anything else doesn't ask again.
    const calls = api.gmailAccount.mock.calls.length;
    changed('followup');
    await new Promise((r) => setTimeout(r, 250));
    expect(api.gmailAccount).toHaveBeenCalledTimes(calls);
  });
});
