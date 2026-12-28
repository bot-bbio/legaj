import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { OnboardingState } from './lib/api';

// Setup is done unless a test says otherwise.
const allDone = (): OnboardingState => ({
  finished: true,
  steps: ['key', 'resume', 'profile', 'clipper'].map((id) => ({ id, done: true })),
});
const onboardingState = vi.hoisted(() => vi.fn<() => Promise<OnboardingState>>());

// The views behind the nav load their own data; give them empty answers.
vi.mock('./lib/events', () => ({ onEntityChanged: () => () => {} }));
vi.mock('./lib/api', () => ({
  api: {
    startup: () => Promise.resolve({ kind: 'ready', movedAside: '', backups: [], message: '' }),
    onboardingState,
    clipStatus: () => Promise.resolve({ running: true, port: 47123, needsReinstall: true, message: '' }),
    setWindowTheme: () => undefined,
    currentResume: () => Promise.resolve({ id: 0, fileName: '', sizeBytes: 0, uploadedAt: '' }),
    getProfile: () =>
      Promise.resolve({
        fullName: '', email: '', phone: '', location: '', headline: '', targetRole: '', summary: '',
        linkedIn: '', gitHub: '', website: '',
        links: [], experiences: [], education: [], projects: [], research: [], skills: [], sections: [],
      }),
    getSettings: () =>
      Promise.resolve({
        settings: { models: [], skipReview: false, defaultMaterials: 'letter', followUpDays: 7, updateCheck: true, startWithWindows: false, appearance: 'dark' },
        key: { saved: false, masked: '' },
      }),
    // Settings' Models and Save folder sections read these (R80).
    models: () => Promise.resolve({ models: [], order: [] }),
    saveFolder: () => Promise.resolve({ path: 'C:\\Users\\ada\\Documents\\LeGaJ', chosen: true, synced: '' }),
    letterMove: () => Promise.resolve({ moved: 0, failed: [] }),
    // Profile's letter style reads these (R83).
    letterPrefs: () =>
      Promise.resolve({ count: 2, emphasis: [], keySkills: [], emphasisGone: false, roles: [], skills: [] }),
    letterTemplate: () => Promise.resolve({ source: 'builtin', text: 'Dear {{hiring_manager}},' }),
  },
}));

const { default: App } = await import('./App.svelte');
const { navigate } = await import('./lib/stores/route');

beforeEach(() => {
  onboardingState.mockResolvedValue(allDone());
});

async function mainNav(): Promise<HTMLElement> {
  render(App);
  return screen.findByRole('navigation', { name: 'Main' });
}

describe('R44 navigation', () => {
  it('the top bar holds exactly the seven tabs, in order', async () => {
    const nav = await mainNav();
    const labels = within(nav)
      .getAllByRole('button')
      .map((button) => button.textContent.trim());
    // Hard-coded on purpose: the test must not import the list it checks.
    expect(labels).toEqual(['Home', 'Pipeline', 'Interviews', 'Files', 'Profile', 'Settings', 'Help']);
  });

  it('Home is the current tab on start', async () => {
    const nav = await mainNav();
    const current = within(nav).getByRole('button', { current: 'page' });
    expect(current).toHaveTextContent('Home');
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent("Let's get a job!");
  });

  it('the tabs sit in the bar at the top; there is no sidebar', async () => {
    const nav = await mainNav();
    expect(screen.getByRole('banner')).toContainElement(nav);
    expect(screen.getAllByRole('navigation')).toHaveLength(1);
    expect(screen.queryByRole('complementary')).toBeNull();
  });

  it('Interviews shows the follow-ups under it', async () => {
    const nav = await mainNav();
    await userEvent.click(within(nav).getByRole('button', { name: 'Interviews' }));
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Interviews');
    const sections = screen.getByRole('tablist', { name: 'Interviews sections' });
    expect(within(sections).getByRole('tab', { name: /^Follow-ups/ })).toBeInTheDocument();
  });

  it('Files and Help open their own views', async () => {
    const nav = await mainNav();
    for (const tab of ['Files', 'Help']) {
      await userEvent.click(within(nav).getByRole('button', { name: tab }));
      expect(await screen.findByRole('heading', { level: 1, name: tab })).toBeInTheDocument();
    }
  });

  it('switches the view when a section is chosen', async () => {
    const nav = await mainNav();
    await userEvent.click(within(nav).getByRole('button', { name: 'Interviews' }));
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Interviews');
    expect(within(nav).getByRole('button', { current: 'page' })).toHaveTextContent('Interviews');
  });
});

describe('R102 setup checklist', () => {
  it('R102: the checklist shows on Home and on no other tab', async () => {
    onboardingState.mockResolvedValue({
      finished: true,
      steps: [
        { id: 'key', done: true },
        { id: 'letter', done: false },
      ],
    });
    navigate('home');
    const nav = await mainNav();
    const checklist = (): HTMLElement | null => screen.queryByRole('complementary', { name: 'Finish setting up' });
    await vi.waitFor(() => expect(checklist()).toBeInTheDocument());
    expect(checklist()).toHaveTextContent('Choose your letter style');
    for (const tab of ['Pipeline', 'Interviews', 'Files', 'Profile', 'Settings', 'Help']) {
      await userEvent.click(within(nav).getByRole('button', { name: tab }));
      expect(within(nav).getByRole('button', { current: 'page' })).toHaveTextContent(tab);
      expect(checklist()).toBeNull();
    }
    await userEvent.click(within(nav).getByRole('button', { name: 'Home' }));
    expect(checklist()).toBeInTheDocument();
  });
});

describe('R18 clipper banner in the shell', () => {
  it('leads from the banner to the install page', async () => {
    await mainNav();
    await userEvent.click(await screen.findByRole('button', { name: /reinstall bookmarklet/i }));
    expect(await screen.findByRole('link', { name: /clip to legaj/i })).toBeInTheDocument();
  });
});

describe('R108 one look in 3.0', () => {
  it('shows Daylight although Dark is saved (D120)', async () => {
    delete document.documentElement.dataset.theme;
    await mainNav();
    await vi.waitFor(() => expect(document.documentElement.dataset.theme).toBe('light'));
  });
});
