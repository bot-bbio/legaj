import { render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { LetterPrefsView, LetterTemplate, TemplateDraft, TemplateFlag, TemplateUpload } from '../lib/api';

const builtIn: LetterTemplate = { source: 'builtin', text: 'Dear [Hiring Manager],\n\nI am applying for [Target Role].' };
const own: LetterTemplate = { source: 'own', text: 'Dear [Hiring Manager],\n\nI want the [Target Role] role.\n\nBest,\n[Full Name]' };
/** The letter preferences with nothing saved: R83's answers, the mode and the note (R98). */
const prefs = (extra: Partial<LetterPrefsView> = {}): LetterPrefsView => ({
  count: 2,
  emphasis: [],
  keySkills: [],
  style: 'depth',
  mode: 'loose',
  note: '',
  emphasisGone: false,
  roles: [],
  skills: [],
  ...extra,
});
const fromLetter: TemplateDraft = {
  text: 'Dear [Hiring Manager],\n\nI want to build [Target Company]’s tools.\n\nBest,\n[Full Name]',
  flags: [],
};
// A sentence only the user's own letter has: it must never stay on screen.
const ORIGINAL = 'I saw your posting on LinkedIn and I am Grace Hopper, grace@example.com.';

const api = {
  // Letter style's focus answers (R83), nothing saved yet.
  letterPrefs: vi.fn<() => Promise<LetterPrefsView>>(() => Promise.resolve(prefs())),
  saveLetterMode: vi.fn<(mode: string, note: string) => Promise<LetterPrefsView>>((mode, note) =>
    Promise.resolve(prefs({ mode, note })),
  ),
  saveLetterPrefs: vi.fn(),
  letterTemplate: vi.fn<() => Promise<LetterTemplate>>(),
  builtInLetterTemplate: vi.fn<() => Promise<LetterTemplate>>(() => Promise.resolve(builtIn)),
  checkLetterTemplate: vi.fn<(text: string) => Promise<TemplateFlag[]>>(() => Promise.resolve([])),
  templateFromLetterText: vi.fn<(text: string) => Promise<TemplateDraft>>(() => Promise.resolve(fromLetter)),
  templateFromLetterFile: vi.fn<() => Promise<TemplateUpload>>(),
  saveLetterTemplate: vi.fn<(t: LetterTemplate) => Promise<LetterTemplate>>((t) => Promise.resolve(t)),
};
vi.mock('../lib/api', () => ({ api }));

const { default: LetterStyle } = await import('./LetterStyle.svelte');

beforeEach(() => {
  vi.clearAllMocks();
  api.letterTemplate.mockResolvedValue(builtIn);
});

describe('R71 Letter style', () => {
  it('R83: Letter style asks the focus questions after the template', async () => {
    render(LetterStyle);
    expect(await screen.findByRole('heading', { name: 'Letter focus' })).toBeInTheDocument();
    expect(api.letterPrefs).toHaveBeenCalled();
  });

  it('says which template letters follow now', async () => {
    render(LetterStyle);
    expect(await screen.findByText('LeGaJ’s built-in template')).toBeInTheDocument();
  });

  it('a pasted letter becomes a template to edit and save; nothing of the original stays', async () => {
    const user = userEvent.setup();
    const onsaved = vi.fn();
    render(LetterStyle, { onsaved });
    await user.click(screen.getByRole('button', { name: 'Paste your letter' }));
    await user.type(screen.getByRole('textbox', { name: 'Your letter' }), ORIGINAL);
    await user.click(screen.getByRole('button', { name: 'Make a template' }));
    expect(api.templateFromLetterText).toHaveBeenCalledWith(ORIGINAL);

    const template = await screen.findByRole('textbox', { name: /^Template/ });
    expect(template).toHaveValue(fromLetter.text);
    expect(screen.queryByRole('textbox', { name: 'Your letter' })).not.toBeInTheDocument();
    expect(document.body.textContent).not.toContain('Grace Hopper');

    // [[ types a literal [ (user-event's key syntax).
    await user.type(template, '{Enter}P.S. [[Key Skill 1]');
    await user.click(screen.getByRole('button', { name: 'Save template' }));
    expect(api.saveLetterTemplate).toHaveBeenCalledWith({ source: 'own', text: `${fromLetter.text}\nP.S. [Key Skill 1]` });
    expect(await screen.findByText('Saved. New letters follow this template.')).toBeInTheDocument();
    expect(onsaved).toHaveBeenCalledWith({ source: 'own', text: `${fromLetter.text}\nP.S. [Key Skill 1]` });

    // Pasting again starts empty: the old letter isn't kept for later.
    await user.click(screen.getByRole('button', { name: 'Paste your letter' }));
    expect(screen.getByRole('textbox', { name: 'Your letter' })).toHaveValue('');
    expect(document.body.textContent).not.toContain('Grace Hopper');
  });

  it('an uploaded letter becomes a template; a closed dialog changes nothing', async () => {
    const user = userEvent.setup();
    api.templateFromLetterFile.mockResolvedValueOnce({ cancelled: true, draft: { text: '', flags: [] } });
    render(LetterStyle);
    await user.click(screen.getByRole('button', { name: 'Upload your letter…' }));
    expect(screen.queryByRole('textbox', { name: /^Template/ })).not.toBeInTheDocument();

    api.templateFromLetterFile.mockResolvedValueOnce({ cancelled: false, draft: fromLetter });
    await user.click(screen.getByRole('button', { name: 'Upload your letter…' }));
    expect(await screen.findByRole('textbox', { name: 'Template (from your letter)' })).toHaveValue(fromLetter.text);
  });

  it('the built-in template can be picked and saved as is, without an AI call', async () => {
    const user = userEvent.setup();
    api.letterTemplate.mockResolvedValue({ source: 'own', text: 'Mine.' });
    render(LetterStyle);
    await screen.findByText('your own template');
    await user.click(screen.getByRole('button', { name: 'Use the built-in template' }));
    expect(await screen.findByRole('textbox', { name: 'Template (built in)' })).toHaveValue(builtIn.text);
    await user.click(screen.getByRole('button', { name: 'Save template' }));
    expect(api.saveLetterTemplate).toHaveBeenCalledWith({ source: 'builtin', text: builtIn.text });
    expect(api.templateFromLetterText).not.toHaveBeenCalled();
  });

  it('edits to the built-in template are kept, as your own template', async () => {
    const user = userEvent.setup();
    render(LetterStyle);
    await screen.findByText('LeGaJ’s built-in template');
    await user.click(screen.getByRole('button', { name: 'Edit the current template' }));
    const template = await screen.findByRole('textbox', { name: 'Template (built in)' });
    expect(screen.queryByText(/saved as your own template/)).not.toBeInTheDocument();
    await user.type(template, ' I build tools.');
    expect(screen.getByText(/saved as your own template/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Save template' }));
    expect(api.saveLetterTemplate).toHaveBeenCalledWith({ source: 'own', text: `${builtIn.text} I build tools.` });
  });

  it('flagged lines are listed and keep Save off until they are fixed (R72)', async () => {
    const user = userEvent.setup();
    api.templateFromLetterFile.mockResolvedValue({
      cancelled: false,
      draft: { text: 'I found this job on Indeed.', flags: [{ line: 1, text: 'I found this job on Indeed.', reason: 'Letters never say where the listing was found.' }] },
    });
    render(LetterStyle);
    await user.click(screen.getByRole('button', { name: 'Upload your letter…' }));
    const template = await screen.findByRole('textbox', { name: /^Template/ });
    expect(screen.getByText(/Line 1: Letters never say where the listing was found\./)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save template' })).toBeDisabled();
    expect(template).toHaveAttribute('aria-invalid', 'true');

    await user.clear(template);
    await user.type(template, 'I want to join [[Target Company].');
    await waitFor(() => expect(api.checkLetterTemplate).toHaveBeenLastCalledWith('I want to join [Target Company].'));
    await waitFor(() => expect(screen.getByRole('button', { name: 'Save template' })).toBeEnabled());
    expect(screen.queryByText(/Line 1:/)).not.toBeInTheDocument();
  });

  it('a check that answers after a newer one never shows its stale flags', async () => {
    const user = userEvent.setup();
    let answerFirst: (f: TemplateFlag[]) => void = () => undefined;
    api.checkLetterTemplate
      .mockImplementationOnce(
        () =>
          new Promise<TemplateFlag[]>((resolve) => {
            answerFirst = resolve;
          }),
      )
      .mockResolvedValueOnce([]);
    render(LetterStyle);
    await user.click(screen.getByRole('button', { name: 'Use the built-in template' }));
    const template = await screen.findByRole('textbox', { name: /^Template/ });
    await user.type(template, ' Indeed');
    await waitFor(() => expect(api.checkLetterTemplate).toHaveBeenCalledTimes(1));
    await user.type(template, '.');
    await waitFor(() => expect(api.checkLetterTemplate).toHaveBeenCalledTimes(2));

    // The first check answers last, with a flag the text no longer earns.
    answerFirst([{ line: 3, text: 'I am applying for [Target Role]. Indeed', reason: 'Letters never say where the listing was found.' }]);
    await new Promise<void>((resolve) => {
      setTimeout(resolve, 20);
    });
    expect(screen.queryByText(/Line 3:/)).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save template' })).toBeEnabled();
  });

  it('shows the 6,000-character limit and stops Save past it', async () => {
    const user = userEvent.setup();
    api.builtInLetterTemplate.mockResolvedValueOnce({ source: 'builtin', text: 'x'.repeat(6000) });
    render(LetterStyle);
    await user.click(screen.getByRole('button', { name: 'Use the built-in template' }));
    const template = await screen.findByRole('textbox', { name: /^Template/ });
    expect(screen.getByText('6,000 of 6,000 characters')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save template' })).toBeEnabled();
    await user.type(template, 'y');
    expect(screen.getByText('6,001 of 6,000 characters')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Save template' })).toBeDisabled();
  });

  it('a refused save says why and keeps the edits', async () => {
    const user = userEvent.setup();
    api.saveLetterTemplate.mockRejectedValueOnce('Fix the flagged lines before saving.');
    render(LetterStyle);
    await user.click(screen.getByRole('button', { name: 'Use the built-in template' }));
    await screen.findByRole('textbox', { name: /^Template/ });
    await user.click(screen.getByRole('button', { name: 'Save template' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Fix the flagged lines before saving.');
    expect(screen.getByRole('textbox', { name: /^Template/ })).toHaveValue(builtIn.text);
  });

  it('Cancel leaves the saved template as it was', async () => {
    const user = userEvent.setup();
    render(LetterStyle);
    await user.click(screen.getByRole('button', { name: 'Use the built-in template' }));
    await user.click(await screen.findByRole('button', { name: 'Cancel' }));
    expect(api.saveLetterTemplate).not.toHaveBeenCalled();
    expect(screen.getByText('LeGaJ’s built-in template')).toBeInTheDocument();
  });
});

describe('R98 template modes and the note', () => {
  it('R98: the built-in template shows no mode or note', async () => {
    const user = userEvent.setup();
    render(LetterStyle);
    expect(await screen.findByText('LeGaJ’s built-in template')).toBeInTheDocument();
    await screen.findByRole('heading', { name: 'Letter focus' });
    expect(screen.queryByRole('group', { name: 'Template mode' })).not.toBeInTheDocument();
    expect(screen.queryByRole('textbox', { name: /^Note/ })).not.toBeInTheDocument();
    // Editing the built-in template shows no guide either.
    await user.click(screen.getByRole('button', { name: 'Edit the current template' }));
    expect(screen.queryByRole('note', { name: 'Template guide' })).not.toBeInTheDocument();
  });

  it('R98: a chip fills the note', async () => {
    const user = userEvent.setup();
    api.letterTemplate.mockResolvedValue(own);
    render(LetterStyle);
    const note = await screen.findByRole('textbox', { name: /^Note/ });
    expect(note).toHaveAttribute('maxlength', '200');
    const save = screen.getByRole('button', { name: 'Save mode and note' });
    expect(save).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Shorter' }));
    expect(note).toHaveValue('Shorter');
    await user.click(screen.getByRole('button', { name: 'More formal' }));
    await user.click(screen.getByRole('button', { name: 'Shorter' })); // already there
    expect(note).toHaveValue('Shorter. More formal');
    for (const chip of ['Less salesy', 'Plainer words']) {
      expect(screen.getByRole('button', { name: chip })).toBeInTheDocument();
    }
    await user.click(save);
    expect(api.saveLetterMode).toHaveBeenCalledWith('loose', 'Shorter. More formal');
    expect(api.saveLetterPrefs).not.toHaveBeenCalled(); // saved apart from the focus
    expect(await screen.findByText('Saved. New letters use this mode and note.')).toBeInTheDocument();
  });

  it('R98: a chip never takes the note past 200 characters', async () => {
    const user = userEvent.setup();
    api.letterTemplate.mockResolvedValue(own);
    const long = 'x'.repeat(195);
    api.letterPrefs.mockResolvedValue(prefs({ note: long }));
    render(LetterStyle);
    const note = await screen.findByRole('textbox', { name: /^Note/ });
    await user.click(screen.getByRole('button', { name: 'Plainer words' }));
    expect(note).toHaveValue(long);
    await user.click(screen.getByRole('button', { name: 'Shorter' })); // 195 + 2 + 7 = 204
    expect(note).toHaveValue(long);
  });

  it('R98: Loose is the default; Strict is saved with the note as it stands', async () => {
    const user = userEvent.setup();
    api.letterTemplate.mockResolvedValue(own);
    api.letterPrefs.mockResolvedValue(prefs({ note: 'Plainer words' }));
    render(LetterStyle);
    const group = await screen.findByRole('group', { name: 'Template mode' });
    expect(screen.getByRole('radio', { name: /^Loose/ })).toBeChecked();
    expect(group.querySelectorAll('.example')).toHaveLength(2);
    await user.click(screen.getByRole('radio', { name: /^Strict/ }));
    await user.click(screen.getByRole('button', { name: 'Save mode and note' }));
    expect(api.saveLetterMode).toHaveBeenCalledWith('strict', 'Plainer words');
  });

  it('R98: a saved Strict comes back checked; an unknown mode shows Loose', async () => {
    api.letterTemplate.mockResolvedValue(own);
    api.letterPrefs.mockResolvedValue(prefs({ mode: 'strict' }));
    const { unmount } = render(LetterStyle);
    expect(await screen.findByRole('radio', { name: /^Strict/ })).toBeChecked();
    unmount();
    api.letterPrefs.mockResolvedValue(prefs({ mode: 'exact' }));
    render(LetterStyle);
    expect(await screen.findByRole('radio', { name: /^Loose/ })).toBeChecked();
  });

  it('R98: the guide sits by the editor for the user’s own template only', async () => {
    const user = userEvent.setup();
    api.letterTemplate.mockResolvedValue(own);
    render(LetterStyle);
    await user.click(await screen.findByRole('button', { name: 'Edit the current template' }));
    const guide = screen.getByRole('note', { name: 'Template guide' });
    for (const text of ['four paragraphs', '[Target Company]', '[Target Role]', 'one page', 'Loose', 'Strict']) {
      expect(guide).toHaveTextContent(text);
    }
    // The mode form waits until the template is saved.
    expect(screen.queryByRole('group', { name: 'Template mode' })).not.toBeInTheDocument();
  });

  it('R98: a changed built-in template, saved as your own, offers the mode', async () => {
    const user = userEvent.setup();
    render(LetterStyle);
    await user.click(await screen.findByRole('button', { name: 'Edit the current template' }));
    await user.type(screen.getByRole('textbox', { name: /^Template/ }), ' Thanks.');
    expect(screen.getByRole('note', { name: 'Template guide' })).toBeInTheDocument(); // it will be yours
    await user.click(screen.getByRole('button', { name: 'Save template' }));
    expect(await screen.findByRole('group', { name: 'Template mode' })).toBeInTheDocument();
  });
});
