import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ApplicationRow, StageResult } from '../lib/api';

const api = { setStage: vi.fn<(ids: number[], stage: string) => Promise<StageResult>>() };
vi.mock('../lib/api', () => ({ api }));

const { default: StageControl } = await import('./StageControl.svelte');

const acme: ApplicationRow = {
  id: 7,
  company: 'Acme',
  role: 'Dev',
  location: '',
  url: '',
  stage: 'applied',
  source: 'clip',
  materials: 'letter',
  letterVersion: 0,
  notes: '',
  draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z',
  appliedAt: '2026-11-02T09:00:00Z',
};

const select = (): HTMLSelectElement => screen.getByRole('combobox', { name: 'Stage for Acme' });

describe('R49 the stage control in the row', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('shows the stage on its brand fill and offers every stage', () => {
    render(StageControl, { row: acme, onerror: () => {} });
    expect(select()).toHaveValue('applied');
    expect(select().closest('.control')?.classList).toContain('stage-applied');
    expect(Array.from(select().options).map((o) => o.textContent)).toEqual([
      'Lead',
      'Ready',
      'Applied',
      'Interviewing',
      'Offer',
      'Rejected',
      'Withdrawn',
      'Ghosted',
    ]);
  });

  it('moves the row to any stage, a closed one straight back included', async () => {
    api.setStage.mockResolvedValue({ changed: [7], skipped: [] });
    const onerror = vi.fn();
    render(StageControl, { row: { ...acme, stage: 'ghosted' }, onerror });
    await userEvent.selectOptions(select(), 'interviewing');
    expect(api.setStage).toHaveBeenCalledWith([7], 'interviewing');
    expect(onerror).not.toHaveBeenCalled();
  });

  it('puts the stage back, with the reason, when the move is refused', async () => {
    api.setStage.mockResolvedValue({ changed: [], skipped: [{ id: 7, reason: 'That application was deleted.' }] });
    const onerror = vi.fn();
    render(StageControl, { row: acme, onerror });
    await userEvent.selectOptions(select(), 'offer');
    expect(onerror).toHaveBeenCalledWith('That application was deleted.');
    expect(select()).toHaveValue('applied');
  });

  it('puts the stage back when the call fails', async () => {
    api.setStage.mockRejectedValue('LeGaJ couldn’t save the change.');
    const onerror = vi.fn();
    render(StageControl, { row: acme, onerror });
    await userEvent.selectOptions(select(), 'rejected');
    expect(onerror).toHaveBeenCalledWith('LeGaJ couldn’t save the change.');
    expect(select()).toHaveValue('applied');
  });
});
