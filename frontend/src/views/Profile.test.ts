import { render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { Answer, LetterTemplate, Profile, ResumeFileView, ResumeImport } from '../lib/api';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

const stored = (): Profile => ({
  fullName: 'Ada Lovelace',
  email: 'ada@example.com',
  phone: '',
  location: 'London',
  headline: '',
  targetRole: 'Programmer',
  summary: '',
  linkedIn: '',
  gitHub: '',
  website: '',
  links: [],
  projects: [],
  research: [],
  sections: [],
  experiences: [
    { id: 'e1', company: 'Babbage & Co', title: 'Analyst', location: 'London', start: { year: 1842, month: 1 }, end: { year: 1843, month: 9 }, current: false, bullets: ['Notes A-G'], tags: [] },
  ],
  education: [
    { id: 'd1', school: 'Home', degree: 'Mathematics', field: '', location: 'London', start: { year: 0, month: 0 }, end: { year: 0, month: 0 }, gpa: '', details: 'Tutored by De Morgan.' },
  ],
  skills: [{ category: 'Math', items: ['Calculus'] }],
});

const cv = { id: 1, fileName: 'cv-2025.pdf', sizeBytes: 2048, uploadedAt: '2026-10-01T09:00:00Z' };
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
  letterTemplate: vi.fn<() => Promise<LetterTemplate>>(() =>
    Promise.resolve({ source: 'builtin', text: 'Dear [Hiring Manager],' }),
  ),
};
vi.mock('../lib/api', () => ({ api }));

const { default: ProfileView } = await import('./Profile.svelte');

function lastSaved(): Profile {
  const call = api.saveProfile.mock.calls.at(-1);
  if (!call) throw new Error('saveProfile was not called');
  return call[0];
}

/** Opens one of Profile's tabs (R113), once the profile is on screen. */
async function openTab(name: string): Promise<void> {
  await screen.findByDisplayValue('Ada Lovelace');
  await userEvent.click(screen.getByRole('tab', { name }));
}

/** Opens one entry's form on Experiences (R113) and returns it. */
async function editEntry(title: string, legend: string): Promise<HTMLElement> {
  await userEvent.click(screen.getByRole('button', { name: `Edit ${title}` }));
  return screen.getByRole('group', { name: legend });
}
const JOB = 'Analyst, Babbage & Co';

describe('R9 profile view', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.getProfile.mockResolvedValue(stored());
    api.saveProfile.mockImplementation((p) => Promise.resolve(p));
  });

  it('add and remove experiences, then save sends the full current list', async () => {
    render(ProfileView);
    await openTab('Experiences');
    await userEvent.click(screen.getByRole('button', { name: 'Add a job' }));
    const second = screen.getByRole('group', { name: 'Experience 2' });
    await userEvent.type(within(second).getByLabelText(/company/i), 'Royal Society');
    await userEvent.type(within(second).getByLabelText(/title/i), 'Correspondent');

    const first = await editEntry(JOB, 'Experience 1');
    await userEvent.click(within(first).getByRole('button', { name: /remove/i }));
    await userEvent.click(screen.getByRole('button', { name: /save profile/i }));

    const saved = lastSaved();
    expect(saved.experiences).toHaveLength(1);
    expect(saved.experiences[0]).toMatchObject({ company: 'Royal Society', title: 'Correspondent' });
    // The rest of the profile goes along untouched.
    expect(saved.education[0]).toMatchObject({ location: 'London', details: 'Tutored by De Morgan.' });
  });

  it('skill categories and items are editable', async () => {
    render(ProfileView);
    await openTab('Experiences');
    await editEntry('Math', 'Skill group 1');
    const category = screen.getByDisplayValue('Math');
    await userEvent.clear(category);
    await userEvent.type(category, 'Mathematics');
    const items = screen.getByDisplayValue('Calculus');
    await userEvent.clear(items);
    await userEvent.type(items, 'Calculus, Algebra');
    await userEvent.click(screen.getByRole('button', { name: /save profile/i }));

    expect(lastSaved().skills).toEqual([{ category: 'Mathematics', items: ['Calculus', 'Algebra'] }]);
  });

  it('dates are entered as YYYY-MM and saved structured (A5)', async () => {
    render(ProfileView);
    await openTab('Experiences');
    const exp = await editEntry(JOB, 'Experience 1');
    const start = within(exp).getByLabelText(/start/i);
    expect(start).toHaveValue('1842-01');
    await userEvent.clear(start);
    await userEvent.type(start, '1841-12');
    await userEvent.click(screen.getByRole('button', { name: /save profile/i }));

    expect(lastSaved().experiences[0]?.start).toEqual({ year: 1841, month: 12 });
    expect(lastSaved().experiences[0]?.end).toEqual({ year: 1843, month: 9 });
  });

  it('an invalid date blocks saving with a message', async () => {
    render(ProfileView);
    await openTab('Experiences');
    const exp = await editEntry(JOB, 'Experience 1');
    const end = within(exp).getByLabelText(/end/i);
    await userEvent.clear(end);
    await userEvent.type(end, '1843/09');

    expect(within(exp).getByText(/YYYY-MM/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /save profile/i })).toBeDisabled();
  });

  it('shows the current resume and lets the user upload a new version (R10, gate C5)', async () => {
    api.uploadNewResume.mockResolvedValue({
      cancelled: false,
      issues: [],
      file: { id: 2, fileName: 'cv-2026.pdf', sizeBytes: 4096, uploadedAt: '2026-11-02T09:00:00Z' },
      parseError: '',
    });
    render(ProfileView);
    const card = await screen.findByRole('region', { name: /^resume$/i });
    expect(await within(card).findByText('cv-2025.pdf')).toBeInTheDocument();
    await userEvent.click(within(card).getByRole('button', { name: /open/i }));
    expect(api.openCurrentResume).toHaveBeenCalled();
    await userEvent.click(within(card).getByRole('button', { name: /upload a new version/i }));
    expect(api.uploadNewResume).toHaveBeenCalled();
    expect(await within(card).findByText(/applications already marked applied keep/i)).toBeInTheDocument();
  });

  it('a resume read error still offers upload and a retry (gate round 2)', async () => {
    api.currentResume.mockRejectedValueOnce('LeGaJ couldn’t read your resume record.');
    render(ProfileView);
    const card = await screen.findByRole('region', { name: /^resume$/i });
    expect(await within(card).findByText(/couldn.t read your resume record/i)).toBeInTheDocument();
    expect(within(card).getByRole('button', { name: /upload/i })).toBeInTheDocument();
    await userEvent.click(within(card).getByRole('button', { name: /try again/i }));
    expect(await within(card).findByText('cv-2025.pdf')).toBeInTheDocument();
  });

  it('bullets are edited one per line', async () => {
    render(ProfileView);
    await openTab('Experiences');
    await editEntry(JOB, 'Experience 1');
    const bullets = screen.getByDisplayValue('Notes A-G');
    await userEvent.type(bullets, '{Enter}Built the first program');
    await userEvent.click(screen.getByRole('button', { name: /save profile/i }));
    expect(lastSaved().experiences[0]?.bullets).toEqual(['Notes A-G', 'Built the first program']);
  });
});

/** A profile with every R59/R60 field filled, as the resume reader leaves it. */
const full = (): Profile => ({
  ...stored(),
  linkedIn: 'https://www.linkedin.com/in/ada',
  gitHub: 'https://github.com/ada',
  website: 'https://ada.example',
  links: [{ label: 'Blog', url: 'https://blog.ada.example' }],
  projects: [
    {
      id: 'p1',
      name: 'Analytical Engine notes',
      description: 'Notes on the engine.',
      technologies: ['Punch cards', 'Mathematics'],
      link: 'https://notes.ada.example',
      details: ['Note G', 'Bernoulli numbers'],
      tags: [],
    },
  ],
  education: stored().education.map((e) => ({ ...e, gpa: 'First' })),
  sections: [{ id: 's1', title: 'Languages', items: ['English', 'French'] }],
});

const filled = (n: number) => Array.from({ length: n }, (_, i) => i);

describe('R59/R60 links, projects, GPA and extra sections', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.getProfile.mockResolvedValue(stored());
    api.saveProfile.mockImplementation((p) => Promise.resolve(p));
  });

  it('every field edits and saves', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    await screen.findByText('Analyst, Babbage & Co');

    await user.type(screen.getByRole('textbox', { name: 'LinkedIn' }), 'https://www.linkedin.com/in/ada');
    await user.type(screen.getByRole('textbox', { name: 'GitHub' }), 'https://github.com/ada');
    await user.type(screen.getByRole('textbox', { name: 'Portfolio or website' }), 'https://ada.example');
    await user.click(screen.getByRole('button', { name: 'Add link' }));
    await user.type(screen.getByRole('textbox', { name: 'Label' }), 'Blog');
    await user.type(screen.getByRole('textbox', { name: 'Web address' }), 'https://blog.ada.example');

    await openTab('Experiences');
    const edu = await editEntry('Mathematics, Home', 'Education 1');
    await user.type(within(edu).getByRole('textbox', { name: /^GPA/ }), 'First');

    await user.click(screen.getByRole('button', { name: 'Add a project' }));
    const project = screen.getByRole('group', { name: 'Project 1' });
    await user.type(within(project).getByRole('textbox', { name: 'Name' }), 'Analytical Engine notes');
    await user.type(within(project).getByRole('textbox', { name: 'Link' }), 'https://notes.ada.example');
    await user.type(within(project).getByRole('textbox', { name: 'Description' }), 'Notes on the engine.');
    await user.type(within(project).getByRole('textbox', { name: /^Technologies/ }), 'Punch cards, Mathematics');
    await user.type(within(project).getByRole('textbox', { name: /^Details/ }), 'Note G{Enter}Bernoulli numbers');

    await user.click(screen.getByRole('button', { name: 'Add a section' }));
    const section = screen.getByRole('group', { name: 'Section 1' });
    await user.type(within(section).getByRole('textbox', { name: /^Title/ }), 'Languages');
    await user.type(within(section).getByRole('textbox', { name: /^Items/ }), 'English{Enter}French');

    await user.click(screen.getByRole('button', { name: /save profile/i }));
    const saved = lastSaved();
    expect(saved).toMatchObject({
      linkedIn: 'https://www.linkedin.com/in/ada',
      gitHub: 'https://github.com/ada',
      website: 'https://ada.example',
      links: [{ label: 'Blog', url: 'https://blog.ada.example' }],
      projects: [
        {
          name: 'Analytical Engine notes',
          description: 'Notes on the engine.',
          technologies: ['Punch cards', 'Mathematics'],
          link: 'https://notes.ada.example',
          details: ['Note G', 'Bernoulli numbers'],
        },
      ],
      sections: [{ title: 'Languages', items: ['English', 'French'] }],
    });
    expect(saved.education[0]?.gpa).toBe('First');
  });

  it('a stored profile saves back unchanged (R9)', async () => {
    const user = userEvent.setup();
    api.getProfile.mockResolvedValue(full());
    render(ProfileView);
    const summary = await screen.findByRole('textbox', { name: 'Summary' });
    expect(screen.getByRole('textbox', { name: 'LinkedIn' })).toHaveValue('https://www.linkedin.com/in/ada');
    await openTab('Experiences');
    expect(within(await editEntry('Analytical Engine notes', 'Project 1')).getByRole('textbox', { name: /^Technologies/ })).toHaveValue(
      'Punch cards, Mathematics',
    );
    await openTab('Resume');
    await user.type(summary, 'x{Backspace}');
    await user.click(screen.getByRole('button', { name: /save profile/i }));
    expect(lastSaved()).toEqual(full());
  });

  it('R92: a job’s and a project’s tags edit and save', async () => {
    const user = userEvent.setup();
    api.getProfile.mockResolvedValue(full());
    render(ProfileView);
    await openTab('Experiences');
    await editEntry(JOB, 'Experience 1');
    const job = within(screen.getByRole('group', { name: 'Tags: Analyst, Babbage & Co' }));
    await user.type(job.getByRole('textbox', { name: 'New tag: Analyst, Babbage & Co' }), 'Research{Enter}');
    // The job's new tag is a quick pick on the project.
    await editEntry('Analytical Engine notes', 'Project 1');
    const project = within(screen.getByRole('group', { name: 'Tags: Analytical Engine notes' }));
    await user.click(project.getByRole('button', { name: 'Add tag Research' }));
    await user.click(screen.getByRole('button', { name: /save profile/i }));
    expect(lastSaved().experiences[0]?.tags).toEqual(['Research']);
    expect(lastSaved().projects[0]?.tags).toEqual(['Research']);
  });

  it('a link that is not a web address is marked and keeps Save off', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    const linkedIn = await screen.findByRole('textbox', { name: 'LinkedIn' });
    await user.type(linkedIn, 'linkedin.com/in/ada');
    expect(linkedIn).toHaveAttribute('aria-invalid', 'true');
    expect(linkedIn).toHaveAccessibleDescription('Start it with https:// or http://.');
    expect(screen.getByRole('button', { name: /save profile/i })).toBeDisabled();
    expect(screen.getByText('Fix the highlighted fields first.')).toBeInTheDocument();

    await user.clear(linkedIn);
    await user.type(linkedIn, 'https://linkedin.com/in/ada');
    expect(linkedIn).toHaveAttribute('aria-invalid', 'false');
    expect(screen.getByRole('button', { name: /save profile/i })).toBeEnabled();
  });

  it('a removed bad link no longer keeps Save off', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    await screen.findByText('Analyst, Babbage & Co');
    await user.click(screen.getByRole('button', { name: 'Add link' }));
    await user.type(screen.getByRole('textbox', { name: 'Web address' }), 'ftp://files.example');
    expect(screen.getByRole('button', { name: /save profile/i })).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'Remove link' }));
    expect(screen.getByRole('button', { name: /save profile/i })).toBeEnabled();
  });

  it('the limits are shown, and Add stops at them', async () => {
    api.getProfile.mockResolvedValue({
      ...full(),
      links: filled(10).map((i) => ({ label: `Link ${i}`, url: `https://${i}.example` })),
      projects: filled(20).map((i) => ({ id: `p${i}`, name: `Project ${i}`, description: '', technologies: [], link: '', details: [], tags: [] })),
      sections: filled(10).map((i) => ({ id: `s${i}`, title: `Section ${i}`, items: [] })),
    });
    render(ProfileView);
    expect(await screen.findByText('10 of 10 other links')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add link' })).toBeDisabled();
    await openTab('Experiences');
    expect(screen.getByText('20 of 20 projects')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add a project' })).toBeDisabled();
    expect(screen.getByText('10 of 10 sections')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add a section' })).toBeDisabled();

    const project = await editEntry('Project 0', 'Project 1');
    expect(within(project).getByRole('textbox', { name: 'Name' })).toHaveAttribute('maxlength', '200');
    expect(within(project).getByRole('textbox', { name: 'Description' })).toHaveAttribute('maxlength', '1000');
    expect(within(project).getByText('Technologies (comma-separated, up to 30)')).toBeInTheDocument();
    expect(within(project).getByText('Details (one per line, up to 30)')).toBeInTheDocument();
    const gpa = within(await editEntry('Mathematics, Home', 'Education 1')).getByRole('textbox', { name: /^GPA/ });
    expect(gpa).toHaveAttribute('maxlength', '20');
    expect(within(await editEntry('Section 0', 'Section 1')).getByText('Items (one per line, up to 30)')).toBeInTheDocument();
  });

  it('below the limits, Add stays on and the counts say how many', async () => {
    api.getProfile.mockResolvedValue(full());
    render(ProfileView);
    expect(await screen.findByText('1 of 10 other links')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add link' })).toBeEnabled();
    expect(screen.getByText('1 of 20 projects')).toBeInTheDocument();
    expect(screen.getByText('1 of 10 sections')).toBeInTheDocument();
  });
});

describe('R74 the Answer bank is a Profile section', () => {
  const banked: Answer = {
    id: 3,
    appId: 0,
    question: 'Why do you want to join Globex?',
    answer: 'A banked answer from before.',
    options: [],
    status: 'approved',
    inBank: true,
    updated: '2026-11-02T09:00:00Z',
  };

  beforeEach(() => {
    vi.clearAllMocks();
    api.getProfile.mockResolvedValue(stored());
    api.answerBank.mockResolvedValue([banked]);
  });

  it('lists every banked answer, outside the profile form, and copies or removes one', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    await openTab('Answer bank');
    const bank = screen.getByRole('region', { name: 'Answer bank' });
    const entry = await within(bank).findByRole('article', { name: 'Why do you want to join Globex?' });
    expect(within(entry).getByText('A banked answer from before.')).toBeInTheDocument();
    expect(bank.closest('form')).toBeNull();

    await user.click(within(entry).getByRole('button', { name: 'Copy' }));
    expect(api.copyText).toHaveBeenCalledWith('A banked answer from before.');
    await user.click(within(entry).getByRole('button', { name: 'Remove from bank' }));
    expect(api.removeFromBank).toHaveBeenCalledWith(3);
    expect(api.saveProfile).not.toHaveBeenCalled();
  });
});

describe('R71 Letter style is a Profile section', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.getProfile.mockResolvedValue(stored());
  });

  it('sits outside the profile form and shows the template letters follow', async () => {
    render(ProfileView);
    await openTab('Letter');
    const section = screen.getByRole('region', { name: 'Letter style' });
    expect(await within(section).findByText('LeGaJ’s built-in template')).toBeInTheDocument();
    expect(section.closest('form')).toBeNull();
    expect(api.letterTemplate).toHaveBeenCalled();
  });
});

describe('R93 Research', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.saveProfile.mockImplementation((p) => Promise.resolve(p));
  });

  const study = { id: 'r1', name: 'Ridership study', description: 'Bus ridership against rainfall.', technologies: ['R'], link: '', details: ['Thesis'], tags: [] };

  it('R93: Profile lists Research like Projects', async () => {
    const user = userEvent.setup();
    const base = stored();
    api.getProfile.mockResolvedValue({ ...base, experiences: base.experiences.map((e) => ({ ...e, tags: ['Analytics'] })), research: [study] });
    render(ProfileView);
    await openTab('Experiences');
    expect(screen.getByRole('heading', { level: 2, name: 'Research' })).toBeInTheDocument();
    const first = within(await editEntry('Ridership study', 'Research 1'));
    expect(first.getByRole('textbox', { name: 'Name' })).toHaveValue('Ridership study');
    expect(first.getByRole('textbox', { name: 'Description' })).toHaveValue('Bus ridership against rainfall.');
    expect(screen.getByText('1 of 20 research entries')).toBeInTheDocument();

    // Tagged by hand, from the profile's tags.
    await user.click(within(first.getByRole('group', { name: 'Tags: Ridership study' })).getByRole('button', { name: 'Add tag Analytics' }));
    await user.click(screen.getByRole('button', { name: 'Add research' }));
    const second = within(screen.getByRole('group', { name: 'Research 2' }));
    await user.type(second.getByRole('textbox', { name: 'Name' }), 'Weather model');
    await user.type(second.getByRole('textbox', { name: /^Technologies/ }), 'Python, SQL');
    await user.click(screen.getByRole('button', { name: /save profile/i }));
    expect(lastSaved().research).toEqual([
      { ...study, tags: ['Analytics'] },
      { id: '', name: 'Weather model', description: '', technologies: ['Python', 'SQL'], link: '', details: [], tags: [] },
    ]);
    expect(lastSaved().projects).toEqual([]);
  });

  it('R93: Research stops at its limit, as Projects do', async () => {
    api.getProfile.mockResolvedValue({ ...stored(), research: filled(20).map((i) => ({ ...study, id: `r${i}`, name: `Study ${i}` })) });
    render(ProfileView);
    await openTab('Experiences');
    expect(screen.getByText('20 of 20 research entries')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add research' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Add a project' })).toBeEnabled();
  });
});

describe('R113 Profile in four tabs', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.getProfile.mockResolvedValue(stored());
    api.saveProfile.mockImplementation((p) => Promise.resolve(p));
  });

  const headings = (): (string | null)[] => screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent);
  const saveButton = (): HTMLElement | null => screen.queryByRole('button', { name: 'Save profile' });

  it('R113: four tabs, Resume first', async () => {
    render(ProfileView);
    await screen.findByDisplayValue('Ada Lovelace');
    expect(within(screen.getByRole('tablist', { name: 'Profile' })).getAllByRole('tab').map((t) => t.textContent)).toEqual([
      'Resume',
      'Experiences',
      'Letter',
      'Answer bank',
    ]);
    expect(screen.getByRole('tab', { name: 'Resume' })).toHaveAttribute('aria-selected', 'true');
    // About you, then the resume file.
    expect(headings()).toEqual(['About you', 'Resume']);

    await openTab('Experiences');
    expect(screen.getByRole('tabpanel', { name: 'Experiences' })).toBeInTheDocument();
    expect(headings()).toEqual(['Experience', 'Education', 'Projects', 'Research', 'Skills', 'Extra sections']);
    await openTab('Letter');
    expect(headings()).toEqual(['Letter style']);
    await openTab('Answer bank');
    expect(headings()).toEqual(['Answer bank']);
  });

  it('R113: a change on one tab survives a visit to another and saves with it', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    await user.type(await screen.findByRole('textbox', { name: 'Full name' }), ' King');
    await user.click(screen.getByRole('tab', { name: 'Experiences' }));
    await editEntry(JOB, 'Experience 1');
    await user.type(screen.getByDisplayValue('Notes A-G'), ' and more');
    await user.click(screen.getByRole('tab', { name: 'Resume' }));
    expect(screen.getByRole('textbox', { name: 'Full name' })).toHaveValue('Ada Lovelace King');

    // Saved from a tab that holds neither field.
    await user.click(screen.getByRole('tab', { name: 'Letter' }));
    await user.click(screen.getByRole('button', { name: 'Save profile' }));
    expect(lastSaved().fullName).toBe('Ada Lovelace King');
    expect(lastSaved().experiences[0]?.bullets).toEqual(['Notes A-G and more']);
  });

  it('R113: "Fix the highlighted fields first" opens the tab that holds them', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    await screen.findByDisplayValue('Ada Lovelace');
    await user.click(screen.getByRole('tab', { name: 'Experiences' }));
    const end = within(await editEntry(JOB, 'Experience 1')).getByLabelText(/end/i);
    await user.clear(end);
    await user.type(end, '1843/09');
    await user.click(screen.getByRole('tab', { name: 'Letter' }));
    expect(saveButton()).toBeDisabled();

    await user.click(screen.getByRole('button', { name: 'Fix the highlighted fields first.' }));
    expect(screen.getByRole('tab', { name: 'Experiences' })).toHaveAttribute('aria-selected', 'true');
    expect(end).toHaveFocus();
    expect(end).toHaveValue('1843/09');
  });

  it('R113: the Save bar shows on Letter only while something is unsaved', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    const name = await screen.findByRole('textbox', { name: 'Full name' });
    expect(saveButton()).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Experiences' }));
    expect(saveButton()).toBeInTheDocument();
    for (const tab of ['Letter', 'Answer bank']) {
      await user.click(screen.getByRole('tab', { name: tab }));
      expect(saveButton(), tab).not.toBeInTheDocument();
    }

    await user.click(screen.getByRole('tab', { name: 'Resume' }));
    await user.type(name, ' King');
    await user.click(screen.getByRole('tab', { name: 'Letter' }));
    await user.click(screen.getByRole('button', { name: 'Save profile' }));
    expect(api.saveProfile).toHaveBeenCalledTimes(1);
    await waitFor(() => expect(saveButton()).not.toBeInTheDocument());
  });

  it('R113: a refused save keeps its message on the tab it was pressed on', async () => {
    const user = userEvent.setup();
    api.saveProfile.mockRejectedValue('LeGaJ couldn’t save your profile.');
    render(ProfileView);
    await user.type(await screen.findByRole('textbox', { name: 'Full name' }), ' King');
    await user.click(screen.getByRole('tab', { name: 'Answer bank' }));
    await user.click(screen.getByRole('button', { name: 'Save profile' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('LeGaJ couldn’t save your profile.');
    expect(saveButton()).toBeEnabled();
  });
});

describe('R113 Experiences as short rows', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    const study = { id: 'r1', name: 'Ridership study', description: '', technologies: ['R'], link: '', details: ['Rain cut trips by 9 %.'], tags: ['Research'] };
    api.getProfile.mockResolvedValue({ ...full(), research: [study] });
    api.saveProfile.mockImplementation((p) => Promise.resolve(p));
  });

  const titleButton = (name: string): HTMLElement => screen.getByRole('button', { name });

  it('R113: every entry is a row with its muted line, and no field shows', async () => {
    render(ProfileView);
    await openTab('Experiences');
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    for (const [title, line] of [
      [JOB, 'Jan 1842 to Sep 1843'],
      ['Analytical Engine notes', 'Punch cards, Mathematics'],
      ['Ridership study', 'R · Tags: Research'],
      ['Math', 'Calculus'],
      ['Languages', '2 items'],
    ] as const) {
      const heading = screen.getByRole('heading', { level: 3, name: title });
      expect(heading.parentElement, title).toHaveTextContent(line);
    }
  });

  it('R113: each kind of title opens to what the entry says', async () => {
    render(ProfileView);
    await openTab('Experiences');
    for (const [title, words] of [
      [JOB, ['Notes A-G']],
      ['Mathematics, Home', ['GPA: First', 'Tutored by De Morgan.']],
      ['Analytical Engine notes', ['Notes on the engine.', 'https://notes.ada.example', 'Note G', 'Bernoulli numbers']],
      ['Ridership study', ['Rain cut trips by 9 %.']],
      ['Languages', ['English', 'French']],
    ] as const) {
      await userEvent.click(titleButton(title));
      for (const w of words) expect(screen.getByText(w), title).toBeVisible();
    }
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    // A skill group's row already says all of it.
    expect(screen.queryByRole('button', { name: 'Math' })).not.toBeInTheDocument();
  });

  it('R113: Edit opens the form, Done keeps the change unsaved', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    await openTab('Experiences');
    for (const [title, legend, field, renamed] of [
      [JOB, 'Experience 1', 'Company', 'Analyst, Babbage & Co 2'],
      ['Mathematics, Home', 'Education 1', 'School', 'Mathematics, Home 2'],
      ['Analytical Engine notes', 'Project 1', 'Name', 'Analytical Engine notes 2'],
      ['Ridership study', 'Research 1', 'Name', 'Ridership study 2'],
      ['Math', 'Skill group 1', 'Category', 'Math 2'],
      ['Languages', 'Section 1', /^Title/, 'Languages 2'],
    ] as const) {
      const form = await editEntry(title, legend);
      await user.type(within(form).getByRole('textbox', { name: field }), ' 2');
      await user.click(within(form).getByRole('button', { name: 'Done' }));
      expect(screen.queryByRole('group', { name: legend }), legend).not.toBeInTheDocument();
      expect(screen.getByRole('heading', { level: 3, name: renamed })).toBeInTheDocument();
    }
    expect(api.saveProfile).not.toHaveBeenCalled();
    await user.click(screen.getByRole('button', { name: 'Save profile' }));
    expect(lastSaved().experiences[0]?.company).toBe('Babbage & Co 2');
    expect(lastSaved().sections[0]?.title).toBe('Languages 2');
  });

  it('R113: Done stays open on a date it can’t read', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    await openTab('Experiences');
    const form = await editEntry(JOB, 'Experience 1');
    const end = within(form).getByLabelText(/end/i);
    await user.clear(end);
    await user.type(end, '1843/09');
    await user.click(within(form).getByRole('button', { name: 'Done' }));
    expect(end).toHaveFocus();
    expect(screen.getByRole('button', { name: 'Save profile' })).toBeDisabled();
  });

  it('R113: Done adds a tag that was typed but not added', async () => {
    render(ProfileView);
    await openTab('Experiences');
    const form = await editEntry(JOB, 'Experience 1');
    await userEvent.type(within(form).getByRole('textbox', { name: /^New tag/ }), 'Sales');
    await userEvent.click(within(form).getByRole('button', { name: 'Done' }));
    expect(screen.queryByRole('group', { name: 'Experience 1' })).not.toBeInTheDocument();
    expect(screen.getByText(/Tags: Sales$/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: /save profile/i }));
    expect(lastSaved().experiences[0]?.tags).toEqual(['Sales']);
  });

  it('R113: Done stays open on a tag it can’t add, until the tag is cleared', async () => {
    const full = stored();
    full.projects = [{ id: 'p1', name: 'Engine', description: '', technologies: [], link: '', details: [], tags: ['A', 'B', 'C', 'D'] }];
    api.getProfile.mockResolvedValue(full);
    render(ProfileView);
    await openTab('Experiences');
    const form = await editEntry(JOB, 'Experience 1');
    const tag = within(form).getByRole('textbox', { name: /^New tag/ });
    await userEvent.type(tag, 'Sales');
    await userEvent.click(within(form).getByRole('button', { name: 'Done' }));
    expect(tag).toHaveFocus();
    expect(tag).toHaveValue('Sales');
    expect(within(form).getByRole('alert')).toHaveTextContent(/at most 4 tags/);

    await userEvent.clear(tag);
    await userEvent.click(within(form).getByRole('button', { name: 'Done' }));
    expect(screen.queryByRole('group', { name: 'Experience 1' })).not.toBeInTheDocument();
  });

  it('R113: a refused save names the entry as its row does', async () => {
    api.saveProfile.mockRejectedValue('Experience 1: the end date is before the start date');
    render(ProfileView);
    await openTab('Experiences');
    await userEvent.click(screen.getByRole('button', { name: 'Add a job' }));
    await userEvent.click(screen.getByRole('button', { name: /save profile/i }));
    expect(await screen.findByText(`Experience 1 (${JOB}): the end date is before the start date`)).toBeInTheDocument();
  });

  it('R113: Add opens the new entry’s form, and only that one', async () => {
    const user = userEvent.setup();
    render(ProfileView);
    await openTab('Experiences');
    for (const [add, legend] of [
      ['Add a job', 'Experience 2'],
      ['Add a school', 'Education 2'],
      ['Add a project', 'Project 2'],
      ['Add research', 'Research 2'],
      ['Add a skill group', 'Skill group 2'],
      ['Add a section', 'Section 2'],
    ] as const) {
      await user.click(screen.getByRole('button', { name: add }));
      const form = screen.getByRole('group', { name: legend });
      expect(form).toContainElement(document.activeElement as HTMLElement);
      expect(screen.getAllByRole('button', { name: 'Done' })).toHaveLength(1);
      // Left blank, it's called by its place.
      await user.click(within(form).getByRole('button', { name: 'Done' }));
      expect(screen.getByRole('heading', { level: 3, name: legend })).toBeInTheDocument();
    }
  });
});
