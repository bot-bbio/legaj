import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { DueView, FollowupDraft, FollowupInput, FollowupKind, MailClient } from '../lib/api';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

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

const drafted = (kind: string, roundId: number, body: string, edited = false): FollowupDraft => ({
  kind,
  appId: 1,
  roundId,
  to: '',
  subject: `${kind} subject`,
  body,
  due: { kind: 'applied_nudge', roundId: 0 },
  model: '',
  edited,
  problems: [],
  warnings: [],
});

const api = {
  followupsDue: vi.fn<() => Promise<DueView[]>>(() => Promise.resolve([])),
  followupDraft: vi.fn<(k: FollowupKind, appId: number, roundId: number) => Promise<FollowupDraft>>(),
  saveFollowupDraft: vi.fn<(d: FollowupInput) => Promise<FollowupDraft>>(),
  switchFollowup: vi.fn<(d: FollowupInput, k: FollowupKind) => Promise<FollowupDraft>>(),
  openCompose: vi.fn<(d: FollowupInput, c: MailClient) => Promise<void>>(() => Promise.resolve()),
  logFollowup: vi.fn<(d: FollowupInput, s: 'sent' | 'skipped') => Promise<void>>(() => Promise.resolve()),
};
vi.mock('../lib/api', () => ({ api }));

const { default: FollowUpComposer } = await import('./FollowUpComposer.svelte');
const { FollowupSession } = await import('../lib/followups.svelte');

async function openDraft(): Promise<{ item: HTMLElement; body: HTMLElement; kind: HTMLElement }> {
  render(FollowUpComposer, { session: new FollowupSession(), due: nudge, open: true });
  const item = await screen.findByRole('article', { name: 'Follow-up: Acme' });
  const body = await within(item).findByRole('textbox', { name: 'Message' });
  return { item, body, kind: within(item).getByRole('combobox', { name: 'Kind' }) };
}

describe('R84 the kind picker', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.followupDraft.mockImplementation((kind, _app, roundId) => Promise.resolve(drafted(kind, roundId, 'Template words.')));
    api.saveFollowupDraft.mockImplementation((d) => Promise.resolve({ ...d, edited: false, problems: [], warnings: [] }));
    api.switchFollowup.mockImplementation((d, kind) => Promise.resolve(drafted(kind, d.roundId, `The ${kind} template.`)));
  });

  it('R84: switching an edited draft asks first; Cancel keeps it', async () => {
    const user = userEvent.setup();
    const { item, body, kind } = await openDraft();
    expect(within(kind).getAllByRole('option').map((o) => o.textContent)).toEqual([
      'Applied nudge',
      'Thank-you',
      'Check-in',
      'Custom',
    ]);
    expect(kind).toHaveValue('applied_nudge');
    await user.clear(body);
    await user.type(body, 'My own words.');

    await user.selectOptions(kind, 'check_in');
    const ask = within(item).getByRole('group', { name: 'Replace your draft?' });
    expect(ask).toHaveTextContent('Replace your draft?');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await user.click(within(ask).getByRole('button', { name: 'Cancel' }));
    expect(within(item).queryByRole('group', { name: 'Replace your draft?' })).not.toBeInTheDocument();
    expect(body).toHaveValue('My own words.');
    expect(kind).toHaveValue('applied_nudge');
    expect(api.switchFollowup).not.toHaveBeenCalled();

    await user.selectOptions(kind, 'check_in');
    await user.click(within(within(item).getByRole('group', { name: 'Replace your draft?' })).getByRole('button', { name: 'Replace' }));
    expect(api.switchFollowup).toHaveBeenCalledWith(
      expect.objectContaining({ kind: 'applied_nudge', appId: 1, body: 'My own words.' }),
      'check_in',
    );
    expect(await within(item).findByDisplayValue('The check_in template.')).toBe(within(item).getByRole('textbox', { name: 'Message' }));
    expect(within(item).getByRole('combobox', { name: 'Kind' })).toHaveValue('check_in');
    expect(within(item).queryByRole('group', { name: 'Replace your draft?' })).not.toBeInTheDocument();
  });

  it("R84: switching an unedited draft doesn't ask", async () => {
    const user = userEvent.setup();
    const { item, kind } = await openDraft();
    await user.selectOptions(kind, 'custom');
    expect(within(item).queryByRole('group', { name: 'Replace your draft?' })).not.toBeInTheDocument();
    expect(api.switchFollowup).toHaveBeenCalledWith(expect.objectContaining({ kind: 'applied_nudge', body: 'Template words.' }), 'custom');
    expect(await within(item).findByDisplayValue('The custom template.')).toBeInTheDocument();
    expect(kind).toHaveValue('custom');

    // The switched text is what the backend returned: still not edited.
    await user.selectOptions(kind, 'thank_you');
    expect(within(item).queryByRole('group', { name: 'Replace your draft?' })).not.toBeInTheDocument();
    expect(api.switchFollowup).toHaveBeenLastCalledWith(expect.objectContaining({ kind: 'custom' }), 'thank_you');
    expect(await within(item).findByDisplayValue('The thank_you template.')).toBeInTheDocument();
  });

  it('R84: a stored edited draft asks before switching', async () => {
    const user = userEvent.setup();
    api.followupDraft.mockResolvedValue(drafted('applied_nudge', 0, 'Words from another day.', true));
    const { item, body, kind } = await openDraft();
    await user.selectOptions(kind, 'thank_you');
    const ask = within(item).getByRole('group', { name: 'Replace your draft?' });
    expect(api.switchFollowup).not.toHaveBeenCalled();
    await user.click(within(ask).getByRole('button', { name: 'Cancel' }));
    expect(body).toHaveValue('Words from another day.');
    expect(kind).toHaveValue('applied_nudge');
    expect(api.switchFollowup).not.toHaveBeenCalled();
  });

  it('R84: a switch error shows in the composer', async () => {
    const user = userEvent.setup();
    api.switchFollowup.mockRejectedValue('This job already has a draft of that kind. Send, skip or edit that one instead.');
    const { item, body, kind } = await openDraft();
    await user.selectOptions(kind, 'custom');
    expect(await within(item).findByRole('alert')).toHaveTextContent(
      'This job already has a draft of that kind. Send, skip or edit that one instead.',
    );
    expect(body).toHaveValue('Template words.');
    expect(kind).toHaveValue('applied_nudge');
    expect(within(item).getByRole('textbox', { name: 'Subject' })).toHaveValue('applied_nudge subject');
  });

  it('R84: a switch waits for the edit being saved', async () => {
    const user = userEvent.setup();
    let saved = (): void => {};
    api.saveFollowupDraft.mockImplementation(
      (d) =>
        new Promise((resolve) => {
          saved = () => resolve({ ...d, edited: false, problems: [], warnings: [] });
        }),
    );
    const { item, kind } = await openDraft();
    // The recipient isn't the draft's text, so the switch doesn't ask; leaving
    // the field saves it first.
    await user.type(within(item).getByRole('textbox', { name: /^To/ }), 'grace@example.com');
    await user.selectOptions(kind, 'custom');
    expect(api.saveFollowupDraft).toHaveBeenCalledWith(expect.objectContaining({ to: 'grace@example.com' }));
    expect(api.switchFollowup).not.toHaveBeenCalled();
    saved();
    expect(await within(item).findByDisplayValue('The custom template.')).toBeInTheDocument();
    expect(api.switchFollowup).toHaveBeenCalledWith(expect.objectContaining({ to: 'grace@example.com' }), 'custom');
  });
});
