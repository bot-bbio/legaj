import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  Answer,
  Applied,
  LetterTemplate,
  Profile,
  ReRead,
  ResumeFileView,
  ResumeImport,
  SectionChoice,
  SectionCompare,
} from '../lib/api';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

const blank = (): Profile => ({
  fullName: '',
  email: '',
  phone: '',
  location: '',
  headline: '',
  targetRole: '',
  summary: '',
  linkedIn: '',
  gitHub: '',
  website: '',
  links: [],
  experiences: [],
  education: [],
  projects: [],
  research: [],
  skills: [],
  sections: [],
});

const saved = (): Profile => ({
  ...blank(),
  fullName: 'Ada Lovelace',
  headline: 'Analyst (my words)',
  targetRole: 'Programmer',
  experiences: [
    { id: 'e1', company: 'Babbage & Co', title: 'Analyst', location: '', start: { year: 1842, month: 1 }, end: { year: 1843, month: 9 }, current: false, bullets: [], tags: [] },
  ],
  skills: [{ category: 'Math', items: ['Calculus'] }],
});

const read = (): Profile => ({
  ...blank(),
  fullName: 'Ada Lovelace',
  headline: 'Analyst',
  experiences: [
    { id: '', company: 'Royal Society', title: 'Correspondent', location: '', start: { year: 1844, month: 0 }, end: { year: 0, month: 0 }, current: true, bullets: [], tags: [] },
  ],
  skills: [{ category: 'Math', items: ['Calculus', 'Algebra'] }],
});

const section = (id: string, d: SectionChoice, extra: Partial<SectionCompare> = {}): SectionCompare => ({
  id,
  list: id !== 'about',
  edited: false,
  same: false,
  default: d,
  ...extra,
});

const comparison = (): ReRead => ({
  file: { id: 1, fileName: 'cv.pdf', sizeBytes: 2048, uploadedAt: '2026-10-01T09:00:00Z' },
  parseError: '',
  draft: read(),
  issues: [],
  empty: false,
  sections: [
    section('about', 'now', { edited: true }),
    section('links', 'now', { same: true }),
    section('experience', 'new'),
    section('education', 'now', { same: true }),
    section('projects', 'now', { same: true }),
    section('research', 'now', { same: true }),
    section('skills', 'new'),
    section('sections', 'now', { same: true }),
  ],
});

const cv: ResumeFileView = { id: 1, fileName: 'cv.pdf', sizeBytes: 2048, uploadedAt: '2026-10-01T09:00:00Z' };
const api = {
  // Letter style's focus answers (R83), nothing saved yet.
  letterPrefs: vi.fn(() =>
    Promise.resolve({ count: 2, emphasis: [], keySkills: [], emphasisGone: false, roles: [], skills: [] }),
  ),
  getProfile: vi.fn<() => Promise<Profile>>(),
  saveProfile: vi.fn<(p: Profile) => Promise<Profile>>(),
  currentResume: vi.fn<() => Promise<ResumeFileView>>(() => Promise.resolve(cv)),
  uploadNewResume: vi.fn<() => Promise<ResumeImport>>(),
  openCurrentResume: vi.fn<() => Promise<void>>(() => Promise.resolve()),
  answerBank: vi.fn<() => Promise<Answer[]>>(() => Promise.resolve([])),
  removeFromBank: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  copyText: vi.fn<(text: string) => Promise<void>>(() => Promise.resolve()),
  reReadResume: vi.fn<() => Promise<ReRead>>(),
  applyReRead: vi.fn<(draft: Profile, choices: Record<string, SectionChoice>) => Promise<Applied>>(),
  saveReadProfile: vi.fn<(p: Profile, read: Profile) => Promise<Profile>>(),
  checkLetterTemplate: vi.fn(() => Promise.resolve([])),
  letterTemplate: vi.fn<() => Promise<LetterTemplate>>(() =>
    Promise.resolve({ source: 'builtin', text: 'Dear [Hiring Manager],' }),
  ),
  exportResume: vi.fn<() => Promise<unknown>>(),
  saveFolder: vi.fn(() => Promise.resolve({ chosen: false, path: '' })),
};
vi.mock('../lib/api', () => ({ api }));

const { default: ProfileView } = await import('./Profile.svelte');
const { route } = await import('../lib/stores/route');
const { settingsIntent } = await import('../lib/stores/settingsIntent');

async function startReRead(user: ReturnType<typeof userEvent.setup>): Promise<HTMLElement> {
  render(ProfileView);
  await screen.findByText('Analyst, Babbage & Co');
  await user.click(screen.getByRole('button', { name: 'Re-read my resume' }));
  return screen.findByRole('region', { name: 'Re-read my resume' });
}

const group = (screenOrPanel: HTMLElement, label: string): HTMLElement =>
  within(screenOrPanel).getByRole('radiogroup', { name: `${label}: keep` });

const checkedIn = (g: HTMLElement): string | undefined =>
  within(g)
    .getAllByRole('radio')
    .find((r) => r instanceof HTMLInputElement && r.checked)
    ?.getAttribute('value') ?? undefined;

beforeEach(() => {
  vi.clearAllMocks();
  api.getProfile.mockResolvedValue(saved());
  api.reReadResume.mockResolvedValue(comparison());
  api.applyReRead.mockImplementation((draft) =>
    Promise.resolve({ profile: { ...saved(), experiences: [...saved().experiences, ...draft.experiences] }, issues: [] }),
  );
  api.saveReadProfile.mockImplementation((p) => Promise.resolve(p));
});

describe('R64 Re-read my resume', () => {
  it('compares each section, starting on the backend’s choice; ✎ marks a hand edit', async () => {
    const user = userEvent.setup();
    const panel = await startReRead(user);
    expect(await within(panel).findByRole('radiogroup', { name: 'About you: keep' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /save profile/i })).not.toBeInTheDocument();

    expect(checkedIn(group(panel, 'About you'))).toBe('now');
    expect(checkedIn(group(panel, 'Experience'))).toBe('new');
    expect(checkedIn(group(panel, 'Skills'))).toBe('new');
    expect(checkedIn(group(panel, 'Education'))).toBe('now');

    const about = group(panel, 'About you').closest('fieldset');
    if (!about) throw new Error('About you has no fieldset');
    expect(about).toHaveTextContent('✎ edited by hand since the last read');
    const experience = group(panel, 'Experience').closest('fieldset');
    if (!experience) throw new Error('Experience has no fieldset');
    expect(experience).not.toHaveTextContent('✎');
    // Now beside New.
    expect(experience).toHaveTextContent('Analyst, Babbage & Co');
    expect(experience).toHaveTextContent('Correspondent, Royal Society, 1844 to now');
  });

  it('R93: Research is compared as a section of its own, with its tags', async () => {
    const user = userEvent.setup();
    const study = { id: '', name: 'Ridership study', description: '', technologies: [], link: '', details: [], tags: ['Analytics'] };
    api.reReadResume.mockResolvedValue({
      ...comparison(),
      draft: { ...read(), research: [study] },
      sections: comparison().sections.map((s) => (s.id === 'research' ? section('research', 'new') : s)),
    });
    const panel = await startReRead(user);
    const research = (await within(panel).findByRole('radiogroup', { name: 'Research: keep' })).closest('fieldset');
    if (!research) throw new Error('Research has no fieldset');
    expect(checkedIn(group(panel, 'Research'))).toBe('new');
    expect(research).toHaveTextContent('Ridership study [Analytics]');
  });

  it('“Both” is offered for lists only', async () => {
    const user = userEvent.setup();
    const panel = await startReRead(user);
    await within(panel).findByRole('radiogroup', { name: 'About you: keep' });
    expect(within(group(panel, 'About you')).getAllByRole('radio').map((r) => r.getAttribute('value'))).toEqual(['now', 'new']);
    expect(within(group(panel, 'Experience')).getAllByRole('radio').map((r) => r.getAttribute('value'))).toEqual([
      'now',
      'new',
      'both',
    ]);
  });

  it('Apply goes through the check, then saves with this read as the baseline', async () => {
    const user = userEvent.setup();
    const panel = await startReRead(user);
    await within(panel).findByRole('radiogroup', { name: 'Experience: keep' });
    await user.click(within(group(panel, 'Experience')).getByRole('radio', { name: /^Both/ }));
    await user.click(within(panel).getByRole('button', { name: 'Check the result' }));

    expect(api.applyReRead).toHaveBeenCalledWith(read(), {
      about: 'now',
      links: 'now',
      experience: 'both',
      education: 'now',
      projects: 'now',
      research: 'now',
      skills: 'new',
      sections: 'now',
    });
    const result = await within(panel).findByRole('region', { name: 'Result: Experience' });
    expect(result).toHaveTextContent('Analyst, Babbage & Co');
    expect(result).toHaveTextContent('Correspondent, Royal Society');
    expect(api.saveReadProfile).not.toHaveBeenCalled();

    await user.click(within(panel).getByRole('button', { name: 'Save to profile' }));
    expect(api.saveReadProfile).toHaveBeenCalledWith(
      expect.objectContaining({ experiences: [...saved().experiences, ...read().experiences] }),
      read(),
    );
    expect(api.saveProfile).not.toHaveBeenCalled();
    expect(await screen.findByRole('button', { name: /save profile/i })).toBeInTheDocument();
  });

  it('R92: the result lists the new read’s tags it left out, and shows each entry’s tags', async () => {
    const user = userEvent.setup();
    const job = read().experiences[0];
    if (!job) throw new Error('the read has no job');
    api.applyReRead.mockResolvedValue({
      profile: { ...saved(), experiences: [{ ...job, tags: ['Research'] }] },
      issues: [{ section: 'Experience', item: 'Correspondent, Royal Society', what: 'The tag “Teaching” was left out: a profile keeps at most 4 tags (Sales, Ops, Design, Research).' }],
    });
    const panel = await startReRead(user);
    await within(panel).findByRole('radiogroup', { name: 'Experience: keep' });
    expect(within(panel).queryByRole('note', { name: 'Tags left out' })).not.toBeInTheDocument();
    await user.click(within(panel).getByRole('button', { name: 'Check the result' }));
    const note = await within(panel).findByRole('note', { name: 'Tags left out' });
    expect(note).toHaveTextContent('Experience (Correspondent, Royal Society): The tag “Teaching” was left out');
    expect(within(panel).getByRole('region', { name: 'Result: Experience' })).toHaveTextContent('Correspondent, Royal Society, 1844 to now [Research]');
  });

  it('Back returns to the comparison with the choices kept', async () => {
    const user = userEvent.setup();
    const panel = await startReRead(user);
    await within(panel).findByRole('radiogroup', { name: 'Skills: keep' });
    await user.click(within(group(panel, 'Skills')).getByRole('radio', { name: /^Now/ }));
    await user.click(within(panel).getByRole('button', { name: 'Check the result' }));
    await user.click(await within(panel).findByRole('button', { name: 'Back' }));
    expect(checkedIn(group(panel, 'Skills'))).toBe('now');
  });

  it('Cancel changes nothing, at the comparison or at the check', async () => {
    const user = userEvent.setup();
    let panel = await startReRead(user);
    await within(panel).findByRole('radiogroup', { name: 'About you: keep' });
    await user.click(within(panel).getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('region', { name: 'Re-read my resume' })).not.toBeInTheDocument();
    expect(await screen.findByText('Analyst, Babbage & Co')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Re-read my resume' }));
    panel = await screen.findByRole('region', { name: 'Re-read my resume' });
    await user.click(await within(panel).findByRole('button', { name: 'Check the result' }));
    await user.click(await within(panel).findByRole('button', { name: 'Cancel' }));
    expect(api.saveReadProfile).not.toHaveBeenCalled();
    expect(api.saveProfile).not.toHaveBeenCalled();
  });

  it('with an empty profile, the check opens at once', async () => {
    api.getProfile.mockResolvedValue(blank());
    api.reReadResume.mockResolvedValue({ ...comparison(), empty: true });
    const user = userEvent.setup();
    render(ProfileView);
    await user.click(await screen.findByRole('button', { name: 'Re-read my resume' }));
    const panel = await screen.findByRole('region', { name: 'Re-read my resume' });
    expect(await within(panel).findByRole('region', { name: 'Result: Experience' })).toHaveTextContent('Correspondent');
    expect(within(panel).queryByRole('radiogroup')).not.toBeInTheDocument();
    expect(within(panel).queryByRole('button', { name: 'Back' })).not.toBeInTheDocument();
    await user.click(within(panel).getByRole('button', { name: 'Save to profile' }));
    expect(api.saveReadProfile).toHaveBeenCalledWith(read(), read());
    expect(api.applyReRead).not.toHaveBeenCalled();
  });

  it('lists what the new read left out', async () => {
    api.reReadResume.mockResolvedValue({
      ...comparison(),
      issues: [{ section: 'Experience', item: 'Intern, AT&T', what: 'The start date was left blank: it wasn’t a real date.' }],
    });
    const user = userEvent.setup();
    const panel = await startReRead(user);
    const note = await within(panel).findByRole('note');
    expect(note).toHaveTextContent('Experience (Intern, AT&T): The start date was left blank: it wasn’t a real date.');
  });

  it('a failed read says why and can be tried again', async () => {
    api.reReadResume.mockResolvedValueOnce({ ...comparison(), parseError: 'Gemini is busy. Try again in a minute.' });
    const user = userEvent.setup();
    const panel = await startReRead(user);
    expect(await within(panel).findByRole('alert')).toHaveTextContent('Gemini is busy. Try again in a minute.');
    await user.click(within(panel).getByRole('button', { name: 'Try again' }));
    expect(await within(panel).findByRole('radiogroup', { name: 'About you: keep' })).toBeInTheDocument();
  });

  it('a new upload offers the re-read', async () => {
    api.uploadNewResume.mockResolvedValue({ cancelled: false, issues: [], file: { ...cv, id: 2, fileName: 'cv-2026.pdf' }, parseError: '' });
    const user = userEvent.setup();
    render(ProfileView);
    await screen.findByText('Analyst, Babbage & Co');
    await user.click(screen.getByRole('button', { name: 'Upload a new version' }));
    await user.click(await screen.findByRole('button', { name: 'Re-read it into your profile' }));
    expect(api.reReadResume).toHaveBeenCalled();
    expect(await screen.findByRole('region', { name: 'Re-read my resume' })).toBeInTheDocument();
  });

  it('waits while the profile has unsaved changes', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    const name = await screen.findByDisplayValue('Ada Lovelace');
    await user.type(name, ' King');
    expect(screen.getByRole('button', { name: 'Re-read my resume' })).toBeDisabled();
    expect(screen.getByText('Save your profile changes first to re-read your resume.')).toBeInTheDocument();
  });

  it('R113: the comparison hides the tabs until Apply or Cancel', async () => {
    const user = userEvent.setup();
    const panel = await startReRead(user);
    await within(panel).findByRole('radiogroup', { name: 'About you: keep' });
    expect(screen.queryByRole('tablist')).not.toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Resume' })).not.toBeInTheDocument();
    await user.click(within(panel).getByRole('button', { name: 'Cancel' }));
    expect(screen.getByRole('tablist', { name: 'Profile' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Re-read my resume' }));
    await user.click(await screen.findByRole('button', { name: 'Check the result' }));
    await user.click(await screen.findByRole('button', { name: 'Save to profile' }));
    expect(await screen.findByRole('tablist', { name: 'Profile' })).toBeInTheDocument();
  });

  it('R113: an unsaved template edit survives a re-read that’s cancelled', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    await screen.findByText('Analyst, Babbage & Co');
    await user.click(screen.getByRole('tab', { name: 'Letter' }));
    await user.click(await screen.findByRole('button', { name: 'Edit the current template' }));
    await user.type(screen.getByRole('textbox', { name: /^Template/ }), ' hello');
    await user.click(screen.getByRole('tab', { name: 'Resume' }));
    await user.click(screen.getByRole('button', { name: 'Re-read my resume' }));
    await user.click(await screen.findByRole('button', { name: 'Cancel' }));
    await user.click(screen.getByRole('tab', { name: 'Letter' }));
    expect(screen.getByRole('textbox', { name: /^Template/ })).toHaveValue('Dear [Hiring Manager], hello');
  });

  it('R104: the resume card offers Export resume (PDF), off while the profile has unsaved changes', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    const name = await screen.findByDisplayValue('Ada Lovelace');
    const card = screen.getByRole('region', { name: 'Resume' });
    const button = within(card).getByRole('button', { name: 'Export resume (PDF)' });
    expect(button).toBeEnabled();
    expect(within(card).getByRole('checkbox', { name: 'Use as my current resume' })).not.toBeChecked();
    await user.type(name, ' King');
    expect(button).toBeDisabled();
    expect(within(card).getByText('Save your profile changes first to export them.')).toBeInTheDocument();
  });

  it('R104: a refused export’s Choose a save folder opens Settings on the save folder', async () => {
    const user = userEvent.setup();
    api.exportResume.mockRejectedValueOnce('Choose a save folder first.');
    render(ProfileView);
    await screen.findByDisplayValue('Ada Lovelace');
    const card = screen.getByRole('region', { name: 'Resume' });
    await user.click(within(card).getByRole('button', { name: 'Export resume (PDF)' }));
    await user.click(await within(card).findByRole('button', { name: 'Choose a save folder' }));
    expect(get(route)).toBe('settings');
    expect(get(settingsIntent)).toBe('folder');
  });

  it('R113: Export resume and Arrange sections sit under Resume and on no other tab', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    await screen.findByDisplayValue('Ada Lovelace');
    const shown = (): HTMLElement[] => [
      ...screen.queryAllByRole('button', { name: 'Export resume (PDF)' }),
      ...screen.queryAllByRole('button', { name: 'Arrange sections' }),
    ];
    expect(shown()).toHaveLength(2);
    for (const name of ['Experiences', 'Letter', 'Answer bank']) {
      await user.click(screen.getByRole('tab', { name }));
      expect(shown()).toHaveLength(0);
    }
    await user.click(screen.getByRole('tab', { name: 'Resume' }));
    expect(shown()).toHaveLength(2);
  });

  it('R121: the resume card offers Arrange sections beside the export, closed', async () => {
    render(ProfileView);
    await screen.findByDisplayValue('Ada Lovelace');
    const card = screen.getByRole('region', { name: 'Resume' });
    expect(within(card).getByRole('button', { name: 'Arrange sections' })).toHaveAttribute('aria-expanded', 'false');
  });
});
