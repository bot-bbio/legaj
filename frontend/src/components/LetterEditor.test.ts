import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { DocumentVersion, Draft, DraftPart } from '../lib/api';

const draft = (): Draft => ({
  rev: 1,
  salutation: 'Dear Hiring Team,',
  opening: 'I am applying to Acme.',
  body: ['At Babbage & Co I wrote the first algorithm.', 'I would bring the same care to Acme.'],
  closing: 'I would welcome a conversation.',
  signOff: 'Sincerely,',
  tooLong: false,
});

const api = {
  getDraft: vi.fn<(id: number) => Promise<Draft>>(),
  saveDraft: vi.fn<(id: number, d: Draft) => Promise<Draft>>((_id, d) => Promise.resolve(d)),
  regenerateParagraph: vi.fn<(id: number, p: DraftPart, i: number) => Promise<Draft>>(),
  approveLetter: vi.fn<(id: number) => Promise<DocumentVersion>>(),
};
vi.mock('../lib/api', () => ({ api }));

const { default: LetterEditor } = await import('./LetterEditor.svelte');

function lastSaved(): Draft {
  const c = api.saveDraft.mock.calls.at(-1);
  if (!c) throw new Error('saveDraft not called');
  return c[1];
}

describe('R22 letter review editor', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.getDraft.mockResolvedValue(draft());
    api.approveLetter.mockResolvedValue({ documentId: 1, appId: 5, version: 1, path: 'documents/5_Acme/Acme_Cover_Letter_v1.pdf' });
  });

  it('R91: the editor shows no why chooser', async () => {
    render(LetterEditor, { appId: 5 });
    const letter = await screen.findByRole('region', { name: /cover letter review/i });
    await within(letter).findByDisplayValue('I am applying to Acme.');
    expect(within(letter).queryByRole('radiogroup')).not.toBeInTheDocument();
    expect(within(letter).queryByRole('radio')).not.toBeInTheDocument();
    expect(within(letter).queryByText(/why this company/i)).not.toBeInTheDocument();
    // V1's four paragraphs, each with its own Regenerate.
    for (const name of ['Opening', 'Body paragraph 1', 'Body paragraph 2', 'Closing']) {
      expect(within(letter).getByLabelText(name)).toBeInTheDocument();
    }
    const regenerate = within(letter).getAllByRole('button', { name: /^regenerate/i }).map((b) => b.textContent?.trim());
    expect(regenerate).toEqual(['Regenerate opening', 'Regenerate body paragraph 1', 'Regenerate body paragraph 2', 'Regenerate closing']);
  });

  it("a letter that doesn't fit one page says so, and each save brings the backend's answer (R72, G3-S1B-1)", async () => {
    api.getDraft.mockResolvedValue({ ...draft(), tooLong: true });
    api.saveDraft.mockImplementation((_id, d) => Promise.resolve({ ...d, tooLong: d.closing.length > 40 }));
    const user = userEvent.setup();
    render(LetterEditor, { appId: 5 });
    const note = await screen.findByRole('status');
    expect(note).toHaveTextContent('This letter doesn’t fit on one page. Shorten it before you approve it.');

    const closing = screen.getByDisplayValue('I would welcome a conversation.');
    await user.clear(closing);
    await user.type(closing, 'Thanks.');
    await user.tab();
    await vi.waitFor(() => expect(screen.queryByRole('status')).not.toBeInTheDocument());

    await user.type(screen.getByDisplayValue('Thanks.'), ' I would very much welcome a conversation soon.');
    await user.tab();
    expect(await screen.findByRole('status')).toHaveTextContent('doesn’t fit on one page');
  });

  it('regenerating a paragraph replaces only that paragraph on screen', async () => {
    const regenerated = { ...draft(), body: ['A fresh body paragraph about Acme.', 'I would bring the same care to Acme.'] };
    api.regenerateParagraph.mockResolvedValue(regenerated);
    render(LetterEditor, { appId: 5 });
    await screen.findByDisplayValue('I am applying to Acme.');
    await userEvent.click(screen.getByRole('button', { name: /regenerate body paragraph 1/i }));
    expect(api.regenerateParagraph).toHaveBeenCalledWith(5, 'body', 0);
    expect(await screen.findByDisplayValue('A fresh body paragraph about Acme.')).toBeInTheDocument();
    expect(screen.getByDisplayValue('I am applying to Acme.')).toBeInTheDocument();
  });

  it('Approve saves edits first, then makes the PDF version', async () => {
    const onapproved = vi.fn();
    render(LetterEditor, { appId: 5, onapproved });
    const opening = await screen.findByDisplayValue('I am applying to Acme.');
    await userEvent.clear(opening);
    await userEvent.type(opening, 'I am excited to apply to Acme.');
    await userEvent.click(screen.getByRole('button', { name: /approve/i }));

    expect(lastSaved().opening).toBe('I am excited to apply to Acme.');
    expect(api.approveLetter).toHaveBeenCalledWith(5);
    const saveOrder = api.saveDraft.mock.invocationCallOrder.at(-1) ?? 0;
    const approveOrder = api.approveLetter.mock.invocationCallOrder[0] ?? 0;
    expect(saveOrder).toBeLessThan(approveOrder);
    expect(await screen.findByText(/saved as version 1/i)).toBeInTheDocument();
    expect(onapproved).toHaveBeenCalledWith(expect.objectContaining({ version: 1 }));
  });

  it('shows the backend reason when approval fails', async () => {
    api.approveLetter.mockRejectedValue('The letter doesn’t fit on one page. Shorten it and try again.');
    render(LetterEditor, { appId: 5 });
    await screen.findByDisplayValue('I am applying to Acme.');
    await userEvent.click(screen.getByRole('button', { name: /approve/i }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/doesn.t fit on one page/);
  });
});
