import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ModelChoice, ModelsView, Settings, SettingsView } from '../lib/api';

const LITE = 'gemini-3.5-flash-lite';
const FLASH = 'gemini-3.5-flash';
const OLD = 'gemini-2.5-flash-lite';
const listed: ModelsView['models'] = [
  { id: LITE, displayName: 'Gemini 3.5 Flash-Lite' },
  { id: FLASH, displayName: 'Gemini 3.5 Flash' },
  { id: OLD, displayName: 'Gemini 2.5 Flash-Lite' },
];

const settings = (models: ModelChoice[] = []): Settings => ({
  models,
  skipReview: false,
  defaultMaterials: 'letter',
  followUpDays: 7,
  updateCheck: true,
  startWithWindows: false,
  appearance: 'system',
});

const api = {
  models: vi.fn<() => Promise<ModelsView>>(),
  saveSettings: vi.fn<(s: Settings) => Promise<SettingsView>>(),
};
vi.mock('../lib/api', () => ({ api }));

const { default: ModelsSetting } = await import('./ModelsSetting.svelte');

beforeEach(() => {
  vi.clearAllMocks();
  api.models.mockResolvedValue({ models: listed, order: [LITE, FLASH, OLD] });
  api.saveSettings.mockImplementation((s) => Promise.resolve({ settings: s, key: { saved: true, masked: '••••WXYZ' } }));
});

const lastSaved = (): ModelChoice[] => api.saveSettings.mock.lastCall?.[0].models ?? [];

describe('R67 Settings › Models', () => {
  it('starts on Automatic and names the model in use', async () => {
    render(ModelsSetting, { settings: settings() });
    expect(screen.getByRole('radio', { name: /^Automatic/ })).toBeChecked();
    expect(await screen.findByRole('status')).toHaveTextContent('LeGaJ uses Gemini 3.5 Flash-Lite now.');
    expect(screen.queryByRole('list', { name: 'My model order' })).not.toBeInTheDocument();
  });

  it('My order saves the listed models in Automatic order, all on, at once', async () => {
    const onsaved = vi.fn();
    render(ModelsSetting, { settings: settings(), onsaved });
    await screen.findByRole('status');
    await userEvent.click(screen.getByRole('radio', { name: 'My order' }));
    expect(lastSaved()).toEqual([
      { id: LITE, on: true },
      { id: FLASH, on: true },
      { id: OLD, on: true },
    ]);
    expect(onsaved).toHaveBeenCalledWith(expect.objectContaining({ models: lastSaved() }));
    // The model in use is read again after a change.
    expect(api.models).toHaveBeenCalledTimes(2);
  });

  it('a model can be turned off and moved; each change saves the whole order', async () => {
    const mine = [
      { id: LITE, on: true },
      { id: FLASH, on: true },
      { id: OLD, on: true },
    ];
    render(ModelsSetting, { settings: settings(mine) });
    const order = await screen.findByRole('list', { name: 'My model order' });
    await screen.findByText('Gemini 3.5 Flash');
    await userEvent.click(within(order).getByRole('checkbox', { name: 'Gemini 3.5 Flash-Lite' }));
    expect(lastSaved()).toEqual([
      { id: LITE, on: false },
      { id: FLASH, on: true },
      { id: OLD, on: true },
    ]);
    await userEvent.click(within(order).getByRole('button', { name: 'Move Gemini 2.5 Flash-Lite up' }));
    expect(lastSaved()).toEqual([
      { id: LITE, on: true },
      { id: OLD, on: true },
      { id: FLASH, on: true },
    ]);
    expect(within(order).getByRole('button', { name: 'Move Gemini 3.5 Flash-Lite up' })).toBeDisabled();
    expect(within(order).getByRole('button', { name: 'Move Gemini 2.5 Flash-Lite down' })).toBeDisabled();
  });

  it('a saved model no longer listed drops out, and a new listed one joins at the end (D65)', async () => {
    render(ModelsSetting, { settings: settings([{ id: 'gemini-2.0-flash', on: true }, { id: FLASH, on: true }]) });
    const order = await screen.findByRole('list', { name: 'My model order' });
    await screen.findByText('Gemini 3.5 Flash');
    const names = within(order).getAllByRole('checkbox').map((c) => c.closest('label')?.textContent.trim());
    expect(names).toEqual(['Gemini 3.5 Flash', 'Gemini 3.5 Flash-Lite', 'Gemini 2.5 Flash-Lite']);
  });

  it('every model off says Automatic is used', async () => {
    render(ModelsSetting, {
      settings: settings([
        { id: LITE, on: false },
        { id: FLASH, on: false },
        { id: OLD, on: false },
      ]),
    });
    expect(await screen.findByRole('note')).toHaveTextContent('Every model is off, so LeGaJ uses the Automatic order.');
  });

  it('back to Automatic saves no order', async () => {
    render(ModelsSetting, { settings: settings([{ id: FLASH, on: true }]) });
    await screen.findByRole('status');
    await userEvent.click(screen.getByRole('radio', { name: /^Automatic/ }));
    expect(lastSaved()).toEqual([]);
  });

  it('a refused save says why', async () => {
    api.saveSettings.mockRejectedValueOnce('Choose models from the list, each once.');
    render(ModelsSetting, { settings: settings() });
    await screen.findByRole('status');
    await userEvent.click(screen.getByRole('radio', { name: 'My order' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Choose models from the list, each once.');
  });
});
