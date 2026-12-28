import { render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ClipStatus, LetterMove, ModelsView, SaveFolder, SaveFolderPick, Settings, SettingsView } from '../lib/api';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

const base: Settings = {
  models: [],
  skipReview: false,
  defaultMaterials: 'letter',
  followUpDays: 7,
  updateCheck: true,
  appearance: 'system',
};
const view = (saved: boolean): SettingsView => ({
  settings: { ...base },
  key: { saved, masked: saved ? '••••WXYZ' : '' },
});

const api = {
  getSettings: vi.fn<() => Promise<SettingsView>>(),
  saveSettings: vi.fn<(s: Settings) => Promise<SettingsView>>(),
  saveApiKey: vi.fn<(k: string) => Promise<void>>(),
  removeApiKey: vi.fn<() => Promise<void>>(),
  clipStatus: vi.fn<() => Promise<ClipStatus>>(() =>
    Promise.resolve({ running: true, port: 47123, needsReinstall: false, message: '' }),
  ),
  copyText: vi.fn<(text: string) => Promise<void>>(),
  setWindowTheme: vi.fn<(a: string) => void>(),
  models: vi.fn<() => Promise<ModelsView>>(() =>
    Promise.resolve({ models: [{ id: 'gemini-3.5-flash-lite', displayName: 'Gemini 3.5 Flash-Lite' }], order: ['gemini-3.5-flash-lite'] }),
  ),
  saveFolder: vi.fn<() => Promise<SaveFolder>>(() =>
    Promise.resolve({ path: 'C:\\Users\\ada\\Documents\\LeGaJ', chosen: true, synced: '' }),
  ),
  showSaveFolder: vi.fn<() => Promise<void>>(() => Promise.resolve()),
  pickSaveFolder: vi.fn<() => Promise<SaveFolderPick>>(),
  chooseSaveFolder: vi.fn<(path: string) => Promise<SaveFolder>>((path) => Promise.resolve({ path, chosen: true, synced: '' })),
  letterMove: vi.fn<() => Promise<LetterMove>>(() => Promise.resolve({ moved: 0, failed: [] })),
};
vi.mock('../lib/api', () => ({ api }));

const { default: SettingsView_ } = await import('./Settings.svelte');

const { openSettings } = await import('../lib/stores/settingsIntent');

// Replaces the empty one in vitest-setup.ts, to see where the page scrolled.
const scrolledTo: string[] = [];
Element.prototype.scrollIntoView = function (this: Element) {
  scrolledTo.push(this.id);
};

const openTab = (name: string): Promise<void> => userEvent.click(screen.getByRole('tab', { name }));
/** Renders Settings on Logistics (R112). */
async function renderLogistics(): Promise<void> {
  render(SettingsView_);
  await screen.findByRole('button', { name: 'Save settings' });
  await openTab('Logistics');
}

const SECRET = 'AIzaSyD-SENTINEL-KEY-0123456789abcdWXYZ';

describe('R4 key field', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.getSettings.mockResolvedValue(view(true));
    api.saveApiKey.mockResolvedValue();
    api.removeApiKey.mockResolvedValue();
  });

  it('shows only the mask, and the input is a password field with autocomplete off', async () => {
    await renderLogistics();
    const input = screen.getByLabelText(/new api key/i);
    expect(input).toHaveAttribute('placeholder', '••••WXYZ');
    expect(input).toHaveValue('');
    expect(input).toHaveAttribute('autocomplete', 'off');
    expect(input).toHaveAttribute('type', 'password');
    expect(document.body.textContent).not.toContain('SENTINEL');
  });

  it('Replace sends the key and clears it from the field', async () => {
    await renderLogistics();
    const input = await screen.findByLabelText(/new api key/i);
    await userEvent.type(input, SECRET);
    await userEvent.click(screen.getByRole('button', { name: /replace key/i }));

    expect(api.saveApiKey).toHaveBeenCalledWith(SECRET);
    expect(input).toHaveValue('');
  });

  it('clears the key from the field even when saving fails', async () => {
    api.saveApiKey.mockRejectedValue('That doesn’t look like an API key.');
    await renderLogistics();
    const input = await screen.findByLabelText(/new api key/i);
    await userEvent.type(input, 'bad');
    await userEvent.click(screen.getByRole('button', { name: /replace key/i }));

    expect(await screen.findByText('That doesn’t look like an API key.')).toBeInTheDocument();
    expect(input).toHaveValue('');
  });

  it('Remove asks for confirmation, then calls the backend', async () => {
    await renderLogistics();
    await userEvent.click(await screen.findByRole('button', { name: /remove key/i }));
    expect(api.removeApiKey).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: /yes, remove/i }));
    expect(api.removeApiKey).toHaveBeenCalledTimes(1);
  });

  it('offers Save key (not Replace) when no key is saved', async () => {
    api.getSettings.mockResolvedValue(view(false));
    await renderLogistics();
    expect(await screen.findByText(/no key saved/i)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /save key/i })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /remove key/i })).not.toBeInTheDocument();
  });
});

describe('R37 preferences', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.getSettings.mockResolvedValue(view(true));
    api.saveSettings.mockImplementation((s) => Promise.resolve({ settings: s, key: { saved: true, masked: '••••WXYZ' } }));
  });

  it('saves edited preferences', async () => {
    render(SettingsView_);
    const days = await screen.findByLabelText(/follow up after/i);
    await userEvent.clear(days);
    await userEvent.type(days, '10');
    await userEvent.selectOptions(screen.getByLabelText(/default materials/i), 'both');
    await userEvent.click(screen.getByRole('button', { name: /save settings/i }));

    expect(api.saveSettings).toHaveBeenCalledWith({ ...base, followUpDays: 10, defaultMaterials: 'both' });
  });

  it('R102: no Start with Windows anywhere', async () => {
    render(SettingsView_);
    await screen.findByLabelText(/follow up after/i);
    expect(screen.queryByLabelText(/with windows/i)).toBeNull();
    expect(document.body.textContent).not.toMatch(/with windows|after you sign in/i);
  });

  it('Save is disabled until something changes', async () => {
    render(SettingsView_);
    expect(await screen.findByRole('button', { name: /save settings/i })).toBeDisabled();
  });
});

describe('R18 clipper in Settings', () => {
  const clip = (needsReinstall: boolean): ClipStatus => ({ running: true, port: 47123, needsReinstall, message: '' });

  beforeEach(() => {
    vi.clearAllMocks();
    api.getSettings.mockResolvedValue(view(true));
  });

  it('Reinstall bookmarklet opens the install page', async () => {
    api.clipStatus.mockResolvedValue(clip(false));
    render(SettingsView_);
    await userEvent.click(await screen.findByRole('button', { name: /reinstall bookmarklet/i }));
    const link = await screen.findByRole('link', { name: /clip to legaj/i });
    expect(decodeURIComponent(link.getAttribute('href') ?? '')).toContain('http://127.0.0.1:47123');
  });

  it('keeps it closed until asked', async () => {
    api.clipStatus.mockResolvedValue(clip(false));
    render(SettingsView_);
    await screen.findByRole('button', { name: /reinstall bookmarklet/i });
    expect(screen.queryByRole('link', { name: /clip to legaj/i })).not.toBeInTheDocument();
  });

  // The port-changed banner lands here, so the page must already be open.
  it('opens by itself when the bookmarklet needs reinstalling', async () => {
    api.clipStatus.mockResolvedValue(clip(true));
    render(SettingsView_);
    expect(await screen.findByRole('link', { name: /clip to legaj/i })).toBeInTheDocument();
  });
});

describe('R108 one look in 3.0', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.getSettings.mockResolvedValue({ ...view(true), settings: { ...base, appearance: 'dark' } });
    api.saveSettings.mockImplementation((s) => Promise.resolve({ settings: s, key: { saved: true, masked: '••••WXYZ' } }));
  });

  it('R108: no Appearance', async () => {
    render(SettingsView_);
    expect(await screen.findByRole('heading', { name: 'Preferences' })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Appearance' })).not.toBeInTheDocument();
    expect(screen.queryByRole('radio', { name: 'Dark' })).not.toBeInTheDocument();
  });

  it('R108: saving preferences keeps the stored appearance', async () => {
    render(SettingsView_);
    const days = await screen.findByLabelText(/follow up after/i);
    await userEvent.clear(days);
    await userEvent.type(days, '12');
    await userEvent.click(screen.getByRole('button', { name: /save settings/i }));
    expect(api.saveSettings).toHaveBeenLastCalledWith({ ...base, followUpDays: 12, appearance: 'dark' });
  });
});

describe('R80 Settings sections', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.getSettings.mockResolvedValue(view(true));
    api.saveSettings.mockImplementation((s) => Promise.resolve({ settings: s, key: { saved: true, masked: '••••WXYZ' } }));
  });

  it('has Models and Save folder, and the model is no longer typed in', async () => {
    await renderLogistics();
    expect(await screen.findByRole('heading', { name: 'Models' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Save folder' })).toBeInTheDocument();
    expect(await screen.findByText('LeGaJ uses Gemini 3.5 Flash-Lite now.')).toBeInTheDocument();
    expect(await screen.findByText('C:\\Users\\ada\\Documents\\LeGaJ')).toBeInTheDocument();
    expect(screen.queryByLabelText(/gemini model/i)).not.toBeInTheDocument();
  });

  it('Show in Explorer opens the save folder', async () => {
    await renderLogistics();
    await userEvent.click(await screen.findByRole('button', { name: 'Show in Explorer' }));
    expect(api.showSaveFolder).toHaveBeenCalledTimes(1);
  });

  it('a model change saves at once without an unsaved preference, which keeps the new order when saved', async () => {
    render(SettingsView_);
    const days = await screen.findByLabelText(/follow up after/i);
    await userEvent.clear(days);
    await userEvent.type(days, '10');
    await openTab('Logistics');
    await screen.findByText('LeGaJ uses Gemini 3.5 Flash-Lite now.');
    await userEvent.click(screen.getByRole('radio', { name: 'My order' }));
    const mine = [{ id: 'gemini-3.5-flash-lite', on: true }];
    expect(api.saveSettings).toHaveBeenLastCalledWith({ ...base, models: mine });

    await openTab('Basic');
    await userEvent.click(screen.getByRole('button', { name: /save settings/i }));
    expect(api.saveSettings).toHaveBeenLastCalledWith({ ...base, models: mine, followUpDays: 10 });
  });
});

describe('R56 letters that stayed in the data folder', () => {
  const locked = {
    appId: 3, company: 'Acme', role: 'Engineer', version: 2,
    reason: "It's open in another program. Close it, and LeGaJ moves it the next time it starts.",
  };

  beforeEach(() => {
    vi.clearAllMocks();
    api.getSettings.mockResolvedValue(view(true));
    api.letterMove.mockResolvedValue({ moved: 0, failed: [] });
  });

  it('lists each letter that stayed, and why', async () => {
    api.letterMove.mockResolvedValue({ moved: 4, failed: [locked] });
    await renderLogistics();
    const list = await screen.findByRole('list', { name: 'Letters still in LeGaJ’s data folder' });
    expect(list).toHaveTextContent('Acme, Engineer, version 2');
    expect(list).toHaveTextContent(locked.reason);
  });

  it('R101: a pick that is already the save folder, or inside it, changes nothing', async () => {
    const user = userEvent.setup();
    await renderLogistics();
    await screen.findByText('C:\\Users\\ada\\Documents\\LeGaJ');
    api.pickSaveFolder.mockResolvedValue({
      cancelled: false,
      current: true,
      check: { path: 'C:\\Users\\ada\\Documents\\LeGaJ', ok: true, exists: true, synced: '', reason: '' },
    });
    await user.click(screen.getByRole('button', { name: 'Change…' }));
    expect(await screen.findByText('That’s already your save folder, so nothing changes.')).toBeInTheDocument();
    expect(screen.getByText('Save folder:')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Move LeGaJ’s files here' })).not.toBeInTheDocument();
    expect(api.chooseSaveFolder).not.toHaveBeenCalled();
  });

  it('shows nothing when every letter moved, and lists the stayers after a new folder is chosen', async () => {
    const user = userEvent.setup();
    await renderLogistics();
    await screen.findByText('C:\\Users\\ada\\Documents\\LeGaJ');
    expect(api.letterMove).toHaveBeenCalled();
    expect(screen.queryByRole('list', { name: /data folder/ })).not.toBeInTheDocument();

    api.pickSaveFolder.mockResolvedValue({
      cancelled: false,
      current: false,
      check: { path: 'D:\\Jobs', ok: true, exists: true, synced: '', reason: '' },
    });
    api.letterMove.mockResolvedValue({ moved: 0, failed: [locked] });
    await user.click(screen.getByRole('button', { name: 'Change…' }));
    await user.click(await screen.findByRole('button', { name: 'Move LeGaJ’s files here' }));
    expect(api.chooseSaveFolder).toHaveBeenCalledWith('D:\\Jobs');
    expect(await screen.findByRole('list', { name: 'Letters still in LeGaJ’s data folder' })).toHaveTextContent('Acme');
  });
});

describe('R112 Settings in two tabs', () => {
  const clip = (needsReinstall: boolean): ClipStatus => ({ running: true, port: 47123, needsReinstall, message: '' });

  beforeEach(() => {
    vi.clearAllMocks();
    scrolledTo.length = 0;
    api.getSettings.mockResolvedValue(view(true));
    api.clipStatus.mockResolvedValue(clip(false));
    api.saveSettings.mockImplementation((s) => Promise.resolve({ settings: s, key: { saved: true, masked: '••••WXYZ' } }));
  });

  const headings = (): (string | null)[] => screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent);
  const selected = (): string | null => screen.getByRole('tab', { selected: true }).textContent;

  it('R112: Basic and Logistics hold their parts in order', async () => {
    render(SettingsView_);
    await screen.findByRole('button', { name: 'Save settings' });
    expect(within(screen.getByRole('tablist', { name: 'Settings' })).getAllByRole('tab').map((t) => t.textContent)).toEqual(['Basic', 'Logistics']);
    expect(headings()).toEqual(['Preferences', 'Browser clipper', 'Setup']);
    await openTab('Logistics');
    expect(screen.getByRole('tabpanel', { name: 'Logistics' })).toBeInTheDocument();
    expect(headings()).toEqual(['Save folder', 'API key', 'Models']);
    // The version and the credits stay at the foot of both.
    expect(screen.getByRole('contentinfo')).toHaveTextContent('MIT License');
  });

  it('R112: an unsaved preference survives a switch', async () => {
    render(SettingsView_);
    const days = await screen.findByLabelText(/follow up after/i);
    await userEvent.clear(days);
    await userEvent.type(days, '10');
    await openTab('Logistics');
    await openTab('Basic');
    expect(screen.getByLabelText(/follow up after/i)).toHaveValue(10);
    await userEvent.click(screen.getByRole('button', { name: 'Save settings' }));
    expect(api.saveSettings).toHaveBeenLastCalledWith({ ...base, followUpDays: 10 });
  });

  it('R112: leaving Logistics clears a typed key and a Remove question (R4)', async () => {
    await renderLogistics();
    await userEvent.type(screen.getByLabelText('New API key'), SECRET);
    await userEvent.click(screen.getByRole('button', { name: 'Remove key' }));
    await openTab('Basic');
    await openTab('Logistics');
    expect(screen.getByLabelText('New API key')).toHaveValue('');
    expect(screen.queryByRole('button', { name: 'Yes, remove' })).not.toBeInTheDocument();
  });

  it('R112: the banner opens Basic at Browser clipper', async () => {
    openSettings('clipper');
    render(SettingsView_);
    await waitFor(() => expect(scrolledTo).toEqual(['settings-clipper']));
    expect(selected()).toBe('Basic');
    expect(screen.getByRole('heading', { name: 'Browser clipper' })).toHaveFocus();
  });

  it('R112: pressed on Logistics, the banner switches to Basic, and the next visit opens plain', async () => {
    const first = render(SettingsView_);
    await screen.findByRole('button', { name: 'Save settings' });
    await openTab('Logistics');
    openSettings('clipper');
    await waitFor(() => expect(scrolledTo).toEqual(['settings-clipper']));
    expect(selected()).toBe('Basic');

    first.unmount();
    scrolledTo.length = 0;
    render(SettingsView_);
    await screen.findByRole('button', { name: 'Save settings' });
    expect(scrolledTo).toEqual([]);
  });

  it('R112: pressed again after a look at Logistics, the banner works again', async () => {
    render(SettingsView_);
    await screen.findByRole('button', { name: 'Save settings' });
    openSettings('clipper');
    await waitFor(() => expect(scrolledTo).toEqual(['settings-clipper']));
    await openTab('Logistics');
    openSettings('clipper');
    await waitFor(() => expect(scrolledTo).toEqual(['settings-clipper', 'settings-clipper']));
    expect(selected()).toBe('Basic');
  });

  it('R112: Settings closed before it loads forgets the link', async () => {
    let load: (v: SettingsView) => void = () => {};
    api.getSettings.mockReturnValue(new Promise((resolve) => (load = resolve)));
    openSettings('folder');
    const first = render(SettingsView_);
    expect(screen.getByText('Loading…')).toBeInTheDocument();
    first.unmount();
    load(view(true));
    api.getSettings.mockResolvedValue(view(true));
    render(SettingsView_);
    await screen.findByRole('button', { name: 'Save settings' });
    expect(selected()).toBe('Basic');
    expect(scrolledTo).toEqual([]);
  });

  it('R112: a link to the save folder opens Logistics', async () => {
    openSettings('folder');
    render(SettingsView_);
    await waitFor(() => expect(scrolledTo).toEqual(['settings-folder']));
    expect(selected()).toBe('Logistics');
  });

  it('R112: a link followed while settings can’t be read leaves nothing behind', async () => {
    api.getSettings.mockRejectedValue('LeGaJ couldn’t read your settings.');
    openSettings('folder');
    const first = render(SettingsView_);
    expect(await screen.findByText('LeGaJ couldn’t read your settings.')).toBeInTheDocument();
    first.unmount();
    api.getSettings.mockResolvedValue(view(true));
    render(SettingsView_);
    await screen.findByRole('button', { name: 'Save settings' });
    expect(selected()).toBe('Basic');
  });
});
