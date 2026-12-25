import { render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { SettingsView } from '../lib/api';

// The Gmail address comes from settingsStore, which listens for changes.
vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

const view = (gmailAddress?: string): SettingsView => ({
  settings: {
    models: [],
    skipReview: false,
    defaultMaterials: 'letter',
    followUpDays: 7,
    updateCheck: true,
    startWithWindows: false,
    appearance: 'system',
    ...(gmailAddress === undefined ? {} : { gmailAddress }),
  },
  key: { saved: true, masked: '' },
});

const api = {
  getSettings: vi.fn<() => Promise<SettingsView>>(),
  saveGmailAddress: vi.fn<(address: string) => Promise<string>>(),
};
vi.mock('../lib/api', () => ({ api }));

const { default: SendWith } = await import('./SendWith.svelte');
const { mailClient } = await import('../lib/stores/mailClient');

const NOTE = 'Opens your default mail app. To change it: Windows Settings › Apps › Default apps.';

const HINT = 'Optional: the Gmail account drafts open in.';
const REFUSAL = 'Enter one email address, like name@gmail.com, or leave it empty.';

// The choice is kept per device: every test starts from a fresh store and storage.
beforeEach(() => {
  vi.clearAllMocks();
  mailClient.set('gmail');
  localStorage.clear();
  api.getSettings.mockResolvedValue(view());
  api.saveGmailAddress.mockImplementation((a) => Promise.resolve(a.trim()));
});

describe('R88 where the mail app is set', () => {
  it('R88: the note shows under My mail app', async () => {
    const user = userEvent.setup();
    render(SendWith);
    const select = screen.getByRole('combobox', { name: /^Send with/ });
    expect(screen.queryByText(NOTE)).not.toBeInTheDocument();
    expect(select).not.toHaveAttribute('aria-describedby');

    await user.selectOptions(select, 'mailto');
    const note = screen.getByText(NOTE);
    expect(note).toHaveClass('muted');
    expect(select).toHaveAccessibleDescription(NOTE);
    expect(localStorage.getItem('legaj.mailClient')).toBe('mailto');

    await user.selectOptions(select, 'gmail');
    expect(screen.queryByText(NOTE)).not.toBeInTheDocument();
    expect(select).not.toHaveAttribute('aria-describedby');
    expect(select).toHaveAccessibleDescription('');
  });

  it('R88: a saved My mail app shows the note at once', () => {
    mailClient.set('mailto');
    render(SendWith);
    const select = screen.getByRole('combobox', { name: /^Send with/ });
    expect(select).toHaveValue('mailto');
    expect(select).toHaveAccessibleDescription(NOTE);
  });

  it('R88: only My mail app has a note', async () => {
    const user = userEvent.setup();
    render(SendWith);
    const select = screen.getByRole('combobox', { name: /^Send with/ });
    for (const id of ['gmail', 'outlook', 'outlook365']) {
      await user.selectOptions(select, id);
      expect(select).not.toHaveAttribute('aria-describedby');
      expect(screen.queryByText(/default mail app/)).not.toBeInTheDocument();
    }
  });
});

/** The Gmail address field, once the saved settings have loaded. */
async function gmailField(): Promise<HTMLElement> {
  const field = screen.getByRole('textbox', { name: 'Gmail address' });
  await waitFor(() => expect(field).toBeEnabled());
  return field;
}

describe('R89 the Gmail account drafts open in', () => {
  it('R89: the field shows only for Gmail', async () => {
    const user = userEvent.setup();
    render(SendWith);
    const select = screen.getByRole('combobox', { name: /^Send with/ });
    const field = await gmailField();
    expect(field).toHaveAttribute('type', 'email');
    expect(field).toHaveAttribute('autocomplete', 'off');
    expect(field).toHaveAttribute('spellcheck', 'false');
    expect(field).toHaveAccessibleDescription(HINT);
    expect(screen.getByText(HINT)).toHaveClass('muted');

    for (const id of ['outlook', 'outlook365', 'mailto']) {
      await user.selectOptions(select, id);
      expect(screen.queryByRole('textbox', { name: 'Gmail address' })).not.toBeInTheDocument();
      expect(screen.queryByText(HINT)).not.toBeInTheDocument();
    }
    await user.selectOptions(select, 'gmail');
    expect(screen.getByRole('textbox', { name: 'Gmail address' })).toHaveAccessibleDescription(HINT);
  });

  it('R89: leaving the field saves it, and a refusal shows', async () => {
    const user = userEvent.setup();
    render(SendWith);
    const field = await gmailField();

    await user.type(field, 'ada.l+jobs@gmail.com');
    expect(api.saveGmailAddress).not.toHaveBeenCalled(); // typing doesn't save
    await user.tab();
    await waitFor(() => expect(api.saveGmailAddress).toHaveBeenCalledTimes(1));
    expect(api.saveGmailAddress).toHaveBeenCalledWith('ada.l+jobs@gmail.com');
    expect(field).toHaveValue('ada.l+jobs@gmail.com');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();

    // The backend's refusal shows under the field; the text stays, to be fixed.
    api.saveGmailAddress.mockRejectedValueOnce(REFUSAL);
    await user.clear(field);
    await user.type(field, 'ada@home@gmail.com');
    await user.tab();
    expect(await screen.findByRole('alert')).toHaveTextContent(REFUSAL);
    expect(api.saveGmailAddress).toHaveBeenLastCalledWith('ada@home@gmail.com');
    expect(field).toHaveValue('ada@home@gmail.com');
    expect(field).toHaveAttribute('aria-invalid', 'true');

    // Fixed and saved, the message goes.
    await user.clear(field);
    await user.type(field, 'ada@gmail.com');
    await user.tab();
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument());
    expect(api.saveGmailAddress).toHaveBeenLastCalledWith('ada@gmail.com');
    expect(field).toHaveValue('ada@gmail.com');
    expect(field).not.toHaveAttribute('aria-invalid');
  });

  it('R89: the field never writes to localStorage', async () => {
    const setItem = vi.spyOn(Storage.prototype, 'setItem');
    try {
      const user = userEvent.setup();
      render(SendWith);
      const select = screen.getByRole('combobox', { name: /^Send with/ });
      const field = await gmailField();
      await user.type(field, 'ada.private@gmail.com');
      await user.tab();
      await waitFor(() => expect(api.saveGmailAddress).toHaveBeenCalledWith('ada.private@gmail.com'));
      await user.selectOptions(select, 'outlook');
      await user.selectOptions(select, 'gmail');

      const written = setItem.mock.calls.map(([key, value]) => `${key}=${value}`);
      expect(written.filter((w) => w.includes('ada.private'))).toEqual([]);
      // Choosing a client still keeps the choice per device.
      expect(setItem).toHaveBeenCalledWith('legaj.mailClient', 'outlook');
      expect(setItem).toHaveBeenLastCalledWith('legaj.mailClient', 'gmail');
    } finally {
      setItem.mockRestore();
    }
  });

  it('R89: the field starts from the saved setting', async () => {
    let load = (): void => {};
    api.getSettings.mockReturnValue(
      new Promise((resolve) => {
        load = () => resolve(view('ada@gmail.com'));
      }),
    );
    render(SendWith);
    // Until the settings load, the field is empty and can't be typed in.
    const field = screen.getByRole('textbox', { name: 'Gmail address' });
    expect(field).toBeDisabled();
    expect(field).toHaveValue('');
    load();
    await waitFor(() => expect(field).toHaveValue('ada@gmail.com'));
    expect(field).toBeEnabled();
    expect(api.saveGmailAddress).not.toHaveBeenCalled();
  });
});
