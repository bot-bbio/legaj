import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest';

import type { ApplicationRow, ApproveAllResult, DeleteResult, StageResult } from '../lib/api';

const api = {
  setStage: vi.fn<(ids: number[], stage: string) => Promise<StageResult>>(),
  approveAll: vi.fn<(ids: number[]) => Promise<ApproveAllResult>>(),
  openPosting: vi.fn<(id: number) => Promise<void>>(),
  deleteApplications: vi.fn<(ids: number[]) => Promise<DeleteResult>>(),
};
vi.mock('../lib/api', () => ({ api }));

const { default: BulkBar } = await import('./BulkBar.svelte');

const row = (id: number, company: string, extra: Partial<ApplicationRow> = {}): ApplicationRow => ({
  id,
  company,
  role: `Role ${id}`,
  location: '',
  url: '',
  stage: 'lead',
  source: 'clip',
  materials: 'letter',
  letterVersion: 0,
  notes: '',
  draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z',
  appliedAt: '',
  ...extra,
});

const acme = row(1, 'Acme', { url: 'https://jobs.example.com/1', draftWaiting: true });
const globex = row(2, 'Globex', { url: 'HTTP://jobs.example.com/2' });
const initech = row(3, 'Initech', { url: 'file:///C:/Windows/notepad.exe', draftWaiting: true });
const hooli = row(4, 'Hooli');

const bar = (): HTMLElement => screen.getByRole('toolbar', { name: 'Selected applications' });

function setup(rows: ApplicationRow[]): {
  ondeleted: Mock<(r: DeleteResult) => void>;
  ongenerate: Mock<(ids: number[]) => void>;
} {
  const ondeleted = vi.fn<(r: DeleteResult) => void>();
  const ongenerate = vi.fn<(ids: number[]) => void>();
  render(BulkBar, { rows, ondeleted, ongenerate });
  return { ondeleted, ongenerate };
}

describe('R53 the bulk bar', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.openPosting.mockResolvedValue();
  });

  it('shows how many are selected and every action that applies', () => {
    setup([acme, globex, initech, hooli]);
    expect(within(bar()).getByText('4 selected')).toBeInTheDocument();
    expect(within(bar()).getAllByRole('button').map((b) => b.textContent.trim())).toEqual([
      'Move',
      'Generate letters',
      'Approve all (2)',
      'Open postings',
      'Delete',
    ]);
  });

  it('hides Approve all with no draft waiting, and Open postings with no web link', () => {
    setup([hooli, row(5, 'Umbrella', { url: 'mailto:jobs@example.com' })]);
    expect(within(bar()).queryByRole('button', { name: /approve all/i })).not.toBeInTheDocument();
    expect(within(bar()).queryByRole('button', { name: /open postings/i })).not.toBeInTheDocument();
  });

  it('moves the selected rows to any stage', async () => {
    api.setStage.mockResolvedValue({ changed: [1, 4], skipped: [] });
    setup([acme, hooli]);
    await userEvent.selectOptions(within(bar()).getByLabelText(/move selected to/i), 'ghosted');
    await userEvent.click(within(bar()).getByRole('button', { name: 'Move' }));
    expect(api.setStage).toHaveBeenCalledWith([1, 4], 'ghosted');
    expect(await screen.findByText('2 moved.')).toBeInTheDocument();
  });

  it('generates letters for the selected rows', async () => {
    const { ongenerate } = setup([acme, globex]);
    await userEvent.click(within(bar()).getByRole('button', { name: 'Generate letters' }));
    expect(ongenerate).toHaveBeenCalledWith([1, 2]);
  });

  it('Approve all approves only the drafts waiting, and lists each failure with its reason', async () => {
    api.approveAll.mockResolvedValue({
      approved: [{ documentId: 9, appId: 1, version: 1, path: 'Acme.pdf' }],
      failed: [{ appId: 3, reason: 'The letter doesn’t fit on one page.' }],
    });
    setup([acme, globex, initech]);
    await userEvent.click(within(bar()).getByRole('button', { name: 'Approve all (2)' }));
    expect(api.approveAll).toHaveBeenCalledWith([1, 3]);
    expect(await screen.findByText('Approved 1 letter.')).toBeInTheDocument();
    expect(screen.getByText('Initech: The letter doesn’t fit on one page.')).toBeInTheDocument();
  });

  it('Open postings asks first, and Cancel opens nothing', async () => {
    setup([acme, globex, initech, hooli]);
    await userEvent.click(within(bar()).getByRole('button', { name: 'Open postings' }));
    const ask = screen.getByRole('group', { name: 'Open postings' });
    expect(ask).toHaveTextContent('Open 2 postings in your browser?');
    await userEvent.click(within(ask).getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('group', { name: 'Open postings' })).not.toBeInTheDocument();
    expect(api.openPosting).not.toHaveBeenCalled();
  });

  it('opens only the http(s) links, in table order, and says what it skipped', async () => {
    setup([acme, globex, initech, hooli]);
    await userEvent.click(within(bar()).getByRole('button', { name: 'Open postings' }));
    await userEvent.click(within(screen.getByRole('group', { name: 'Open postings' })).getByRole('button', { name: 'Open' }));
    expect(api.openPosting.mock.calls).toEqual([[1], [2]]);
    expect(await screen.findByText('Opened 2 postings. 2 rows have no web link.')).toBeInTheDocument();
    expect(screen.queryByRole('group', { name: 'Open postings' })).not.toBeInTheDocument();
  });

  it('one posting that fails to open does not stop the rest', async () => {
    api.openPosting.mockImplementation((id) => (id === 1 ? Promise.reject('Windows has no browser set.') : Promise.resolve()));
    setup([acme, globex]);
    await userEvent.click(within(bar()).getByRole('button', { name: 'Open postings' }));
    await userEvent.click(within(screen.getByRole('group', { name: 'Open postings' })).getByRole('button', { name: 'Open' }));
    expect(api.openPosting).toHaveBeenCalledTimes(2);
    expect(await screen.findByText('Opened 1 posting.')).toBeInTheDocument();
    expect(screen.getByText('Acme: Windows has no browser set.')).toBeInTheDocument();
  });

  it('deletes the selected rows and hands back the result for Undo', async () => {
    const result: DeleteResult = { undoId: 'u1', ids: [2, 4] };
    api.deleteApplications.mockResolvedValue(result);
    const { ondeleted } = setup([globex, hooli]);
    await userEvent.click(within(bar()).getByRole('button', { name: 'Delete' }));
    expect(api.deleteApplications).toHaveBeenCalledWith([2, 4]);
    expect(ondeleted).toHaveBeenCalledWith(result);
  });

  it('shows why an action failed', async () => {
    api.approveAll.mockRejectedValue('Select at most 1,000 applications at a time.');
    setup([acme]);
    await userEvent.click(within(bar()).getByRole('button', { name: 'Approve all (1)' }));
    expect(await screen.findByText('Select at most 1,000 applications at a time.')).toBeInTheDocument();
  });
});

describe('R99 Skip review in the bulk bar', () => {
  it('R99: the switch shows Skip review and turns it off and on', async () => {
    const user = userEvent.setup();
    const onskipreview = vi.fn<(on: boolean) => Promise<void>>(() => Promise.resolve());
    const { rerender } = render(BulkBar, { rows: [hooli], ondeleted: vi.fn(), ongenerate: vi.fn(), skipReview: true, onskipreview });
    const box = within(bar()).getByRole('switch', { name: 'Skip review' });
    expect(box).toBeChecked();
    await user.click(box);
    expect(onskipreview).toHaveBeenCalledWith(false);
    await rerender({ rows: [hooli], ondeleted: vi.fn(), ongenerate: vi.fn(), skipReview: false, onskipreview });
    expect(box).not.toBeChecked();
    await user.click(box);
    expect(onskipreview).toHaveBeenLastCalledWith(true);
  });

  it('R99: the switch starts off when Skip review is off', async () => {
    const user = userEvent.setup();
    const onskipreview = vi.fn<(on: boolean) => Promise<void>>(() => Promise.resolve());
    render(BulkBar, { rows: [hooli], ondeleted: vi.fn(), ongenerate: vi.fn(), skipReview: false, onskipreview });
    const box = within(bar()).getByRole('switch', { name: 'Skip review' });
    expect(box).not.toBeChecked();
    await user.click(box);
    expect(onskipreview).toHaveBeenCalledWith(true);
  });

  it('R99: no switch until the setting is known', () => {
    setup([hooli]);
    expect(within(bar()).queryByRole('switch', { name: 'Skip review' })).toBeNull();
  });
});
