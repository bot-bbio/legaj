import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import StageChips from './StageChips.svelte';

const counts = { lead: 4, ready: 1, applied: 3, interviewing: 0, offer: 0, rejected: 2, withdrawn: 0, ghosted: 1 };

const chips = (): string[] =>
  within(screen.getByRole('group', { name: 'Show' }))
    .getAllByRole('button')
    .map((b) => (b.textContent ?? '').replace(/\s+/g, ' ').trim());

const pressed = (): string[] =>
  within(screen.getByRole('group', { name: 'Show' }))
    .getAllByRole('button', { pressed: true })
    .map((b) => (b.textContent ?? '').replace(/\s+/g, ' ').trim());

describe('R47 stage chips', () => {
  it('shows All, every stage and Waiting for review, each with its count', () => {
    render(StageChips, { counts, total: 11, waiting: 2, filter: { stage: 'all', query: '' }, onchange: () => {} });
    expect(chips()).toEqual([
      'All 11',
      'Lead 4',
      'Ready 1',
      'Applied 3',
      'Interviewing 0',
      'Offer 0',
      'Rejected 2',
      'Withdrawn 0',
      'Ghosted 1',
      'Waiting for review 2',
    ]);
    expect(pressed()).toEqual(['All 11']);
  });

  it('marks the one chip in force', () => {
    render(StageChips, { counts, total: 11, waiting: 2, filter: { stage: 'applied', query: '' }, onchange: () => {} });
    expect(pressed()).toEqual(['Applied 3']);
  });

  it('Waiting for review is a chip of its own', () => {
    render(StageChips, { counts, total: 11, waiting: 2, filter: { stage: 'all', query: 'acme', waiting: true }, onchange: () => {} });
    expect(pressed()).toEqual(['Waiting for review 2']);
  });

  it('reports the choice, one filter at a time', async () => {
    const onchange = vi.fn();
    render(StageChips, { counts, total: 11, waiting: 2, filter: { stage: 'all', query: '' }, onchange });
    const group = screen.getByRole('group', { name: 'Show' });
    await userEvent.click(within(group).getByRole('button', { name: 'Rejected 2' }));
    expect(onchange).toHaveBeenLastCalledWith({ stage: 'rejected', waiting: false });
    await userEvent.click(within(group).getByRole('button', { name: 'Waiting for review 2' }));
    expect(onchange).toHaveBeenLastCalledWith({ stage: 'all', waiting: true });
    await userEvent.click(within(group).getByRole('button', { name: 'All 11' }));
    expect(onchange).toHaveBeenLastCalledWith({ stage: 'all', waiting: false });
  });

  it('Waiting for review lifts the stage chip in force', async () => {
    const onchange = vi.fn();
    render(StageChips, { counts, total: 11, waiting: 2, filter: { stage: 'applied', query: '' }, onchange });
    await userEvent.click(screen.getByRole('button', { name: 'Waiting for review 2' }));
    expect(onchange).toHaveBeenLastCalledWith({ stage: 'all', waiting: true });
  });
});
