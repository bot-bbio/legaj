import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { LetterPrefsView, LetterTemplate, TemplateDraft, TemplateFlag } from '../../lib/api';

const builtIn: LetterTemplate = { source: 'builtin', text: 'Dear [Hiring Manager],\n\nI am applying for [Target Role].' };
const prefs: LetterPrefsView = {
  count: 2,
  emphasis: [],
  keySkills: [],
  style: 'depth',
  mode: 'loose',
  note: '',
  emphasisGone: false,
  roles: [],
  skills: [],
};
const fromLetter: TemplateDraft = { text: 'Dear [Hiring Manager],\n\nI want the [Target Role] role.\n\nBest,\n[Full Name]', flags: [] };

const api = {
  letterPrefs: vi.fn<() => Promise<LetterPrefsView>>(() => Promise.resolve(prefs)),
  saveLetterMode: vi.fn(),
  saveLetterPrefs: vi.fn(),
  letterTemplate: vi.fn<() => Promise<LetterTemplate>>(() => Promise.resolve(builtIn)),
  builtInLetterTemplate: vi.fn<() => Promise<LetterTemplate>>(() => Promise.resolve(builtIn)),
  checkLetterTemplate: vi.fn<(text: string) => Promise<TemplateFlag[]>>(() => Promise.resolve([])),
  templateFromLetterText: vi.fn<(text: string) => Promise<TemplateDraft>>(() => Promise.resolve(fromLetter)),
  templateFromLetterFile: vi.fn(),
  saveLetterTemplate: vi.fn<(t: LetterTemplate) => Promise<LetterTemplate>>((t) => Promise.resolve(t)),
};
vi.mock('../../lib/api', () => ({ api }));

const { default: LetterStyleStep } = await import('./LetterStyleStep.svelte');

describe('R99 the wizard’s Letter style step', () => {
  beforeEach(() => vi.clearAllMocks());

  it('R99: the built-in template skips the editor', async () => {
    const user = userEvent.setup();
    const onnext = vi.fn();
    render(LetterStyleStep, { alreadySaved: false, onnext });
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled();
    await user.click(await screen.findByRole('button', { name: 'Use the built-in template' }));
    expect(api.saveLetterTemplate).toHaveBeenCalledWith({ source: 'builtin', text: builtIn.text });
    expect(screen.queryByRole('textbox', { name: /^Template/ })).toBeNull();
    expect(await screen.findByText(/Change it later in Profile › Letter style\./)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Next' })).toBeEnabled();
    // R83's questions stay in the step.
    expect(await screen.findByRole('heading', { name: 'Letter focus' })).toBeInTheDocument();
  });

  it('R99: your own letter still opens the editor', async () => {
    const user = userEvent.setup();
    render(LetterStyleStep, { alreadySaved: false, onnext: vi.fn() });
    await user.click(await screen.findByRole('button', { name: 'Paste your letter' }));
    await user.type(screen.getByRole('textbox', { name: 'Your letter' }), 'Dear team, I want the role.');
    await user.click(screen.getByRole('button', { name: 'Make a template' }));
    expect(await screen.findByRole('textbox', { name: /^Template/ })).toHaveValue(fromLetter.text);
    expect(screen.getByRole('note', { name: 'Template guide' })).toBeInTheDocument();
    expect(api.saveLetterTemplate).not.toHaveBeenCalled();
  });
});
