import { cleanup, render, screen, within } from '@testing-library/svelte';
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
  guideFollowup: vi.fn<(d: FollowupInput, direction: string) => Promise<FollowupDraft>>(),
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

describe('R84 logging', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.saveFollowupDraft.mockImplementation((d) => Promise.resolve({ ...d, edited: false, problems: [], warnings: [] }));
  });

  it('R84: a logged follow-up that falls due again opens fresh', async () => {
    const user = userEvent.setup();
    const checkIn: DueView = { ...nudge, kind: 'check_in', roundId: 3 };
    let loads = 0;
    api.followupDraft.mockImplementation(() =>
      Promise.resolve(drafted('check_in', 3, ++loads === 1 ? 'Template words.' : 'A fresh check-in.')),
    );
    const session = new FollowupSession();
    render(FollowUpComposer, { session, due: checkIn, open: true });
    let item = await screen.findByRole('article', { name: 'Check-in: Acme' });
    const body = await within(item).findByRole('textbox', { name: 'Message' });
    await user.clear(body);
    await user.type(body, 'Any news?');
    await user.click(within(item).getByRole('button', { name: 'Skip' }));
    await vi.waitFor(() =>
      expect(api.logFollowup).toHaveBeenCalledWith(expect.objectContaining({ body: 'Any news?' }), 'skipped'),
    );
    await vi.waitFor(() => expect(api.followupsDue).toHaveBeenCalled());
    cleanup();

    // A new quiet spell: the same check-in is due again, on the same screen.
    render(FollowUpComposer, { session, due: checkIn });
    item = await screen.findByRole('article', { name: 'Check-in: Acme' });
    expect(within(item).queryByRole('textbox', { name: 'Message' })).not.toBeInTheDocument();
    await user.click(within(item).getByRole('button', { name: 'Write' }));
    expect(await within(item).findByRole('textbox', { name: 'Message' })).toHaveValue('A fresh check-in.');
    expect(api.followupDraft).toHaveBeenCalledTimes(2);
  });

  it('R84: Sent waits for the save in flight', async () => {
    const user = userEvent.setup();
    api.followupDraft.mockImplementation((kind, _app, roundId) => Promise.resolve(drafted(kind, roundId, 'Template words.')));
    const { item, body } = await openDraft();
    await user.click(within(item).getByRole('button', { name: /^Open in/ }));
    const asked = await within(item).findByRole('group', { name: 'Sent?' });
    let saved = (): void => {};
    api.saveFollowupDraft.mockImplementation(
      (d) =>
        new Promise((resolve) => {
          saved = () => resolve({ ...d, edited: false, problems: [], warnings: [] });
        }),
    );
    // Pressing Sent leaves the Message field, which saves it. Bindings run
    // concurrently, so a save landing after the log would store the sent
    // draft again (G2-4).
    await user.type(body, ' P.S.');
    await user.click(within(asked).getByRole('button', { name: 'Sent' }));
    expect(api.saveFollowupDraft).toHaveBeenCalledWith(expect.objectContaining({ body: 'Template words. P.S.' }));
    expect(api.logFollowup).not.toHaveBeenCalled();
    // The log is under way meanwhile: a second answer can't log it twice.
    for (const name of ['Sent', 'Not yet', 'Skip it']) expect(within(asked).getByRole('button', { name })).toBeDisabled();
    saved();
    await vi.waitFor(() =>
      expect(api.logFollowup).toHaveBeenCalledWith(expect.objectContaining({ body: 'Template words. P.S.' }), 'sent'),
    );
    expect(api.logFollowup).toHaveBeenCalledTimes(1);
  });
});

describe('R87 Guide it', () => {
  const HINT = 'Say what the email is about.';
  const NO_KEY = 'Add your Gemini API key in Settings first.';

  /** Gemini's rewrite of `d`, written by `model`. */
  const rewritten = (d: FollowupInput, subject: string, body: string, model: string): FollowupDraft => ({
    ...d,
    subject,
    body,
    model,
    edited: false,
    problems: [],
    warnings: [],
  });

  beforeEach(() => {
    vi.clearAllMocks();
    api.followupDraft.mockImplementation((kind, _app, roundId) => Promise.resolve(drafted(kind, roundId, 'Template words.')));
    api.saveFollowupDraft.mockImplementation((d) => Promise.resolve({ ...d, edited: false, problems: [], warnings: [] }));
    api.switchFollowup.mockImplementation((d, kind) => Promise.resolve(drafted(kind, d.roundId, `The ${kind} template.`)));
    api.guideFollowup.mockImplementation((d, direction) =>
      Promise.resolve(rewritten(d, 'Rewritten subject', `${d.body} (${direction})`, 'model-a')),
    );
  });

  async function openGuide(due: DueView = nudge): Promise<{ item: HTMLElement; guide: HTMLElement }> {
    render(FollowUpComposer, { session: new FollowupSession(), due, open: true });
    const item = await screen.findByRole('article');
    await within(item).findByRole('textbox', { name: 'Message' });
    return { item, guide: within(item).getByRole('group', { name: 'Guide it' }) };
  }

  const buttons = (guide: HTMLElement): (string | null)[] => within(guide).getAllByRole('button').map((b) => b.textContent);
  const message = (item: HTMLElement): HTMLElement => within(item).getByRole('textbox', { name: 'Message' });
  const subject = (item: HTMLElement): HTMLElement => within(item).getByRole('textbox', { name: 'Subject' });
  const to = (item: HTMLElement): HTMLElement => within(item).getByRole('textbox', { name: /^To/ });
  const field = (guide: HTMLElement): HTMLElement => within(guide).getByRole('textbox', { name: 'Your direction' });
  const undo = (guide: HTMLElement): HTMLElement | null => within(guide).queryByRole('button', { name: 'Undo' });

  it('R87: each kind shows its chips (custom none)', async () => {
    const want: [FollowupKind, number, string[]][] = [
      ['applied_nudge', 0, ['Keep it short', 'Restate my interest', 'Ask about next steps']],
      ['thank_you', 2, ['Keep it to two lines', 'Warmer', 'More formal']],
      ['check_in', 0, ['Ask about the timeline', 'Keep it short', 'Restate my interest']],
      ['custom', 0, []],
    ];
    for (const [kind, roundId, chips] of want) {
      const { guide } = await openGuide({ ...nudge, kind, roundId });
      expect(within(guide).getByText('Guide it')).toBeVisible();
      expect(buttons(guide), kind).toEqual([...chips, 'Rewrite']);
      const direction = field(guide);
      expect(direction).toHaveAttribute('type', 'text');
      expect(direction).toHaveAttribute('autocomplete', 'off');
      if (kind === 'custom') {
        expect(within(guide).getByText(HINT)).toBeVisible();
        expect(direction).toHaveAccessibleDescription(HINT);
      } else {
        expect(within(guide).queryByText(HINT), kind).not.toBeInTheDocument();
        expect(direction).not.toHaveAccessibleDescription();
      }
      cleanup();
    }
  });

  it('R87: the direction stops at 80 characters', async () => {
    const user = userEvent.setup();
    const { guide } = await openGuide();
    const typed = '0123456789'.repeat(9).slice(0, 85);
    await user.type(field(guide), typed);
    expect(field(guide)).toHaveValue(typed.slice(0, 80));
    await user.click(within(guide).getByRole('button', { name: 'Rewrite' }));
    expect(api.guideFollowup).toHaveBeenCalledWith(expect.anything(), typed.slice(0, 80));
  });

  it('R87: Undo restores the draft once', async () => {
    const user = userEvent.setup();
    api.guideFollowup
      .mockImplementationOnce((d) => Promise.resolve(rewritten(d, 'Rewrite one', 'First rewrite.', 'model-a')))
      .mockImplementationOnce((d) => Promise.resolve(rewritten(d, 'Rewrite two', 'Second rewrite.', 'model-b')))
      .mockImplementationOnce((d) => Promise.resolve(rewritten(d, 'Rewrite three', 'Third rewrite.', 'model-c')));
    const { item, guide } = await openGuide();
    expect(undo(guide)).not.toBeInTheDocument();
    expect(within(guide).queryByText(/^Rewritten by/)).not.toBeInTheDocument();

    // One rewrite, undone: the template and its empty model come back.
    await user.click(within(guide).getByRole('button', { name: 'Keep it short' }));
    expect(await within(item).findByDisplayValue('First rewrite.')).toBe(message(item));
    expect(subject(item)).toHaveValue('Rewrite one');
    expect(within(guide).getByText('Rewritten by model-a.')).toBeVisible();
    expect(api.saveFollowupDraft).not.toHaveBeenCalled();
    await user.click(within(guide).getByRole('button', { name: 'Undo' }));
    expect(api.saveFollowupDraft).toHaveBeenCalledTimes(1);
    expect(api.saveFollowupDraft).toHaveBeenCalledWith(
      expect.objectContaining({ kind: 'applied_nudge', subject: 'applied_nudge subject', body: 'Template words.', model: '' }),
    );
    expect(await within(item).findByDisplayValue('Template words.')).toBe(message(item));
    expect(subject(item)).toHaveValue('applied_nudge subject');
    expect(undo(guide)).not.toBeInTheDocument();
    expect(within(guide).queryByText(/^Rewritten by/)).not.toBeInTheDocument();

    // Two rewrites: Undo restores the text, and the model, from before the second.
    await user.click(within(guide).getByRole('button', { name: 'Keep it short' }));
    await within(item).findByDisplayValue('Second rewrite.');
    await user.click(within(guide).getByRole('button', { name: 'Restate my interest' }));
    expect(api.guideFollowup).toHaveBeenLastCalledWith(
      expect.objectContaining({ subject: 'Rewrite two', body: 'Second rewrite.', model: 'model-b' }),
      'Restate my interest',
    );
    await within(item).findByDisplayValue('Third rewrite.');
    expect(within(guide).getByText('Rewritten by model-c.')).toBeVisible();
    await user.click(within(guide).getByRole('button', { name: 'Undo' }));
    expect(api.saveFollowupDraft).toHaveBeenLastCalledWith(
      expect.objectContaining({ subject: 'Rewrite two', body: 'Second rewrite.', model: 'model-b' }),
    );
    expect(await within(item).findByDisplayValue('Second rewrite.')).toBe(message(item));
    expect(within(guide).getByText('Rewritten by model-b.')).toBeVisible();
    expect(undo(guide)).not.toBeInTheDocument();
  });

  it('R87: a failure keeps the draft and shows the message', async () => {
    const user = userEvent.setup();
    api.guideFollowup.mockRejectedValueOnce(NO_KEY);
    const { item, guide } = await openGuide();
    await user.click(within(guide).getByRole('button', { name: 'Keep it short' }));
    expect(await within(item).findByRole('alert')).toHaveTextContent(NO_KEY);
    expect(message(item)).toHaveValue('Template words.');
    expect(subject(item)).toHaveValue('applied_nudge subject');
    expect(undo(guide)).not.toBeInTheDocument();
    expect(within(guide).queryByText(/^Rewritten by/)).not.toBeInTheDocument();
    expect(within(guide).getByRole('button', { name: 'Keep it short' })).toBeEnabled();

    // After a rewrite, a failed one keeps both the draft and its Undo.
    await user.click(within(guide).getByRole('button', { name: 'Keep it short' }));
    await within(item).findByDisplayValue('Template words. (Keep it short)');
    expect(within(item).queryByRole('alert')).not.toBeInTheDocument();
    api.guideFollowup.mockRejectedValueOnce(NO_KEY);
    await user.click(within(guide).getByRole('button', { name: 'Restate my interest' }));
    expect(await within(item).findByRole('alert')).toHaveTextContent(NO_KEY);
    expect(message(item)).toHaveValue('Template words. (Keep it short)');
    await user.click(within(guide).getByRole('button', { name: 'Undo' }));
    expect(await within(item).findByDisplayValue('Template words.')).toBe(message(item));
  });

  it('R87: a chip sends the draft as shown, unsaved edits included', async () => {
    const user = userEvent.setup();
    const { item, guide } = await openGuide();
    await user.clear(message(item));
    await user.type(message(item), 'My own words.');
    await user.click(within(guide).getByRole('button', { name: 'Ask about next steps' }));
    expect(api.guideFollowup).toHaveBeenCalledTimes(1);
    expect(api.guideFollowup).toHaveBeenCalledWith(
      expect.objectContaining({ kind: 'applied_nudge', appId: 1, subject: 'applied_nudge subject', body: 'My own words.' }),
      'Ask about next steps',
    );
    expect(await within(item).findByDisplayValue('My own words. (Ask about next steps)')).toBe(message(item));
  });

  it('R87: Rewrite sends the trimmed direction and is disabled while blank', async () => {
    const user = userEvent.setup();
    const { guide } = await openGuide();
    const rewrite = within(guide).getByRole('button', { name: 'Rewrite' });
    expect(rewrite).toBeDisabled();
    await user.type(field(guide), '   ');
    expect(rewrite).toBeDisabled();
    await user.type(field(guide), '{Enter}');
    expect(api.guideFollowup).not.toHaveBeenCalled();

    await user.type(field(guide), ' Mention my portfolio  ');
    expect(rewrite).toBeEnabled();
    await user.click(rewrite);
    expect(api.guideFollowup).toHaveBeenCalledWith(expect.anything(), 'Mention my portfolio');
    // The field stays filled, so the same direction can be sent again, with Enter too.
    expect(await within(guide).findByRole('button', { name: 'Undo' })).toBeEnabled();
    expect(field(guide)).toHaveValue('    Mention my portfolio  ');
    await user.type(field(guide), '{Enter}');
    expect(api.guideFollowup).toHaveBeenCalledTimes(2);
    expect(api.guideFollowup).toHaveBeenLastCalledWith(expect.anything(), 'Mention my portfolio');
  });

  it('R87: a rewrite waits for the save in flight', async () => {
    const user = userEvent.setup();
    let saved = (): void => {};
    api.saveFollowupDraft.mockImplementation(
      (d) =>
        new Promise((resolve) => {
          saved = () => resolve({ ...d, edited: false, problems: [], warnings: [] });
        }),
    );
    const { item, guide } = await openGuide();
    // Leaving the recipient's field saves it; the chip's click is what leaves it.
    await user.type(within(item).getByRole('textbox', { name: /^To/ }), 'grace@example.com');
    await user.click(within(guide).getByRole('button', { name: 'Keep it short' }));
    expect(api.saveFollowupDraft).toHaveBeenCalledWith(expect.objectContaining({ to: 'grace@example.com' }));
    expect(api.guideFollowup).not.toHaveBeenCalled();
    saved();
    expect(await within(item).findByDisplayValue('Template words. (Keep it short)')).toBe(message(item));
    expect(api.guideFollowup).toHaveBeenCalledWith(expect.objectContaining({ to: 'grace@example.com' }), 'Keep it short');
  });

  it('R87: while rewriting, the chips, Rewrite and Kind are disabled and the text is read-only', async () => {
    const user = userEvent.setup();
    let done = (): void => {};
    let fail = (): void => {};
    api.guideFollowup.mockImplementation(
      (d, direction) =>
        new Promise((resolve, reject) => {
          done = () => resolve(rewritten(d, 'Rewritten subject', `Rewritten for ${direction}.`, 'model-a'));
          fail = () => reject(NO_KEY);
        }),
    );
    const { item, guide } = await openGuide();
    await user.type(field(guide), 'Mention my portfolio');
    expect(within(guide).queryByRole('status')).not.toBeInTheDocument();
    for (const f of [to(item), subject(item), message(item)]) expect(f).not.toHaveAttribute('readonly');
    await user.click(within(guide).getByRole('button', { name: 'Restate my interest' }));
    expect(within(guide).getByRole('status')).toHaveTextContent('Rewriting…');
    for (const b of within(guide).getAllByRole('button')) expect(b, b.textContent ?? '').toBeDisabled();
    expect(within(item).getByRole('combobox', { name: 'Kind' })).toBeDisabled();
    // To, Subject and Message are read-only, not disabled: focus and
    // selection stay, and nothing typed now is lost to the rewrite, which
    // replaces the whole draft (G-I4, G2-3).
    for (const f of [to(item), subject(item), message(item)]) {
      expect(f).toHaveAttribute('readonly');
      expect(f).toBeEnabled();
    }
    await user.type(message(item), ' typed meanwhile');
    expect(message(item)).toHaveValue('Template words.');
    await user.type(to(item), 'grace@example.com');
    expect(to(item)).toHaveValue('');

    done();
    expect(await within(item).findByDisplayValue('Rewritten for Restate my interest.')).toBe(message(item));
    expect(within(guide).queryByRole('status')).not.toBeInTheDocument();
    for (const b of within(guide).getAllByRole('button')) expect(b, b.textContent ?? '').toBeEnabled();
    expect(within(item).getByRole('combobox', { name: 'Kind' })).toBeEnabled();
    for (const f of [to(item), subject(item), message(item)]) expect(f).not.toHaveAttribute('readonly');

    // A failed rewrite gives the text back too.
    await user.click(within(guide).getByRole('button', { name: 'Keep it short' }));
    expect(message(item)).toHaveAttribute('readonly');
    expect(to(item)).toHaveAttribute('readonly');
    fail();
    expect(await within(item).findByRole('alert')).toHaveTextContent(NO_KEY);
    for (const f of [to(item), subject(item), message(item)]) expect(f).not.toHaveAttribute('readonly');
  });

  it('R87: while Undo saves, To, Subject and Message are read-only', async () => {
    const user = userEvent.setup();
    const { item, guide } = await openGuide();
    await user.click(within(guide).getByRole('button', { name: 'Keep it short' }));
    await within(item).findByDisplayValue('Template words. (Keep it short)');
    let saved = (): void => {};
    api.saveFollowupDraft.mockImplementationOnce(
      (d) =>
        new Promise((resolve) => {
          saved = () => resolve({ ...d, edited: false, problems: [], warnings: [] });
        }),
    );
    for (const f of [to(item), subject(item), message(item)]) expect(f).not.toHaveAttribute('readonly');
    await user.click(within(guide).getByRole('button', { name: 'Undo' }));
    expect(api.saveFollowupDraft).toHaveBeenCalledTimes(1);
    // Undo's save stores the draft as it was before the rewrite, so anything
    // typed meanwhile would be lost to it (G2-3).
    for (const f of [to(item), subject(item), message(item)]) {
      expect(f).toHaveAttribute('readonly');
      expect(f).toBeEnabled();
    }
    await user.type(to(item), 'grace@example.com');
    expect(to(item)).toHaveValue('');
    await user.type(message(item), ' typed meanwhile');
    expect(message(item)).toHaveValue('Template words. (Keep it short)');

    saved();
    expect(await within(item).findByDisplayValue('Template words.')).toBe(message(item));
    for (const f of [to(item), subject(item), message(item)]) expect(f).not.toHaveAttribute('readonly');
  });

  it('R84: a stored edited draft still asks after a rewrite and Undo', async () => {
    const user = userEvent.setup();
    api.followupDraft.mockResolvedValue(drafted('applied_nudge', 0, 'Words from another day.', true));
    const { item, guide } = await openGuide();
    await user.click(within(guide).getByRole('button', { name: 'Keep it short' }));
    await within(item).findByDisplayValue('Words from another day. (Keep it short)');
    await user.click(within(guide).getByRole('button', { name: 'Undo' }));
    expect(await within(item).findByDisplayValue('Words from another day.')).toBe(message(item));
    expect(undo(guide)).not.toBeInTheDocument();

    await user.selectOptions(within(item).getByRole('combobox', { name: 'Kind' }), 'check_in');
    expect(within(item).getByRole('group', { name: 'Replace your draft?' })).toBeInTheDocument();
    expect(api.switchFollowup).not.toHaveBeenCalled();
  });

  it('R87: switching after a rewrite asks first', async () => {
    const user = userEvent.setup();
    const { item, guide } = await openGuide();
    await user.click(within(guide).getByRole('button', { name: 'Keep it short' }));
    await within(item).findByDisplayValue('Template words. (Keep it short)');
    const kind = within(item).getByRole('combobox', { name: 'Kind' });
    await user.selectOptions(kind, 'check_in');
    const ask = within(item).getByRole('group', { name: 'Replace your draft?' });
    expect(api.switchFollowup).not.toHaveBeenCalled();
    await user.click(within(ask).getByRole('button', { name: 'Replace' }));
    expect(api.switchFollowup).toHaveBeenCalledWith(
      expect.objectContaining({ body: 'Template words. (Keep it short)', model: 'model-a' }),
      'check_in',
    );
    // The template replaced Gemini's text: there's nothing to undo, and no model wrote it.
    expect(await within(item).findByDisplayValue('The check_in template.')).toBe(message(item));
    expect(undo(guide)).not.toBeInTheDocument();
    expect(within(guide).queryByText(/^Rewritten by/)).not.toBeInTheDocument();
  });

  it('R87: editing after a rewrite hides Undo', async () => {
    const user = userEvent.setup();
    const { item, guide } = await openGuide();
    await user.click(within(guide).getByRole('button', { name: 'Keep it short' }));
    await within(item).findByDisplayValue('Template words. (Keep it short)');
    expect(undo(guide)).toBeInTheDocument();
    await user.type(message(item), '!');
    expect(undo(guide)).not.toBeInTheDocument();
    expect(message(item)).toHaveValue('Template words. (Keep it short)!');

    await user.click(within(guide).getByRole('button', { name: 'Restate my interest' }));
    await within(item).findByDisplayValue('Template words. (Keep it short)! (Restate my interest)');
    expect(undo(guide)).toBeInTheDocument();
    await user.type(subject(item), '!');
    expect(undo(guide)).not.toBeInTheDocument();
    expect(subject(item)).toHaveValue('Rewritten subject!');
    // Neither edit was thrown away by a restore.
    expect(api.saveFollowupDraft).not.toHaveBeenCalledWith(expect.objectContaining({ subject: 'applied_nudge subject' }));
  });

  it('R87: the chips follow a kind switch', async () => {
    const user = userEvent.setup();
    const { item, guide } = await openGuide();
    expect(buttons(guide)).toEqual(['Keep it short', 'Restate my interest', 'Ask about next steps', 'Rewrite']);
    const kind = within(item).getByRole('combobox', { name: 'Kind' });
    await user.selectOptions(kind, 'thank_you');
    await within(item).findByDisplayValue('The thank_you template.');
    expect(buttons(guide)).toEqual(['Keep it to two lines', 'Warmer', 'More formal', 'Rewrite']);
    expect(within(guide).queryByText(HINT)).not.toBeInTheDocument();
    await user.selectOptions(kind, 'custom');
    await within(item).findByDisplayValue('The custom template.');
    expect(buttons(guide)).toEqual(['Rewrite']);
    expect(within(guide).getByText(HINT)).toBeVisible();
    await user.type(field(guide), 'Ask to reschedule');
    await user.click(within(guide).getByRole('button', { name: 'Rewrite' }));
    expect(api.guideFollowup).toHaveBeenCalledWith(expect.objectContaining({ kind: 'custom' }), 'Ask to reschedule');
  });

  it('R87: logging after a rewrite forgets Undo', async () => {
    const user = userEvent.setup();
    const { item, guide } = await openGuide();
    await user.click(within(guide).getByRole('button', { name: 'Keep it short' }));
    await within(item).findByDisplayValue('Template words. (Keep it short)');
    expect(undo(guide)).toBeInTheDocument();
    await user.click(within(item).getByRole('button', { name: 'Skip' }));
    expect(api.logFollowup).toHaveBeenCalledWith(expect.objectContaining({ body: 'Template words. (Keep it short)' }), 'skipped');
    await vi.waitFor(() => expect(undo(guide)).not.toBeInTheDocument());
    expect(api.saveFollowupDraft).not.toHaveBeenCalled();
  });

  it("R87: a failed Undo keeps it and shows the error", async () => {
    const user = userEvent.setup();
    const { item, guide } = await openGuide();
    await user.click(within(guide).getByRole('button', { name: 'Keep it short' }));
    await within(item).findByDisplayValue('Template words. (Keep it short)');
    api.saveFollowupDraft.mockRejectedValueOnce('LeGaJ couldn’t save the draft.');
    await user.click(within(guide).getByRole('button', { name: 'Undo' }));
    expect(await within(item).findByRole('alert')).toHaveTextContent('LeGaJ couldn’t save the draft.');
    expect(message(item)).toHaveValue('Template words. (Keep it short)');
    expect(within(guide).getByRole('button', { name: 'Undo' })).toBeEnabled();
    await user.click(within(guide).getByRole('button', { name: 'Undo' }));
    expect(await within(item).findByDisplayValue('Template words.')).toBe(message(item));
    expect(within(item).queryByRole('alert')).not.toBeInTheDocument();
  });
});
