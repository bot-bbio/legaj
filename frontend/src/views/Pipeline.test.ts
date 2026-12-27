import { fireEvent, render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ApplicationRow, PasteInput, PasteResult } from '../lib/api';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

const row = (id: number, company: string, stage: string): ApplicationRow => ({
  id,
  company,
  role: `Role ${id}`,
  location: '',
  url: '',
  stage,
  source: 'paste',
  materials: 'letter',
  letterVersion: 0,
  notes: '',
  draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z',
  appliedAt: '',
});

const api = {
  listApplications: vi.fn<() => Promise<ApplicationRow[]>>(),
  pasteJob: vi.fn<(i: PasteInput) => Promise<PasteResult>>(),
};
vi.mock('../lib/api', () => ({ api }));

const { default: Pipeline } = await import('./Pipeline.svelte');
const { openPipeline } = await import('../lib/stores/pipelineIntent');
const { route } = await import('../lib/stores/route');

const chip = (name: RegExp): HTMLElement => within(screen.getByRole('group', { name: 'Show' })).getByRole('button', { name });

function selectedIds(): number[] {
  return screen
    .getAllByRole('checkbox', { name: /^select /i })
    .filter((c) => c.hasAttribute('data-id') && (c as HTMLInputElement).checked)
    .map((c) => Number(c.getAttribute('data-id')));
}

describe('R12 Pipeline selection', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.listApplications.mockResolvedValue([
      row(1, 'Acme', 'applied'),
      row(2, 'Globex', 'lead'),
      row(3, 'Globex', 'applied'),
      row(4, 'Initech', 'lead'),
      row(5, 'Umbrella', 'applied'),
    ]);
  });

  it('R12 select all respects filter: exactly the N visible IDs are selected (U2)', async () => {
    render(Pipeline);
    await screen.findByText('Acme');
    await userEvent.click(chip(/^Applied/));
    expect(screen.getByText(/3 of 5 shown/i)).toBeInTheDocument();

    await userEvent.click(screen.getByRole('checkbox', { name: /select all shown/i }));
    expect(selectedIds().sort()).toEqual([1, 3, 5]);
    expect(screen.getByText(/3 selected/i)).toBeInTheDocument();

    // Narrowing further drops selections that are no longer visible.
    await userEvent.type(screen.getByLabelText(/search/i), 'globex');
    expect(selectedIds()).toEqual([3]);
    expect(screen.getByText(/1 selected/i)).toBeInTheDocument();
  });

  it('a row checkbox selects that ID only, not its company+role twin', async () => {
    render(Pipeline);
    await screen.findByText('Acme');
    const twin = screen.getAllByRole('checkbox', { name: /^select /i }).find((c) => c.getAttribute('data-id') === '3');
    if (!twin) throw new Error('row 3 missing');
    await userEvent.click(twin);
    expect(selectedIds()).toEqual([3]);
  });

  it('rows without a company show "Needs company"', async () => {
    api.listApplications.mockResolvedValue([row(9, '', 'lead')]);
    render(Pipeline);
    expect(await screen.findByText(/needs company/i)).toBeInTheDocument();
  });
});

describe('R17 Pipeline at scale', () => {
  const many = Array.from({ length: 1000 }, (_, i) => row(i + 1, `Company ${i + 1}`, i % 2 ? 'lead' : 'applied'));

  beforeEach(() => {
    api.listApplications.mockResolvedValue(many);
  });

  it('R17 1000 rows renders <=100 row nodes, within 1 s', async () => {
    const t0 = performance.now();
    render(Pipeline);
    await screen.findByText('Company 1');
    const elapsed = performance.now() - t0;

    const table = screen.getByRole('table');
    expect(table).toHaveAttribute('aria-rowcount', '1001');
    expect(within(table).getAllByRole('row').length).toBeLessThanOrEqual(100);
    expect(elapsed).toBeLessThan(1000);
  });

  it('scrolling renders the rows in view', async () => {
    render(Pipeline);
    await screen.findByText('Company 1');
    const viewport = screen.getByTestId('virtual-viewport');
    viewport.scrollTop = 500 * 36;
    await fireEvent.scroll(viewport);
    expect(await screen.findByText('Company 501')).toBeInTheDocument();
    expect(screen.queryByText('Company 1')).not.toBeInTheDocument();
  });

  it('"Show it" on a duplicate paste scrolls the table to that row (gate CR8)', async () => {
    api.pasteJob.mockResolvedValue({ created: false, id: 501, duplicateOf: 501 });
    const user = userEvent.setup();
    render(Pipeline);
    await screen.findByText('Company 1');
    await user.click(screen.getByRole('button', { name: /paste job/i }));
    await user.type(screen.getByLabelText(/^company$/i), 'Company 501');
    await user.click(screen.getByRole('button', { name: /add to pipeline/i }));
    await user.click(await screen.findByRole('button', { name: /show it/i }));
    expect(await screen.findByText('Company 501')).toBeInTheDocument();
    const box = screen.getAllByRole('checkbox').find((c) => c.getAttribute('data-id') === '501');
    expect(box).toBeChecked();
  });

  it('after "Show it", later list changes do not yank the table back (gate round 2)', async () => {
    api.pasteJob.mockResolvedValue({ created: false, id: 501, duplicateOf: 501 });
    const user = userEvent.setup();
    render(Pipeline);
    await screen.findByText('Company 1');
    await user.click(screen.getByRole('button', { name: /paste job/i }));
    await user.type(screen.getByLabelText(/^company$/i), 'Company 501');
    await user.click(screen.getByRole('button', { name: /add to pipeline/i }));
    await user.click(await screen.findByRole('button', { name: /show it/i }));
    await screen.findByText('Company 501');

    const viewport = screen.getByTestId('virtual-viewport');
    viewport.scrollTop = 0; // the user scrolls back to the top
    await fireEvent.scroll(viewport);
    await user.type(screen.getByLabelText(/search/i), 'company'); // matches every row
    expect(viewport.scrollTop).toBe(0);
    expect(await screen.findByText('Company 1')).toBeInTheDocument();
  });

  it('select all with 1000 rows selects all 1000 by ID', async () => {
    render(Pipeline);
    await screen.findByText('Company 1');
    await userEvent.click(screen.getByRole('checkbox', { name: /select all shown/i }));
    expect(screen.getByText(/1000 selected/i)).toBeInTheDocument();
  });

  it('R111: a new sort goes to the top; a list change does not', async () => {
    render(Pipeline);
    await screen.findByText('Company 1');
    const viewport = screen.getByTestId('virtual-viewport');
    viewport.scrollTop = 500 * 36;
    await fireEvent.scroll(viewport);
    await screen.findByText('Company 501');
    await userEvent.type(screen.getByLabelText(/search/i), 'company'); // matches every row
    expect(viewport.scrollTop).toBe(500 * 36);
    await userEvent.click(screen.getByRole('button', { name: 'Company' }));
    expect(viewport.scrollTop).toBe(0);
    expect(await screen.findByText('Company 1')).toBeInTheDocument();
  });
});

describe('R111 sorting the Pipeline', () => {
  const jobs = [
    { ...row(5, 'Umbrella', 'lead'), location: 'Łódź', createdAt: '2026-11-05T09:00:00Z' },
    { ...row(4, 'acme', 'offer'), location: '', createdAt: '2026-11-04T09:00:00Z' },
    { ...row(3, 'Globex', 'applied'), location: 'Austin', createdAt: '2026-11-03T09:00:00Z' },
    { ...row(2, 'Éclair', 'lead'), location: 'remote', createdAt: '2026-11-02T09:00:00Z' },
  ];

  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    api.listApplications.mockResolvedValue(jobs);
  });

  const heading = (name: string): HTMLElement => screen.getByRole('columnheader', { name });
  const sortBy = (name: string): Promise<void> => userEvent.click(within(heading(name)).getByRole('button', { name }));
  const order = (): number[] =>
    screen
      .getAllByRole('checkbox', { name: /^select /i })
      .filter((c) => c.hasAttribute('data-id'))
      .map((c) => Number(c.getAttribute('data-id')));

  it('R111: a second click reverses', async () => {
    render(Pipeline);
    await screen.findByText('acme');
    expect(order()).toEqual([5, 4, 3, 2]);
    await sortBy('Company');
    expect(order()).toEqual([4, 2, 3, 5]);
    await sortBy('Company');
    expect(order()).toEqual([5, 3, 2, 4]);
    // Added starts newest first; Stage in the pipeline's order; no location goes last.
    await sortBy('Stage');
    expect(order()).toEqual([5, 2, 3, 4]);
    await sortBy('Location');
    expect(order()).toEqual([3, 5, 2, 4]);
    await sortBy('Added');
    expect(order()).toEqual([5, 4, 3, 2]);
    await sortBy('Added');
    expect(order()).toEqual([2, 3, 4, 5]);
  });

  it('R111: only the sorted heading has a mark and aria-sort', async () => {
    render(Pipeline);
    await screen.findByText('acme');
    const marked = (): [string, string | null][] =>
      screen
        .getAllByRole('columnheader')
        .filter((h) => h.hasAttribute('aria-sort') || h.querySelector('svg') !== null)
        .map((h) => [h.textContent.trim(), h.querySelector('svg') && h.getAttribute('aria-sort')]);
    expect(marked()).toEqual([['Added', 'descending']]);
    await sortBy('Role');
    expect(marked()).toEqual([['Role', 'ascending']]);
    await sortBy('Role');
    expect(marked()).toEqual([['Role', 'descending']]);
  });

  it("R111: Notes and Actions don't sort", async () => {
    render(Pipeline);
    await screen.findByText('acme');
    for (const name of ['Notes', 'Actions']) expect(within(heading(name)).queryByRole('button')).toBeNull();
    for (const name of ['Company', 'Role', 'Location', 'Stage', 'Added']) {
      expect(within(heading(name)).getByRole('button', { name })).toBeInTheDocument();
    }
  });

  it('R111: Select All is the shown rows after a sort', async () => {
    render(Pipeline);
    await screen.findByText('acme');
    await userEvent.click(chip(/^Lead/));
    await sortBy('Company');
    expect(order()).toEqual([2, 5]);
    await userEvent.click(screen.getByRole('checkbox', { name: /select all shown/i }));
    expect(selectedIds()).toEqual([2, 5]);
    expect(screen.getByText(/2 selected/i)).toBeInTheDocument();
    // The selection is by job, so another sort keeps it.
    await sortBy('Company');
    expect(selectedIds()).toEqual([5, 2]);
  });

  it('R111: the choice survives a remount', async () => {
    const first = render(Pipeline);
    await screen.findByText('acme');
    await sortBy('Company');
    first.unmount();
    render(Pipeline);
    await screen.findByText('acme');
    expect(order()).toEqual([4, 2, 3, 5]);
    expect(heading('Company')).toHaveAttribute('aria-sort', 'ascending');
  });
});

describe('R45 Pipeline opened from Home', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.listApplications.mockResolvedValue([row(1, 'Acme', 'applied'), row(2, 'Globex', 'lead'), row(3, 'Initech', 'applied')]);
  });

  it('R110: Paste a job opens Pipeline ready to paste, that one time', async () => {
    api.listApplications.mockResolvedValue([]);
    openPipeline({ paste: true });
    const first = render(Pipeline);
    expect(await screen.findByRole('button', { name: /add to pipeline/i })).toBeInTheDocument();
    first.unmount();

    render(Pipeline);
    expect(await screen.findByRole('button', { name: 'Paste job' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /add to pipeline/i })).toBeNull();
  });

  it("a stage bar's stage filters the table, that one time", async () => {
    openPipeline({ stage: 'applied' });
    expect(get(route)).toBe('pipeline');
    const first = render(Pipeline);
    await screen.findByText('Acme');
    expect(screen.queryByText('Globex')).not.toBeInTheDocument();
    expect(chip(/^Applied/)).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByText(/2 of 3 shown/i)).toBeInTheDocument();
    first.unmount();

    render(Pipeline);
    await screen.findByText('Globex');
    expect(chip(/^All/)).toHaveAttribute('aria-pressed', 'true');
  });
});

describe('R46 and R47 the Applications table', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.listApplications.mockResolvedValue([
      { ...row(1, 'Acme', 'lead'), location: 'Remote', notes: 'Called Mia about the second round', draftWaiting: true },
      row(2, 'Globex', 'applied'),
      { ...row(3, 'Initech', 'lead'), role: 'Data Engineer' },
      { ...row(4, 'Umbrella', 'ghosted'), draftWaiting: true },
    ]);
  });

  it("has R46's columns in order", async () => {
    render(Pipeline);
    await screen.findByText('Acme');
    const table = screen.getByRole('table', { name: 'Applications' });
    expect(within(table).getAllByRole('columnheader').map((h) => h.textContent.trim())).toEqual([
      '',
      'Company',
      'Role',
      'Location',
      'Stage',
      'Added',
      'Notes',
      'Actions',
    ]);
    const acme = screen.getByRole('checkbox', { name: /select acme/i }).closest('[role="row"]');
    if (!(acme instanceof HTMLElement)) throw new Error('row missing');
    const cells = within(acme).getAllByRole('cell').map((c) => c.textContent.trim());
    expect(cells.slice(1, 4)).toEqual(['Acme', 'Role 1', 'Remote']);
    expect(within(acme).getByRole('combobox', { name: 'Stage for Acme' })).toHaveValue('lead');
    expect(cells[6]).toBe('Called Mia about the second round');
  });

  it('a stage chip shows only its rows; All shows them all again', async () => {
    render(Pipeline);
    await screen.findByText('Acme');
    await userEvent.click(chip(/^Lead/));
    expect(screen.getByText(/2 of 4 shown/i)).toBeInTheDocument();
    expect(screen.queryByText('Globex')).not.toBeInTheDocument();
    await userEvent.click(chip(/^All/));
    expect(screen.getByText(/4 of 4 shown/i)).toBeInTheDocument();
  });

  it('"Waiting for review" shows the rows with a letter to review, and Select all takes only those', async () => {
    render(Pipeline);
    await screen.findByText('Acme');
    await userEvent.click(chip(/^Waiting for review 2$/));
    expect(screen.getByText(/2 of 4 shown/i)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('checkbox', { name: /select all shown/i }));
    expect(selectedIds().sort()).toEqual([1, 4]);
  });

  it('search finds a company or a role, within the chip in force', async () => {
    render(Pipeline);
    await screen.findByText('Acme');
    await userEvent.type(screen.getByLabelText(/search/i), 'data eng');
    expect(screen.getByText(/1 of 4 shown/i)).toBeInTheDocument();
    expect(screen.getByText('Initech')).toBeInTheDocument();
    await userEvent.click(chip(/^Applied/));
    expect(screen.getByText(/0 of 4 shown/i)).toBeInTheDocument();
  });
});

