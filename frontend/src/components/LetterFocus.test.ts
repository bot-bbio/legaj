import { render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { LetterPrefs, LetterPrefsView } from '../lib/api';

const role = (id: string, label: string) => ({ section: 'experience', id, label });

/** Three roles newest first, the first current; nothing saved yet. */
const fresh = (extra: Partial<LetterPrefsView> = {}): LetterPrefsView => ({
  count: 2,
  emphasis: [],
  keySkills: [],
  emphasisGone: false,
  roles: [
    role('now', 'Account Manager, Contoso Retail'),
    role('mid', 'Research Analyst, Lumen Labs'),
    role('old', 'Research Assistant, Tidewater Institute'),
  ],
  skills: ['SQL', 'Survey design'],
  ...extra,
});

const api = {
  letterPrefs: vi.fn<() => Promise<LetterPrefsView>>(),
  saveLetterPrefs: vi.fn<(p: LetterPrefs) => Promise<LetterPrefsView>>((p) =>
    Promise.resolve({ ...fresh(), ...p }),
  ),
};
vi.mock('../lib/api', () => ({ api }));

const { default: LetterFocus } = await import('./LetterFocus.svelte');

beforeEach(() => {
  vi.clearAllMocks();
  api.letterPrefs.mockResolvedValue(fresh());
});

describe('R83 letter focus', () => {
  it('R83: defaults give a working letter when skipped', async () => {
    render(LetterFocus);
    const count = await screen.findByRole('group', { name: 'How many roles to mention' });
    expect(count).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: '2' })).toBeChecked();
    // The current role is pre-selected; nothing needs saving for a letter to work.
    expect(screen.getByRole('checkbox', { name: 'Account Manager, Contoso Retail' })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: 'Research Analyst, Lumen Labs' })).not.toBeChecked();
    expect(screen.getByRole('button', { name: 'Save letter focus' })).toBeDisabled();
    expect(api.saveLetterPrefs).not.toHaveBeenCalled();
  });

  it('R83: one experience hides the count', async () => {
    api.letterPrefs.mockResolvedValue(fresh({ roles: [role('now', 'Account Manager, Contoso Retail')] }));
    render(LetterFocus);
    const only = await screen.findByRole('checkbox', { name: 'Account Manager, Contoso Retail' });
    expect(only).toBeChecked();
    expect(only).toBeDisabled(); // the one role can't be unpicked
    expect(screen.queryByRole('group', { name: 'How many roles to mention' })).not.toBeInTheDocument();
  });

  it('R83: the count goes no higher than the roles in the profile', async () => {
    api.letterPrefs.mockResolvedValue(fresh({ count: 3, roles: fresh().roles.slice(0, 2) }));
    render(LetterFocus);
    await screen.findByRole('group', { name: 'How many roles to mention' });
    expect(screen.getAllByRole('radio').map((r) => r.getAttribute('value'))).toEqual(['1', '2']);
    expect(screen.getByRole('radio', { name: '2' })).toBeChecked();
  });

  it('R83: one or two roles are emphasized, and the answers save apart from the template', async () => {
    const user = userEvent.setup();
    render(LetterFocus);
    const older = await screen.findByRole('checkbox', { name: 'Research Assistant, Tidewater Institute' });
    await user.click(screen.getByRole('checkbox', { name: 'Research Analyst, Lumen Labs' }));
    expect(older).toBeDisabled(); // two already
    await user.click(screen.getByRole('checkbox', { name: 'Account Manager, Contoso Retail' }));
    expect(screen.getByRole('checkbox', { name: 'Research Analyst, Lumen Labs' })).toBeDisabled(); // the last one stays
    await user.click(screen.getByRole('radio', { name: '1' }));
    await user.click(screen.getByRole('button', { name: 'Save letter focus' }));
    expect(api.saveLetterPrefs).toHaveBeenCalledWith({ count: 1, emphasis: ['mid'], keySkills: [] });
    expect(await screen.findByText('Saved. New letters use this focus.')).toBeInTheDocument();
  });

  it('R83: key skills are picked from the profile or typed, up to five', async () => {
    const user = userEvent.setup();
    render(LetterFocus);
    await user.click(await screen.findByRole('button', { name: 'Add key skill SQL' }));
    expect(screen.queryByRole('button', { name: 'Add key skill SQL' })).not.toBeInTheDocument();
    const input = screen.getByRole('textbox', { name: 'New key skill' });
    expect(input).toHaveAttribute('maxlength', '60');
    await user.type(input, '  Forecasting   models{Enter}');
    await user.type(input, 'sql{Enter}'); // already chosen
    expect(screen.getAllByRole('button', { name: /^Remove key skill / }).map((b) => b.textContent?.trim())).toEqual([
      'SQL ×',
      'Forecasting models ×',
    ]);
    for (const s of ['A', 'B', 'C']) await user.type(input, `${s}{Enter}`);
    expect(screen.queryByRole('textbox', { name: 'New key skill' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Remove key skill A' }));
    await user.click(screen.getByRole('button', { name: 'Save letter focus' }));
    expect(api.saveLetterPrefs).toHaveBeenCalledWith({
      count: 2,
      emphasis: ['now'],
      keySkills: ['SQL', 'Forecasting models', 'B', 'C'],
    });
  });

  it('R83: a deleted emphasized role is said, and the saved roles come back checked', async () => {
    api.letterPrefs.mockResolvedValue(fresh({ emphasis: ['gone', 'old'], emphasisGone: true }));
    render(LetterFocus);
    expect(await screen.findByText(/A role you emphasized is no longer in your profile/)).toBeInTheDocument();
    expect(screen.getByRole('checkbox', { name: 'Research Assistant, Tidewater Institute' })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: 'Account Manager, Contoso Retail' })).not.toBeChecked();
    // The gone role doesn't count: a second one can still be picked.
    expect(screen.getByRole('checkbox', { name: 'Account Manager, Contoso Retail' })).toBeEnabled();
  });

  it('a failed save says why', async () => {
    const user = userEvent.setup();
    api.saveLetterPrefs.mockRejectedValueOnce(new Error('LeGaJ couldn’t save your letter style. Try again.'));
    render(LetterFocus);
    await user.click(await screen.findByRole('radio', { name: '1' }));
    await user.click(screen.getByRole('button', { name: 'Save letter focus' }));
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('couldn’t save your letter style'));
  });
});
