import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ApplicationRow, Materials } from '../lib/api';

const api = { setMaterials: vi.fn<(id: number, m: Materials) => Promise<ApplicationRow>>() };
vi.mock('../lib/api', () => ({ api }));

const { default: RowActions } = await import('./RowActions.svelte');

const acme: ApplicationRow = {
  id: 7,
  company: 'Acme',
  role: 'Dev',
  location: '',
  url: 'https://jobs.example.com/7',
  stage: 'lead',
  source: 'clip',
  materials: 'letter',
  letterVersion: 0,
  notes: '',
  draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z',
  appliedAt: '',
};

function setup(): { posting: ReturnType<typeof vi.fn>; answers: ReturnType<typeof vi.fn> } {
  const posting = vi.fn();
  const answers = vi.fn();
  render(RowActions, {
    row: acme,
    actions: [
      { label: 'Open posting', run: posting },
      { label: 'Answers', run: answers },
    ],
    onerror: () => {},
  });
  return { posting, answers };
}

const trigger = (): HTMLElement => screen.getByRole('button', { name: 'Actions for Acme' });
const panel = (): HTMLElement | null => screen.queryByRole('group', { name: 'Actions for Acme' });

describe('R48 a row’s actions', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('stay behind one button until it is clicked', async () => {
    setup();
    expect(trigger()).toHaveAttribute('aria-expanded', 'false');
    expect(panel()).toBeNull();
    await userEvent.click(trigger());
    expect(trigger()).toHaveAttribute('aria-expanded', 'true');
    const open = panel();
    if (!open) throw new Error('no panel');
    expect(within(open).getAllByRole('button').map((b) => b.textContent)).toEqual(['Open posting', 'Answers']);
    expect(within(open).getByRole('combobox', { name: 'Materials for Acme' })).toHaveValue('letter');
  });

  it('run the chosen action and close', async () => {
    const { posting, answers } = setup();
    await userEvent.click(trigger());
    const open = panel();
    if (!open) throw new Error('no panel');
    await userEvent.click(within(open).getByRole('button', { name: 'Open posting' }));
    expect(posting).toHaveBeenCalledOnce();
    expect(answers).not.toHaveBeenCalled();
    expect(panel()).toBeNull();
  });

  it('close on Escape, back on the button', async () => {
    setup();
    await userEvent.click(trigger());
    await userEvent.keyboard('{Escape}');
    expect(panel()).toBeNull();
    expect(trigger()).toHaveFocus();
  });

  it('close on a click elsewhere, or a second click on the button', async () => {
    setup();
    await userEvent.click(trigger());
    await userEvent.click(document.body);
    expect(panel()).toBeNull();
    await userEvent.click(trigger());
    await userEvent.click(trigger());
    expect(panel()).toBeNull();
  });

  it('stay open while the materials choice is changed (R26)', async () => {
    api.setMaterials.mockResolvedValue({ ...acme, materials: 'both' });
    setup();
    await userEvent.click(trigger());
    const open = panel();
    if (!open) throw new Error('no panel');
    await userEvent.selectOptions(within(open).getByRole('combobox', { name: 'Materials for Acme' }), 'both');
    expect(api.setMaterials).toHaveBeenCalledWith(7, 'both');
    expect(panel()).not.toBeNull();
  });
});
