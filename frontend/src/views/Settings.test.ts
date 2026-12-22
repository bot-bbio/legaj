import { render, screen } from '@testing-library/svelte';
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
  startWithWindows: false,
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

const SECRET = 'AIzaSyD-SENTINEL-KEY-0123456789abcdWXYZ';

describe('R4 key field', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.getSettings.mockResolvedValue(view(true));
    api.saveApiKey.mockResolvedValue();
    api.removeApiKey.mockResolvedValue();
  });

  it('shows only the mask, and the input is a password field with autocomplete off', async () => {
    render(SettingsView_);
    expect(await screen.findByText('••••WXYZ')).toBeInTheDocument();
    const input = screen.getByLabelText(/new api key/i);
    expect(input).toHaveAttribute('autocomplete', 'off');
    expect(input).toHaveAttribute('type', 'password');
    expect(document.body.textContent).not.toContain('SENTINEL');
  });

  it('Replace sends the key and clears it from the field', async () => {
    render(SettingsView_);
    const input = await screen.findByLabelText(/new api key/i);
    await userEvent.type(input, SECRET);
    await userEvent.click(screen.getByRole('button', { name: /replace key/i }));

    expect(api.saveApiKey).toHaveBeenCalledWith(SECRET);
    expect(input).toHaveValue('');
  });

  it('clears the key from the field even when saving fails', async () => {
    api.saveApiKey.mockRejectedValue('That doesn’t look like an API key.');
    render(SettingsView_);
    const input = await screen.findByLabelText(/new api key/i);
    await userEvent.type(input, 'bad');
    await userEvent.click(screen.getByRole('button', { name: /replace key/i }));

    expect(await screen.findByText('That doesn’t look like an API key.')).toBeInTheDocument();
    expect(input).toHaveValue('');
  });

  it('Remove asks for confirmation, then calls the backend', async () => {
    render(SettingsView_);
    await userEvent.click(await screen.findByRole('button', { name: /remove key/i }));
    expect(api.removeApiKey).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: /yes, remove/i }));
    expect(api.removeApiKey).toHaveBeenCalledTimes(1);
  });

  it('offers Save key (not Replace) when no key is saved', async () => {
    api.getSettings.mockResolvedValue(view(false));
    render(SettingsView_);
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
    await userEvent.click(screen.getByLabelText(/start legaj with windows/i));
    await userEvent.click(screen.getByRole('button', { name: /save settings/i }));

    expect(api.saveSettings).toHaveBeenCalledWith({ ...base, followUpDays: 10, defaultMaterials: 'both', startWithWindows: true });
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

describe('R76 appearance', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    delete document.documentElement.dataset.theme;
    api.getSettings.mockResolvedValue(view(true));
    api.saveSettings.mockImplementation((s) => Promise.resolve({ settings: s, key: { saved: true, masked: '••••WXYZ' } }));
  });

  it('shows the saved choice; choosing Dark shows it at once and saves it', async () => {
    render(SettingsView_);
    expect(await screen.findByRole('radio', { name: 'System' })).toBeChecked();
    await userEvent.click(screen.getByRole('radio', { name: 'Dark' }));
    expect(document.documentElement.dataset.theme).toBe('dark');
    expect(api.setWindowTheme).toHaveBeenLastCalledWith('dark');
    expect(api.saveSettings).toHaveBeenCalledWith({ ...base, appearance: 'dark' });
    expect(screen.getByRole('radio', { name: 'Dark' })).toBeChecked();
  });

  it('a failed save puts the saved mode back', async () => {
    api.saveSettings.mockRejectedValue('LeGaJ couldn’t save your settings. Try again.');
    render(SettingsView_);
    await userEvent.click(await screen.findByRole('radio', { name: 'Light' }));
    expect(await screen.findByText('LeGaJ couldn’t save your settings. Try again.')).toBeInTheDocument();
    expect(document.documentElement.dataset.theme).toBe('system');
    expect(api.setWindowTheme).toHaveBeenLastCalledWith('system');
    expect(screen.getByRole('radio', { name: 'System' })).toBeChecked();
  });

  it('an unsaved preference keeps its value, and saving it keeps the new mode', async () => {
    render(SettingsView_);
    const days = await screen.findByLabelText(/follow up after/i);
    await userEvent.clear(days);
    await userEvent.type(days, '12');
    await userEvent.click(screen.getByRole('radio', { name: 'Dark' }));
    expect(api.saveSettings).toHaveBeenLastCalledWith({ ...base, appearance: 'dark' });
    expect(days).toHaveValue(12);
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
    render(SettingsView_);
    expect(await screen.findByRole('heading', { name: 'Models' })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Save folder' })).toBeInTheDocument();
    expect(await screen.findByText('LeGaJ uses Gemini 3.5 Flash-Lite now.')).toBeInTheDocument();
    expect(await screen.findByText('C:\\Users\\ada\\Documents\\LeGaJ')).toBeInTheDocument();
    expect(screen.queryByLabelText(/gemini model/i)).not.toBeInTheDocument();
  });

  it('Show in Explorer opens the save folder', async () => {
    render(SettingsView_);
    await userEvent.click(await screen.findByRole('button', { name: 'Show in Explorer' }));
    expect(api.showSaveFolder).toHaveBeenCalledTimes(1);
  });

  it('a model change saves at once without an unsaved preference, which keeps the new order when saved', async () => {
    render(SettingsView_);
    const days = await screen.findByLabelText(/follow up after/i);
    await userEvent.clear(days);
    await userEvent.type(days, '10');
    await screen.findByText('LeGaJ uses Gemini 3.5 Flash-Lite now.');
    await userEvent.click(screen.getByRole('radio', { name: 'My order' }));
    const mine = [{ id: 'gemini-3.5-flash-lite', on: true }];
    expect(api.saveSettings).toHaveBeenLastCalledWith({ ...base, models: mine });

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
    render(SettingsView_);
    const list = await screen.findByRole('list', { name: 'Letters still in LeGaJ’s data folder' });
    expect(list).toHaveTextContent('Acme, Engineer, version 2');
    expect(list).toHaveTextContent(locked.reason);
  });

  it('shows nothing when every letter moved, and lists the stayers after a new folder is chosen', async () => {
    const user = userEvent.setup();
    render(SettingsView_);
    await screen.findByText('C:\\Users\\ada\\Documents\\LeGaJ');
    expect(api.letterMove).toHaveBeenCalled();
    expect(screen.queryByRole('list', { name: /data folder/ })).not.toBeInTheDocument();

    api.pickSaveFolder.mockResolvedValue({
      cancelled: false,
      check: { path: 'D:\\Jobs', ok: true, exists: true, synced: '', reason: '' },
    });
    api.letterMove.mockResolvedValue({ moved: 0, failed: [locked] });
    await user.click(screen.getByRole('button', { name: 'Change…' }));
    await user.click(await screen.findByRole('button', { name: 'Move LeGaJ’s files here' }));
    expect(api.chooseSaveFolder).toHaveBeenCalledWith('D:\\Jobs');
    expect(await screen.findByRole('list', { name: 'Letters still in LeGaJ’s data folder' })).toHaveTextContent('Acme');
  });
});
