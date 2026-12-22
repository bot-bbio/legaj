import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

// The views behind the nav load their own data; give them empty answers.
vi.mock('./lib/events', () => ({ onEntityChanged: () => () => {} }));
vi.mock('./lib/api', () => ({
  api: {
    startup: () => Promise.resolve({ kind: 'ready', movedAside: '', backups: [], message: '' }),
    onboardingState: () =>
      Promise.resolve({
        finished: true,
        steps: ['key', 'resume', 'profile', 'clipper'].map((id) => ({ id, done: true })),
      }),
    clipStatus: () => Promise.resolve({ running: true, port: 47123, needsReinstall: true, message: '' }),
    setWindowTheme: () => undefined,
    currentResume: () => Promise.resolve({ id: 0, fileName: '', sizeBytes: 0, uploadedAt: '' }),
    getProfile: () =>
      Promise.resolve({
        fullName: '', email: '', phone: '', location: '', headline: '', targetRole: '', summary: '',
        links: [], experiences: [], education: [], skills: [],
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
  },
}));

const { default: App } = await import('./App.svelte');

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

describe('R18 clipper banner in the shell', () => {
  it('leads from the banner to the install page', async () => {
    await mainNav();
    await userEvent.click(await screen.findByRole('button', { name: /reinstall bookmarklet/i }));
    expect(await screen.findByRole('link', { name: /clip to legaj/i })).toBeInTheDocument();
  });
});

describe('R76 appearance', () => {
  it('the saved appearance takes over once the database is ready', async () => {
    delete document.documentElement.dataset.theme;
    await mainNav();
    await vi.waitFor(() => expect(document.documentElement.dataset.theme).toBe('dark'));
  });
});
