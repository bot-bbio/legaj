import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  Applied,
  LetterTemplate,
  OnboardingState,
  Profile,
  ReRead,
  ResumeFileView,
  ResumeImport,
  SaveFolder,
  SaveFolderPick,
  SectionChoice,
  SectionCompare,
  SettingsView,
  StepID,
} from '../../lib/api';

vi.mock('../../lib/events', () => ({ onEntityChanged: () => () => {} }));

const emptyProfile = (): Profile => ({
  fullName: '', email: '', phone: '', location: '', headline: '', targetRole: '', summary: '',
  linkedIn: '', gitHub: '', website: '',
  links: [], experiences: [], education: [], projects: [], research: [], skills: [], sections: [],
});
const parsed = (): Profile => ({
  ...emptyProfile(),
  fullName: 'Ada Lovelace',
  email: 'ada@example.com',
  experiences: [
    { id: '', company: 'Babbage & Co', title: 'Analyst', location: '', start: { year: 1842, month: 1 }, end: { year: 1843, month: 9 }, current: false, bullets: [], tags: [] },
  ],
});
const STEPS: readonly StepID[] = ['key', 'folder', 'resume', 'profile', 'letter', 'clipper'];
const state = (finished: boolean, done: readonly StepID[] = []): OnboardingState => ({
  finished,
  steps: STEPS.map((id) => ({ id, done: done.includes(id) })),
});
const fresh = (): OnboardingState => state(false);

const cv: ResumeFileView = { id: 1, fileName: 'cv.pdf', sizeBytes: 10, uploadedAt: '2026-11-01T09:00:00Z' };
const noResume: ResumeFileView = { id: 0, fileName: '', sizeBytes: 0, uploadedAt: '' };
const section = (id: string, d: SectionChoice): SectionCompare => ({ id, list: id !== 'about', edited: false, same: false, default: d });
const SECTIONS = ['about', 'links', 'experience', 'education', 'projects', 'skills', 'sections'];
const reading = (empty: boolean): ReRead => ({
  file: cv,
  parseError: '',
  draft: parsed(),
  issues: [],
  empty,
  sections: SECTIONS.map((id) => section(id, empty ? 'new' : 'now')),
});
const failedRead = (): ReRead => ({
  file: cv,
  parseError: 'Gemini’s reading of your resume didn’t pass LeGaJ’s checks.',
  draft: emptyProfile(),
  issues: [],
  empty: true,
  sections: [],
});
const DOCS = 'C:\\Users\\ada\\Documents\\LeGaJ';
const folder = (chosen: boolean, path = DOCS): SaveFolder => ({ path, chosen, synced: '' });

let savedProfile: Profile = emptyProfile();
const api = {
  // Letter style's focus answers (R83), nothing saved yet.
  letterPrefs: vi.fn(() =>
    Promise.resolve({ count: 2, emphasis: [], keySkills: [], emphasisGone: false, roles: [], skills: [] }),
  ),
  startup: vi.fn(() => Promise.resolve({ kind: 'ready', movedAside: '', backups: [], message: '' })),
  onboardingState: vi.fn<() => Promise<OnboardingState>>(),
  saveKeyAndTest: vi.fn(() => Promise.resolve({ verified: true, message: 'Key works.' })),
  finishOnboarding: vi.fn(() => Promise.resolve()),
  fillInByHand: vi.fn(() => Promise.resolve()),
  exportResume: vi.fn((useAsCurrent: boolean) =>
    Promise.resolve({ path: `${DOCS}\\Resumes\\Ada Lovelace - Resume.pdf`, current: useAsCurrent }),
  ),
  getProfile: vi.fn(() => Promise.resolve(savedProfile)),
  currentResume: vi.fn<() => Promise<ResumeFileView>>(),
  uploadNewResume: vi.fn<() => Promise<ResumeImport>>(),
  reReadResume: vi.fn<() => Promise<ReRead>>(),
  applyReRead: vi.fn<(d: Profile, c: Record<string, SectionChoice>) => Promise<Applied>>(),
  saveReadProfile: vi.fn((p: Profile) => {
    savedProfile = p;
    return Promise.resolve(p);
  }),
  saveProfile: vi.fn((p: Profile) => {
    savedProfile = p;
    return Promise.resolve(p);
  }),
  saveFolder: vi.fn<() => Promise<SaveFolder>>(),
  pickSaveFolder: vi.fn<() => Promise<SaveFolderPick>>(),
  chooseSaveFolder: vi.fn((path: string) => Promise.resolve(folder(true, path))),
  letterMove: vi.fn(() => Promise.resolve({ moved: 0, failed: [] })),
  letterTemplate: vi.fn((): Promise<LetterTemplate> => Promise.resolve({ source: 'builtin', text: 'Dear {{hiring_manager}},' })),
  // The shell's Theme reads the appearance from the settings (R76).
  getSettings: vi.fn(
    (): Promise<SettingsView> =>
      Promise.resolve({
        settings: {
          models: [],
          skipReview: false,
          defaultMaterials: 'letter',
          followUpDays: 7,
          updateCheck: true,
          appearance: 'system',
        },
        key: { saved: true, masked: '••••WXYZ' },
      }),
  ),
  clipStatus: vi.fn(() => Promise.resolve({ running: true, port: 47123, needsReinstall: false, message: '' })),
  copyText: vi.fn(() => Promise.resolve()),
  // Settings' About shows the version.
  version: vi.fn(() => Promise.resolve('3.0.0')),
};
vi.mock('../../lib/api', () => ({ api }));

const { default: App } = await import('../../App.svelte');
const { closeWizard } = await import('../../lib/stores/onboarding');

const stepHeading = (): HTMLElement => screen.getByRole('heading', { level: 2 });
const progress = (): HTMLElement => screen.getByRole('list', { name: 'Setup steps' });
const goTo = async (label: string): Promise<void> => {
  await userEvent.click(within(progress()).getByRole('button', { name: label }));
};

describe('R65 setup wizard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    closeWizard(); // UI state outlives a component; reset it between tests
    savedProfile = emptyProfile();
    api.onboardingState.mockResolvedValue(fresh());
    api.currentResume.mockResolvedValue(noResume);
    api.saveFolder.mockResolvedValue(folder(false));
  });

  it('opens on first run at Welcome: what LeGaJ does, and the AI disclaimer', async () => {
    render(App);
    expect(await screen.findByRole('heading', { name: /set up legaj/i })).toBeInTheDocument();
    expect(stepHeading()).toHaveTextContent('Welcome to LeGaJ');
    const disclaimer = screen.getByRole('complementary', { name: 'AI disclaimer' });
    expect(disclaimer).toHaveTextContent(/prompt injection/i);
    expect(disclaimer).toHaveTextContent(/never sends or submits anything for you/i);
    expect(disclaimer).toHaveTextContent(/own risk/i);
    expect(screen.queryByRole('navigation', { name: 'Main' })).not.toBeInTheDocument();
  });

  it('steps come in order: Welcome, Gemini key, Save folder, Resume, Review profile, Letter style, Clipper', async () => {
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    const labels = within(progress()).getAllByRole('button').map((b) => b.textContent.trim());
    expect(labels).toEqual(['Welcome', 'Gemini key', 'Save folder', 'Resume', 'Review profile', 'Letter style', 'Clipper']);
    expect(within(progress()).getByRole('button', { current: 'step' })).toHaveTextContent('Welcome');
  });

  it('the key step shows the free-tier data-use disclosure', async () => {
    render(App);
    await userEvent.click(await screen.findByRole('button', { name: 'Get started' }));
    const notice = screen.getByText(/how your data is used/i).closest('aside');
    expect(notice).toHaveTextContent(/free tier/i);
    expect(notice).toHaveTextContent(/human reviewers may read it/i);
    expect(notice).toHaveTextContent(/paid tier/i);
  });

  it('key input has autocomplete off and is cleared after submit', async () => {
    render(App);
    await userEvent.click(await screen.findByRole('button', { name: 'Get started' }));
    const input = screen.getByLabelText(/gemini api key/i);
    expect(input).toHaveAttribute('autocomplete', 'off');
    await userEvent.type(input, 'AIzaSyD-SENTINEL-KEY-0123456789abcd');
    await userEvent.click(screen.getByRole('button', { name: /save and test/i }));
    expect(api.saveKeyAndTest).toHaveBeenCalledWith('AIzaSyD-SENTINEL-KEY-0123456789abcd');
    expect(input).toHaveValue('');
    expect(await screen.findByText('Key works.')).toBeInTheDocument();
  });

  it('Skip skips only the step it is on, leaving a resumable checklist', async () => {
    render(App);
    await userEvent.click(await screen.findByRole('button', { name: 'Get started' }));
    const skip = async (next: string): Promise<void> => {
      await userEvent.click(await screen.findByRole('button', { name: /skip for now/i }));
      expect(await screen.findByRole('heading', { level: 2, name: next })).toBeInTheDocument();
    };
    await skip('Choose where LeGaJ saves your documents');
    await skip('Add your resume');
    await skip('Check your profile');
    await skip('Your letter style');
    await skip('Clip jobs from your browser');
    // Nothing a skipped step would have done happened.
    expect(api.saveKeyAndTest).not.toHaveBeenCalled();
    expect(api.chooseSaveFolder).not.toHaveBeenCalled();
    expect(api.uploadNewResume).not.toHaveBeenCalled();
    expect(api.fillInByHand).not.toHaveBeenCalled();
    expect(api.saveProfile).not.toHaveBeenCalled();
    expect(api.finishOnboarding).not.toHaveBeenCalled();

    // As the backend does, finishing counts the clipper step done (R102).
    api.finishOnboarding.mockImplementationOnce(() => {
      api.onboardingState.mockResolvedValue(state(true, ['clipper']));
      return Promise.resolve();
    });
    await userEvent.click(screen.getByRole('button', { name: /finish/i }));
    expect(api.finishOnboarding).toHaveBeenCalledTimes(1);
    const checklist = await screen.findByRole('complementary', { name: /finish setting up/i });
    const items = within(checklist).getAllByRole('button').map((b) => b.textContent.trim());
    expect(items).toEqual([
      'Add your Gemini API key',
      'Choose your save folder',
      'Upload your resume',
      'Check your profile',
      'Choose your letter style',
    ]);

    // Resuming opens the wizard at that step.
    await userEvent.click(within(checklist).getByRole('button', { name: /upload your resume/i }));
    expect(await screen.findByRole('button', { name: /choose resume file/i })).toBeInTheDocument();
  });

  it('R102: finishing the wizard marks the clipper step done', async () => {
    api.onboardingState.mockResolvedValue(state(false, ['key', 'folder', 'resume', 'profile', 'letter']));
    // The backend counts the clipper step done once the wizard is finished.
    api.finishOnboarding.mockImplementationOnce(() => {
      api.onboardingState.mockResolvedValue(state(true, STEPS));
      return Promise.resolve();
    });
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Clipper');
    expect(document.body.textContent).not.toMatch(/setup checklist|first clip/i);
    await userEvent.click(screen.getByRole('button', { name: /finish/i }));
    // Home opens with the state as it is now: nothing is left to set up.
    expect(await screen.findByRole('heading', { level: 1, name: "Let's get a job!" })).toBeInTheDocument();
    expect(api.onboardingState.mock.calls.length).toBeGreaterThanOrEqual(2);
    expect(screen.queryByRole('complementary', { name: /finish setting up/i })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Install the clipper' })).toBeNull();
  });

  it('the clipper step offers the real bookmarklet (R18)', async () => {
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Clipper');
    const link = await screen.findByRole('link', { name: /clip to legaj/i });
    expect(decodeURIComponent(link.getAttribute('href') ?? '')).toContain('http://127.0.0.1:47123');
    expect(screen.getByRole('button', { name: /finish/i })).toBeInTheDocument();
  });

  it('"Run setup again" on Home opens at Welcome with every step available, done or not', async () => {
    api.onboardingState.mockResolvedValue(state(true, STEPS));
    render(App);
    await screen.findByRole('navigation', { name: 'Main' });
    await userEvent.click(await screen.findByRole('button', { name: 'Run setup again' }));
    expect(await screen.findByRole('heading', { level: 2, name: 'Welcome to LeGaJ' })).toBeInTheDocument();

    await goTo('Resume');
    expect(await screen.findByRole('heading', { level: 2, name: 'Add your resume' })).toBeInTheDocument();
    await goTo('Gemini key');
    // A saved key lets the step move on without a new one.
    expect(screen.getByRole('button', { name: 'Next' })).toBeEnabled();
  });

  it('"Run setup again" in Settings opens at Welcome', async () => {
    api.onboardingState.mockResolvedValue(state(true, STEPS));
    render(App);
    const nav = await screen.findByRole('navigation', { name: 'Main' });
    await userEvent.click(within(nav).getByRole('button', { name: 'Settings' }));
    await userEvent.click(await screen.findByRole('button', { name: 'Run setup again' }));
    expect(await screen.findByRole('heading', { level: 2, name: 'Welcome to LeGaJ' })).toBeInTheDocument();
  });

  it('the save folder step offers the default, refuses a folder LeGaJ can’t write, and warns of cloud sync (R54)', async () => {
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Save folder');
    expect(await screen.findByText(DOCS)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled();

    api.pickSaveFolder.mockResolvedValueOnce({
      cancelled: false,
      current: false,
      check: { path: 'C:\\Windows', ok: false, reason: 'LeGaJ can’t save files in C:\\Windows.', synced: '', exists: true },
    });
    await userEvent.click(screen.getByRole('button', { name: 'Change…' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('LeGaJ can’t save files in C:\\Windows.');
    expect(screen.getByRole('button', { name: 'Use this folder' })).toBeDisabled();

    const cloud = 'C:\\Users\\ada\\OneDrive\\LeGaJ';
    api.pickSaveFolder.mockResolvedValueOnce({
      cancelled: false,
      current: false,
      check: { path: cloud, ok: true, reason: '', synced: 'OneDrive', exists: false },
    });
    await userEvent.click(screen.getByRole('button', { name: 'Change…' }));
    expect(await screen.findByRole('note')).toHaveTextContent('This folder syncs to OneDrive.');
    expect(api.chooseSaveFolder).not.toHaveBeenCalled();

    await userEvent.click(screen.getByRole('button', { name: 'Use this folder' }));
    expect(api.chooseSaveFolder).toHaveBeenCalledWith(cloud);
    expect(await screen.findByRole('status')).toHaveTextContent(`LeGaJ saves your documents in ${cloud}.`);
    expect(screen.getByRole('button', { name: 'Next' })).toBeEnabled();
  });

  it('R101: the step says LeGaJ makes a LeGaJ folder, and the picker shows Saves to: before confirming', async () => {
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Save folder');
    expect(
      await screen.findByText(
        'LeGaJ makes a LeGaJ folder here, with Cover Letters, Resumes and Old Docs inside it, and never touches your own files.',
        { exact: false },
      ),
    ).toBeInTheDocument();
    expect(await screen.findByText(DOCS)).toBeInTheDocument();
    expect(screen.getByText('Saves to:')).toBeInTheDocument();

    const picked = 'D:\\Jobs\\LeGaJ';
    api.pickSaveFolder.mockResolvedValueOnce({
      cancelled: false,
      current: false,
      check: { path: picked, ok: true, reason: '', synced: '', exists: false },
    });
    await userEvent.click(screen.getByRole('button', { name: 'Change…' }));
    const line = (await screen.findByText(picked)).closest('p');
    expect(line).toHaveTextContent(`Saves to: ${picked}`);
    expect(api.chooseSaveFolder).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: 'Use this folder' }));
    expect(api.chooseSaveFolder).toHaveBeenCalledWith(picked);
  });

  it('with an empty profile, a read goes straight to its check and saves with its baseline (R64)', async () => {
    api.uploadNewResume.mockResolvedValue({ cancelled: false, file: cv, draft: emptyProfile(), issues: [], parseError: '' });
    api.reReadResume.mockResolvedValue(reading(true));
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Resume');
    await userEvent.click(await screen.findByRole('button', { name: /choose resume file/i }));
    expect(api.reReadResume).toHaveBeenCalledTimes(1);
    await userEvent.click(await screen.findByRole('button', { name: 'Save to profile' }));
    expect(api.saveReadProfile).toHaveBeenCalledWith(expect.objectContaining({ fullName: 'Ada Lovelace' }), parsed());
    expect(api.saveProfile).not.toHaveBeenCalled();
    expect(await screen.findByRole('heading', { level: 2, name: 'Check your profile' })).toBeInTheDocument();
  });

  it('with a filled profile, the read is compared section by section, never a straight replace (P-F8)', async () => {
    savedProfile = { ...emptyProfile(), fullName: 'Ada Lovelace', summary: 'Hand-written summary.', targetRole: 'Junior Data Engineer' };
    const merged: Profile = { ...savedProfile, experiences: parsed().experiences };
    api.currentResume.mockResolvedValue(cv);
    api.reReadResume.mockResolvedValue(reading(false));
    api.applyReRead.mockResolvedValue({ profile: merged, issues: [] });
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Resume');
    expect(await screen.findByText('cv.pdf')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Read it into my profile' }));

    expect(await screen.findByRole('radiogroup', { name: 'About you: keep' })).toBeInTheDocument();
    expect(api.saveReadProfile).not.toHaveBeenCalled();
    expect(api.saveProfile).not.toHaveBeenCalled();
    await userEvent.click(within(screen.getByRole('radiogroup', { name: 'Experience: keep' })).getByRole('radio', { name: /^New:/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Check the result' }));
    expect(api.applyReRead).toHaveBeenCalledWith(parsed(), expect.objectContaining({ about: 'now', experience: 'new' }));
    await userEvent.click(await screen.findByRole('button', { name: 'Save to profile' }));
    expect(api.saveReadProfile).toHaveBeenCalledWith(merged, parsed());
    expect(await screen.findByRole('heading', { level: 2, name: 'Check your profile' })).toBeInTheDocument();
  });

  it('the resume step stays pending after a failed read (2026-11-08)', async () => {
    api.uploadNewResume.mockResolvedValue({ cancelled: false, file: cv, draft: emptyProfile(), issues: [], parseError: '' });
    api.reReadResume.mockResolvedValue(failedRead());
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Resume');
    await userEvent.click(await screen.findByRole('button', { name: /choose resume file/i }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/didn.t pass/i);

    // Try again reads the stored file once more.
    api.reReadResume.mockResolvedValueOnce(failedRead());
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));
    await vi.waitFor(() => expect(api.reReadResume).toHaveBeenCalledTimes(2));

    // Cancel stays on the step, with the stored file and the way on.
    await userEvent.click(await screen.findByRole('button', { name: 'Cancel' }));
    expect(screen.getByRole('heading', { level: 2, name: 'Add your resume' })).toBeInTheDocument();
    expect(screen.getByText('cv.pdf')).toBeInTheDocument();
    expect(api.saveReadProfile).not.toHaveBeenCalled();
    expect(api.fillInByHand).not.toHaveBeenCalled();
    expect(within(progress()).getByRole('button', { current: 'step' })).toHaveTextContent('Resume');
  });

  it('“Fill in my profile by hand” completes the resume step and moves on', async () => {
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Resume');
    await userEvent.click(await screen.findByRole('button', { name: 'Fill in my profile by hand' }));
    expect(api.fillInByHand).toHaveBeenCalledTimes(1);
    expect(await screen.findByRole('heading', { level: 2, name: 'Check your profile' })).toBeInTheDocument();
    expect(api.reReadResume).not.toHaveBeenCalled();
  });

  it('R104: build from your profile opens fill-in-by-hand', async () => {
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Resume');
    expect(await screen.findByText(/No resume\?/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Build one from your profile' }));
    expect(api.fillInByHand).toHaveBeenCalledTimes(1);
    expect(await screen.findByRole('heading', { level: 2, name: 'Check your profile' })).toBeInTheDocument();
    expect(api.reReadResume).not.toHaveBeenCalled();
  });

  it('R104: the review step offers Export as PDF and saves first', async () => {
    savedProfile = parsed();
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Review profile');
    await userEvent.type(await screen.findByLabelText(/target role/i), 'Data Engineer');
    await userEvent.click(screen.getByRole('button', { name: 'Export as PDF' }));
    expect(await screen.findByText(`Saved to ${DOCS}\\Resumes\\Ada Lovelace - Resume.pdf.`, { exact: false })).toBeInTheDocument();
    expect(api.saveProfile).toHaveBeenCalledWith(expect.objectContaining({ fullName: 'Ada Lovelace', targetRole: 'Data Engineer' }));
    expect(api.exportResume).toHaveBeenCalledTimes(1);
    const saved = api.saveProfile.mock.invocationCallOrder[0] ?? Infinity;
    const exported = api.exportResume.mock.invocationCallOrder[0] ?? -Infinity;
    expect(saved).toBeLessThan(exported);
    // Exporting doesn't move on: Save profile does.
    expect(stepHeading()).toHaveTextContent('Check your profile');
  });

  it('R104: with no save folder, the review step’s export leads to the save folder step', async () => {
    savedProfile = parsed();
    api.exportResume.mockRejectedValueOnce('Choose a save folder first.');
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Review profile');
    await userEvent.click(await screen.findByRole('button', { name: 'Export as PDF' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Choose a save folder first.');
    await userEvent.click(await screen.findByRole('button', { name: 'Choose a save folder' }));
    expect(stepHeading()).toHaveTextContent('Choose where LeGaJ saves your documents');
  });

  it('the letter style step moves on once a style is saved (R71)', async () => {
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Letter style');
    expect(await screen.findByRole('heading', { level: 2, name: 'Your letter style' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled();
  });

  it('a letter style saved before lets the step move on', async () => {
    api.onboardingState.mockResolvedValue(state(false, ['letter']));
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Letter style');
    expect(await screen.findByRole('button', { name: 'Next' })).toBeEnabled();
  });

  it('Finish lands on Home (R44), and Profile shows the profile without a reload, the target role as entered (U1)', async () => {
    const reload = vi.fn();
    Object.defineProperty(window, 'location', { value: { ...window.location, reload }, configurable: true });
    savedProfile = parsed();
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Review profile');

    const role = await screen.findByLabelText(/target role/i);
    await userEvent.type(role, 'Junior Data Engineer (remote)');
    expect(screen.getByDisplayValue('Ada Lovelace')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: /save profile/i }));
    expect(api.saveProfile).toHaveBeenCalledWith(expect.objectContaining({ fullName: 'Ada Lovelace', targetRole: 'Junior Data Engineer (remote)' }));

    await goTo('Clipper');
    await userEvent.click(await screen.findByRole('button', { name: /finish/i }));
    const nav = await screen.findByRole('navigation', { name: 'Main' });
    expect(within(nav).getByRole('button', { current: 'page' })).toHaveTextContent('Home');
    await userEvent.click(within(nav).getByRole('button', { name: 'Profile' }));
    expect(await screen.findByDisplayValue('Ada Lovelace')).toBeInTheDocument();
    expect(screen.getByDisplayValue('Junior Data Engineer (remote)')).toBeInTheDocument();
    expect(reload).not.toHaveBeenCalled();
  });

  it('the profile step shows the named links and saves them, a web address only (R59, G3-S1A-1)', async () => {
    savedProfile = { ...parsed(), linkedIn: 'https://www.linkedin.com/in/ada', website: 'https://ada.example.com' };
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Review profile');

    expect(await screen.findByLabelText('LinkedIn')).toHaveValue('https://www.linkedin.com/in/ada');
    expect(screen.getByLabelText('Portfolio or website')).toHaveValue('https://ada.example.com');
    const gitHub = screen.getByLabelText('GitHub');
    expect(gitHub).toHaveValue('');
    await userEvent.type(gitHub, 'github.com/ada');
    expect(screen.getByRole('button', { name: /save profile/i })).toBeDisabled();
    await userEvent.clear(gitHub);
    await userEvent.type(gitHub, 'https://github.com/ada');
    await userEvent.click(screen.getByRole('button', { name: /save profile/i }));
    expect(api.saveProfile).toHaveBeenCalledWith(
      expect.objectContaining({ linkedIn: 'https://www.linkedin.com/in/ada', gitHub: 'https://github.com/ada', website: 'https://ada.example.com' }),
    );
  });

  it('the profile step says why when the saved profile can’t be read', async () => {
    api.getProfile.mockRejectedValueOnce('LeGaJ couldn’t read your profile.');
    render(App);
    await screen.findByRole('heading', { name: /set up legaj/i });
    await goTo('Review profile');
    expect(await screen.findByRole('alert')).toHaveTextContent('LeGaJ couldn’t read your profile.');
  });

  it('does not open when setup was already finished', async () => {
    api.onboardingState.mockResolvedValue({ ...fresh(), finished: true });
    render(App);
    expect(await screen.findByRole('navigation', { name: 'Main' })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: /set up legaj/i })).not.toBeInTheDocument();
  });
});
