import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { ApplicationRow, DeleteResult, LetterFile, SaveFolder, StageResult, UndoResult } from '../lib/api';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

const row = (id: number, company: string, stage: string): ApplicationRow => ({
  id, company, role: `Role ${id}`, location: '', url: '', stage, source: 'paste', materials: 'letter', letterVersion: 0, notes: '', draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z', appliedAt: '',
});

const api = {
  listApplications: vi.fn<() => Promise<ApplicationRow[]>>(),
  setStage: vi.fn<(ids: number[], stage: string) => Promise<StageResult>>(),
  deleteApplications: vi.fn<(ids: number[]) => Promise<DeleteResult>>(),
  undoDelete: vi.fn<(id: string) => Promise<UndoResult>>(),
  openPosting: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  openResume: vi.fn<(id: number) => Promise<void>>(() => Promise.reject('No resume has been uploaded yet.')),
  letterFile: vi.fn<(id: number) => Promise<LetterFile>>(),
  // Windows ignores case, and a folder may end in a backslash.
  saveFolder: vi.fn<() => Promise<SaveFolder>>(() =>
    Promise.resolve({ path: 'C:\\Users\\ME\\Documents\\LeGaJ\\', chosen: true, synced: '' }),
  ),
};
vi.mock('../lib/api', () => ({ api }));

const { default: Pipeline } = await import('./Pipeline.svelte');
const { takeFilesIntent } = await import('../lib/stores/filesIntent');

async function selectRows(user: ReturnType<typeof userEvent.setup>, ...ids: number[]): Promise<void> {
  await screen.findByRole('checkbox', { name: /select acme/i });
  for (const id of ids) {
    const box = screen.getAllByRole('checkbox').find((c) => c.getAttribute('data-id') === String(id));
    if (!box) throw new Error(`row ${id} missing`);
    await user.click(box);
  }
}

describe('R13 delete and undo', () => {
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.clearAllMocks();
    api.listApplications.mockResolvedValue([row(1, 'Acme', 'applied'), row(2, 'Globex', 'lead'), row(3, 'Initech', 'lead')]);
    api.deleteApplications.mockImplementation((ids) => Promise.resolve({ undoId: 'u1', ids: [...ids].sort() }));
    api.undoDelete.mockResolvedValue({ ids: [1, 3], skipped: [], mergedInto: [] });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it('the undo toast calls undo within 10 s', async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(Pipeline);
    await selectRows(user, 1, 3);
    await user.click(screen.getByRole('button', { name: /^delete/i }));

    expect(api.deleteApplications).toHaveBeenCalledTimes(1);
    expect([...(api.deleteApplications.mock.calls[0]?.[0] ?? [])].sort()).toEqual([1, 3]);
    const toast = await screen.findByRole('status');
    expect(toast).toHaveTextContent(/deleted 2 applications/i);

    await vi.advanceTimersByTimeAsync(9000);
    await user.click(within(toast).getByRole('button', { name: /undo/i }));
    expect(api.undoDelete).toHaveBeenCalledWith('u1');
  });

  it('the toast closes after 10 s, after which undo is gone', async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(Pipeline);
    await selectRows(user, 2);
    await user.click(screen.getByRole('button', { name: /^delete/i }));
    expect(await screen.findByRole('status')).toHaveTextContent(/deleted 1 application\b/i);

    await vi.advanceTimersByTimeAsync(10_000);
    expect(screen.queryByRole('button', { name: /undo/i })).not.toBeInTheDocument();
    expect(api.undoDelete).not.toHaveBeenCalled();
  });

  it('closes before the backend purges, so Undo is never offered when it can no longer work (gate CR7)', async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(Pipeline);
    await selectRows(user, 2);
    await user.click(screen.getByRole('button', { name: /^delete/i }));
    await screen.findByRole('status');
    await vi.advanceTimersByTimeAsync(9_600);
    expect(screen.queryByRole('button', { name: /undo/i })).not.toBeInTheDocument();
  });

  it('a second delete keeps the first one undoable (gate C8)', async () => {
    let n = 0;
    api.deleteApplications.mockImplementation((ids) => Promise.resolve({ undoId: `u${++n}`, ids: [...ids] }));
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(Pipeline);
    await selectRows(user, 1);
    await user.click(screen.getByRole('button', { name: /^delete/i }));
    await selectRows(user, 2);
    await user.click(screen.getByRole('button', { name: /^delete/i }));

    const undos = await screen.findAllByRole('button', { name: /undo/i });
    expect(undos).toHaveLength(2);
    const first = undos[0];
    if (!first) throw new Error('missing');
    await user.click(first);
    expect(api.undoDelete).toHaveBeenCalledWith('u1');
  });

  it('keeps the partial-restore note until closed (gate CR7)', async () => {
    api.undoDelete.mockResolvedValue({ ids: [1], skipped: [3], mergedInto: [7] });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(Pipeline);
    await selectRows(user, 1, 3);
    await user.click(screen.getByRole('button', { name: /^delete/i }));
    await user.click(within(await screen.findByRole('status')).getByRole('button', { name: /undo/i }));
    expect(await screen.findByText(/moved to the job you added again/i)).toBeInTheDocument();
    await vi.advanceTimersByTimeAsync(15_000);
    expect(screen.getByText(/moved to the job you added again/i)).toBeInTheDocument();
  });

  it('reports rows Undo could not bring back', async () => {
    api.undoDelete.mockResolvedValue({ ids: [1], skipped: [3], mergedInto: [7] });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(Pipeline);
    await selectRows(user, 1, 3);
    await user.click(screen.getByRole('button', { name: /^delete/i }));
    await user.click(within(await screen.findByRole('status')).getByRole('button', { name: /undo/i }));
    expect(await screen.findByText(/1 couldn.t be restored/i)).toBeInTheDocument();
  });
});

describe('R49 bulk moves to any stage, with no Reopen', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.listApplications.mockResolvedValue([row(1, 'Acme', 'rejected'), row(2, 'Globex', 'offer')]);
    api.setStage.mockResolvedValue({ changed: [1, 2], skipped: [] });
  });

  it('offers every stage, Ghosted included, and moves a Rejected row straight back', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await selectRows(user, 1, 2);
    const options = within(screen.getByLabelText(/move selected to/i)).getAllByRole('option').map((o) => o.textContent);
    expect(options).toEqual(['Lead', 'Ready', 'Applied', 'Interviewing', 'Offer', 'Rejected', 'Withdrawn', 'Ghosted']);
    await user.selectOptions(screen.getByLabelText(/move selected to/i), 'lead');
    await user.click(screen.getByRole('button', { name: /^move$/i }));
    expect(await screen.findByText(/2 moved/i)).toBeInTheDocument();
    expect(api.setStage).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('button', { name: /reopen/i })).not.toBeInTheDocument();
  });
});

describe('R12 bulk stage change', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.listApplications.mockResolvedValue([row(1, 'Acme', 'offer'), row(2, 'Globex', 'lead'), row(3, 'Initech', 'lead')]);
    api.setStage.mockResolvedValue({ changed: [2], skipped: [{ id: 1, reason: 'That application no longer exists.' }] });
  });

  it('moves exactly the selected IDs and reports refused rows', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await selectRows(user, 1, 2);
    await user.selectOptions(screen.getByLabelText(/move selected to/i), 'lead');
    await user.click(screen.getByRole('button', { name: /^move$/i }));

    const [ids, stage] = api.setStage.mock.calls[0] ?? [[], ''];
    expect([...ids].sort()).toEqual([1, 2]);
    expect(stage).toBe('lead');
    expect(await screen.findByText(/1 moved/i)).toBeInTheDocument();
    expect(screen.getByText(/no longer exists/i)).toBeInTheDocument();
  });
});

describe('R33/R10 row links', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.listApplications.mockResolvedValue([
      { ...row(1, 'Acme', 'applied'), url: 'https://jobs.lever.co/acme/1', appliedAt: '2026-11-02T09:00:00Z', letterVersion: 2 },
      row(2, 'Globex', 'lead'),
    ]);
    takeFilesIntent();
  });

  it('Show in Files opens the Files tab on the letter, and only for rows that have one (R48)', async () => {
    const user = userEvent.setup();
    const path = 'C:\\Users\\me\\Documents\\LeGaJ\\Cover Letters\\Acme - Role 1.pdf';
    api.letterFile.mockResolvedValue({ documentId: 7, path, missing: false });
    render(Pipeline);
    const acme = (await screen.findByRole('checkbox', { name: /select acme/i })).closest('[role="row"]');
    if (!(acme instanceof HTMLElement)) throw new Error('row missing');
    await user.click(within(acme).getByRole('button', { name: 'Actions for Acme' }));
    await user.click(within(screen.getByRole('group', { name: 'Actions for Acme' })).getByRole('button', { name: 'Show in Files' }));
    expect(api.letterFile).toHaveBeenCalledWith(1);
    await vi.waitFor(() => expect(takeFilesIntent()).toEqual({ select: path }));

    const globex = screen.getByRole('checkbox', { name: /select globex/i }).closest('[role="row"]');
    if (!(globex instanceof HTMLElement)) throw new Error('row missing');
    await user.click(within(globex).getByRole('button', { name: 'Actions for Globex' }));
    expect(within(screen.getByRole('group', { name: 'Actions for Globex' })).queryByRole('button', { name: 'Show in Files' })).not.toBeInTheDocument();
  });

  it('Show in Files says so for a letter still in LeGaJ’s data folder, which Files doesn’t list', async () => {
    const user = userEvent.setup();
    api.letterFile.mockResolvedValue({
      documentId: 7, path: 'C:\\Users\\me\\AppData\\Local\\LeGaJ\\documents\\1_Acme\\letter_v2.pdf', missing: false,
    });
    render(Pipeline);
    const acme = (await screen.findByRole('checkbox', { name: /select acme/i })).closest('[role="row"]');
    if (!(acme instanceof HTMLElement)) throw new Error('row missing');
    await user.click(within(acme).getByRole('button', { name: 'Actions for Acme' }));
    await user.click(within(screen.getByRole('group', { name: 'Actions for Acme' })).getByRole('button', { name: 'Show in Files' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/still in LeGaJ’s data folder/);
    expect(takeFilesIntent()).toBeNull();
  });

  it('Show in Files says so when the letter file is missing, and stays put', async () => {
    const user = userEvent.setup();
    api.letterFile.mockResolvedValue({ documentId: 7, path: 'C:\\gone.pdf', missing: true });
    render(Pipeline);
    const acme = (await screen.findByRole('checkbox', { name: /select acme/i })).closest('[role="row"]');
    if (!(acme instanceof HTMLElement)) throw new Error('row missing');
    await user.click(within(acme).getByRole('button', { name: 'Actions for Acme' }));
    await user.click(within(screen.getByRole('group', { name: 'Actions for Acme' })).getByRole('button', { name: 'Show in Files' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/isn’t in your save folder any more/);
    expect(takeFilesIntent()).toBeNull();
  });

  it('opens the posting through the backend, and only for rows that have one', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    const acme = (await screen.findByRole('checkbox', { name: /select acme/i })).closest('[role="row"]');
    if (!(acme instanceof HTMLElement)) throw new Error('row missing');
    await user.click(within(acme).getByRole('button', { name: 'Actions for Acme' }));
    await user.click(within(screen.getByRole('group', { name: 'Actions for Acme' })).getByRole('button', { name: 'Open posting' }));
    expect(api.openPosting).toHaveBeenCalledWith(1);

    const globex = screen.getByRole('checkbox', { name: /select globex/i }).closest('[role="row"]');
    if (!(globex instanceof HTMLElement)) throw new Error('row missing');
    await user.click(within(globex).getByRole('button', { name: 'Actions for Globex' }));
    const actions = screen.getByRole('group', { name: 'Actions for Globex' });
    expect(within(actions).queryByRole('button', { name: 'Open posting' })).not.toBeInTheDocument();
  });

  it('shows why the resume could not be opened', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    const acme = (await screen.findByRole('checkbox', { name: /select acme/i })).closest('[role="row"]');
    if (!(acme instanceof HTMLElement)) throw new Error('row missing');
    await user.click(within(acme).getByRole('button', { name: 'Actions for Acme' }));
    await user.click(within(screen.getByRole('group', { name: 'Actions for Acme' })).getByRole('button', { name: 'Open resume sent' }));
    expect(api.openResume).toHaveBeenCalledWith(1);
    expect(await screen.findByRole('alert')).toHaveTextContent('No resume has been uploaded yet.');
  });
});
