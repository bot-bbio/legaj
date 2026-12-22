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
};
vi.mock('../../lib/api', () => ({ api }));

const { default: JobInterviews } = await import('./Interviews.svelte');
const { mailClient } = await import('../../lib/stores/mailClient');

describe("R73 the job page's follow-ups", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mailClient.set('gmail');
    api.followupsDue.mockResolvedValue([otherJob, nudge]);
    api.followupDraft.mockImplementation((kind, appId, roundId) =>
      Promise.resolve({ kind, appId, roundId, to: '', subject: 'Following up', body: 'Hello', problems: [], warnings: [] }),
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
