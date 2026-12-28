import { render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { CopyResult, FileEntry, FileListing, LetterMove, SaveFolder, SaveFolderPick } from '../lib/api';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

const ROOT = 'C:\\Users\\ada\\Documents\\LeGaJ';
const file = (name: string, folder: string, extra: Partial<FileEntry> = {}): FileEntry => ({
  path: `${ROOT}\\${folder ? `${folder}\\` : ''}${name}`,
  name,
  folder,
  kind: '',
  appId: 0,
  company: '',
  role: '',
  size: 1000,
  modified: '2026-11-01T10:00:00Z',
  ...extra,
});

// The backend lists newest first.
const letter = file('Acme - Dev v2.pdf', 'Cover Letters', { kind: 'letter', appId: 7, company: 'Acme', role: 'Dev', size: 48_000, modified: '2026-11-05T10:00:00Z' });
const resume = file('Resume.pdf', 'Resumes', { kind: 'resume', size: 92_000, modified: '2026-11-04T10:00:00Z' });
const notes = file('notes.txt', 'Old Docs', { size: 300, modified: '2026-11-03T10:00:00Z' });
const sheet = file('budget.xlsx', '', { size: 12_000, modified: '2026-11-02T10:00:00Z' });

const listing = (files: FileEntry[] = [letter, resume, notes, sheet]): FileListing => ({
  folder: ROOT,
  chosen: true,
  files,
  truncated: false,
});

const api = {
  listFiles: vi.fn<() => Promise<FileListing>>(),
  previewFile: vi.fn<(path: string) => Promise<string>>((p) => Promise.resolve(`/preview/${encodeURIComponent(p)}`)),
  openFile: vi.fn<(path: string) => Promise<void>>(() => Promise.resolve()),
  showInExplorer: vi.fn<(path: string) => Promise<void>>(() => Promise.resolve()),
  renameFile: vi.fn<(path: string, name: string) => Promise<string>>((p, n) => Promise.resolve(p.replace(/[^\\]+$/, n))),
  deleteFile: vi.fn<(path: string) => Promise<void>>(() => Promise.resolve()),
  deleteFilePermanently: vi.fn<(path: string) => Promise<void>>(() => Promise.resolve()),
  copyFileTo: vi.fn<(path: string) => Promise<CopyResult>>(() => Promise.resolve({ cancelled: false, path: 'D:\\Backup\\Resume.pdf' })),
  // The save folder and its picker (R101).
  showSaveFolder: vi.fn<() => Promise<void>>(() => Promise.resolve()),
  saveFolder: vi.fn<() => Promise<SaveFolder>>(() => Promise.resolve({ path: ROOT, chosen: true, synced: '' })),
  letterMove: vi.fn<() => Promise<LetterMove>>(() => Promise.resolve({ moved: 0, failed: [] })),
  pickSaveFolder: vi.fn<() => Promise<SaveFolderPick>>(),
  chooseSaveFolder: vi.fn<(path: string) => Promise<SaveFolder>>((path) => Promise.resolve({ path, chosen: true, synced: '' })),
};
vi.mock('../lib/api', () => ({ api }));

const { default: Files } = await import('./Files.svelte');
const { openFiles, takeFilesIntent } = await import('../lib/stores/filesIntent');
const { jobRoute, route } = await import('../lib/stores/route');

const names = (): string[] =>
  within(screen.getByRole('table', { name: 'Files' }))
    .getAllByRole('row')
    .slice(1)
    .map((r) => within(r).getAllByRole('cell')[0]?.textContent.trim() ?? '');

const rowOf = (name: string): HTMLElement => {
  const cell = within(screen.getByRole('table', { name: 'Files' })).getByText(name);
  const r = cell.closest('[role="row"]');
  if (!(r instanceof HTMLElement)) throw new Error(`${name} has no row`);
  return r;
};

const details = (): HTMLElement => screen.getByRole('region', { name: 'File details' });

beforeEach(() => {
  vi.clearAllMocks();
  api.listFiles.mockResolvedValue(listing());
});

describe('R58 the Files tab', () => {
  it('lists the save folder newest first, with Name, Job, Modified and Size', async () => {
    render(Files);
    expect(await screen.findByText('Acme - Dev v2.pdf')).toBeInTheDocument();
    expect(names()).toEqual(['Acme - Dev v2.pdf', 'Resume.pdf', 'notes.txt', 'budget.xlsx']);
    const headers = within(screen.getByRole('table', { name: 'Files' })).getAllByRole('columnheader').map((h) => h.textContent.trim());
    expect(headers).toEqual(['Name', 'Job', 'Modified', 'Size']);
    expect(within(rowOf('Acme - Dev v2.pdf')).getByRole('button', { name: 'Acme · Dev' })).toBeInTheDocument();
    expect(rowOf('Resume.pdf')).toHaveTextContent('90 KB');
    expect(screen.getByText(ROOT)).toBeInTheDocument();
  });

  it('chips filter by folder; search matches names; sort by Name or Size', async () => {
    const user = userEvent.setup();
    render(Files);
    await screen.findByText('Acme - Dev v2.pdf');
    await user.click(screen.getByRole('button', { name: 'Cover Letters' }));
    expect(names()).toEqual(['Acme - Dev v2.pdf']);
    expect(screen.getByRole('button', { name: 'Cover Letters' })).toHaveAttribute('aria-pressed', 'true');
    await user.click(screen.getByRole('button', { name: 'Resumes' }));
    expect(names()).toEqual(['Resume.pdf']);
    await user.click(screen.getByRole('button', { name: 'Old Docs' }));
    expect(names()).toEqual(['notes.txt']);
    await user.click(screen.getByRole('button', { name: 'All' }));

    await user.type(screen.getByRole('searchbox', { name: 'Search by name' }), 'PDF');
    expect(names()).toEqual(['Acme - Dev v2.pdf', 'Resume.pdf']);
    await user.clear(screen.getByRole('searchbox', { name: 'Search by name' }));

    await user.selectOptions(screen.getByRole('combobox', { name: 'Sort' }), 'name');
    expect(names()).toEqual(['Acme - Dev v2.pdf', 'budget.xlsx', 'notes.txt', 'Resume.pdf']);
    await user.selectOptions(screen.getByRole('combobox', { name: 'Sort' }), 'size');
    expect(names()).toEqual(['Resume.pdf', 'Acme - Dev v2.pdf', 'budget.xlsx', 'notes.txt']);
  });

  it('a letter’s Job opens its job page on Files', async () => {
    const user = userEvent.setup();
    render(Files);
    await user.click(await screen.findByRole('button', { name: 'Acme · Dev' }));
    expect(get(route)).toBe('pipeline');
    expect(get(jobRoute)).toEqual({ id: 7, section: 'files' });
    // The link goes to the job; it doesn't also pick the file.
    expect(api.previewFile).not.toHaveBeenCalled();
  });

  it('selecting a PDF or text file previews it through /preview/', async () => {
    const user = userEvent.setup();
    render(Files);
    await user.click(await screen.findByText('notes.txt'));
    expect(rowOf('notes.txt')).toHaveAttribute('aria-selected', 'true');
    const frame = await within(details()).findByTitle('Preview of notes.txt');
    expect(frame).toHaveAttribute('src', `/preview/${encodeURIComponent(notes.path)}`);
    expect(api.previewFile).toHaveBeenCalledWith(notes.path);

    await user.click(screen.getByText('budget.xlsx'));
    expect(await within(details()).findByText('No preview for this kind of file. Open it in its app.')).toBeInTheDocument();
    expect(api.previewFile).toHaveBeenCalledTimes(1);
  });

  it('Open, Show in Explorer and Copy to… act on the selected file', async () => {
    const user = userEvent.setup();
    render(Files);
    await user.click(await screen.findByText('Resume.pdf'));
    await user.click(within(details()).getByRole('button', { name: 'Open' }));
    expect(api.openFile).toHaveBeenCalledWith(resume.path);
    await user.click(within(details()).getByRole('button', { name: 'Show in Explorer' }));
    expect(api.showInExplorer).toHaveBeenCalledWith(resume.path);
    await user.click(within(details()).getByRole('button', { name: 'Copy to…' }));
    expect(api.copyFileTo).toHaveBeenCalledWith(resume.path);
    expect(await within(details()).findByText('Copied to D:\\Backup\\Resume.pdf.')).toBeInTheDocument();
  });

  it('Rename gives the file a new name and keeps it selected', async () => {
    const user = userEvent.setup();
    render(Files);
    await user.click(await screen.findByText('notes.txt'));
    await user.click(within(details()).getByRole('button', { name: 'Rename' }));
    const field = within(details()).getByRole('textbox', { name: 'New name' });
    expect(field).toHaveValue('notes.txt');
    api.listFiles.mockResolvedValue(listing([letter, resume, { ...notes, name: 'interview notes.txt', path: `${ROOT}\\Old Docs\\interview notes.txt` }, sheet]));
    await user.clear(field);
    await user.type(field, 'interview notes.txt{Enter}');
    expect(api.renameFile).toHaveBeenCalledWith(notes.path, 'interview notes.txt');
    expect(await within(details()).findByRole('heading', { name: 'interview notes.txt' })).toBeInTheDocument();
    expect(within(details()).getByRole('status')).toHaveTextContent('Renamed to interview notes.txt.');
  });

  it('Delete moves the file to the Recycle Bin and says so', async () => {
    const user = userEvent.setup();
    render(Files);
    await user.click(await screen.findByText('budget.xlsx'));
    api.listFiles.mockResolvedValue(listing([letter, resume, notes]));
    await user.click(within(details()).getByRole('button', { name: 'Delete' }));
    expect(api.deleteFile).toHaveBeenCalledWith(sheet.path);
    expect(await within(details()).findByRole('status')).toHaveTextContent(
      'budget.xlsx was moved to the Recycle Bin. Restore it from there to undo.',
    );
    await waitFor(() => expect(screen.queryByText('budget.xlsx')).not.toBeInTheDocument());
    expect(api.deleteFilePermanently).not.toHaveBeenCalled();
  });

  it('on a drive without a Recycle Bin, Delete asks before deleting for good', async () => {
    const user = userEvent.setup();
    api.deleteFile.mockRejectedValueOnce("That file's drive has no Recycle Bin, so deleting it can't be undone.");
    render(Files);
    await user.click(await screen.findByText('budget.xlsx'));
    await user.click(within(details()).getByRole('button', { name: 'Delete' }));
    const ask = await within(details()).findByRole('alertdialog', { name: 'Delete for good?' });
    expect(api.deleteFilePermanently).not.toHaveBeenCalled();
    await user.click(within(ask).getByRole('button', { name: 'Keep it' }));
    expect(api.deleteFilePermanently).not.toHaveBeenCalled();

    api.deleteFile.mockRejectedValueOnce("That file's drive has no Recycle Bin, so deleting it can't be undone.");
    await user.click(within(details()).getByRole('button', { name: 'Delete' }));
    await user.click(within(await within(details()).findByRole('alertdialog')).getByRole('button', { name: 'Delete for good' }));
    expect(api.deleteFilePermanently).toHaveBeenCalledWith(sheet.path);
  });

  it('a failed action says why and keeps the file selected', async () => {
    const user = userEvent.setup();
    api.openFile.mockRejectedValueOnce('That file is no longer in the save folder.');
    render(Files);
    await user.click(await screen.findByText('Resume.pdf'));
    await user.click(within(details()).getByRole('button', { name: 'Open' }));
    expect(await within(details()).findByRole('alert')).toHaveTextContent('That file is no longer in the save folder.');
    expect(within(details()).getByRole('heading', { name: 'Resume.pdf' })).toBeInTheDocument();
  });

  it('outside changes show on Refresh and when the window regains focus', async () => {
    const user = userEvent.setup();
    render(Files);
    await screen.findByText('Acme - Dev v2.pdf');
    api.listFiles.mockResolvedValue(listing([file('new.pdf', 'Old Docs'), letter, resume, notes, sheet]));
    await user.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(await screen.findByText('new.pdf')).toBeInTheDocument();
    api.listFiles.mockResolvedValue(listing([letter]));
    window.dispatchEvent(new Event('focus'));
    await waitFor(() => expect(names()).toEqual(['Acme - Dev v2.pdf']));
  });

  it('asks for a save folder when none is chosen', async () => {
    api.listFiles.mockResolvedValue({ folder: '', chosen: false, files: [], truncated: false });
    render(Files);
    expect(await screen.findByText(/Choose a save folder in Settings/)).toBeInTheDocument();
  });

  it('1,000 files render within 1 s, a screenful of rows at a time', async () => {
    api.listFiles.mockResolvedValue(
      listing(Array.from({ length: 1000 }, (_, i) => file(`Letter ${String(i).padStart(4, '0')}.pdf`, 'Cover Letters'))),
    );
    const t0 = performance.now();
    render(Files);
    await screen.findByText('Letter 0000.pdf');
    expect(performance.now() - t0).toBeLessThan(1000);
    expect(within(screen.getByRole('table', { name: 'Files' })).getAllByRole('row').length).toBeLessThanOrEqual(100);
  });
});

describe('R58 Show in Files', () => {
  it('lands on the Files tab with the file selected, once', async () => {
    openFiles({ select: letter.path.toUpperCase() });
    expect(get(route)).toBe('files');
    render(Files);
    const panel = await screen.findByRole('region', { name: 'File details' });
    expect(within(panel).getByRole('heading', { name: 'Acme - Dev v2.pdf' })).toBeInTheDocument();
    expect(rowOf('Acme - Dev v2.pdf')).toHaveAttribute('aria-selected', 'true');
    // Taken as the tab opened: a later visit opens plain.
    expect(takeFilesIntent()).toBeNull();
  });

  it('scrolls the list to a file far down it', async () => {
    const many = Array.from({ length: 1000 }, (_, i) => file(`Letter ${String(i).padStart(4, '0')}.pdf`, 'Cover Letters'));
    api.listFiles.mockResolvedValue(listing(many));
    openFiles({ select: many[900]?.path ?? '' });
    render(Files);
    const table = await screen.findByRole('table', { name: 'Files' });
    expect(await within(table).findByText('Letter 0900.pdf')).toBeInTheDocument();
    expect(within(table).queryByText('Letter 0000.pdf')).not.toBeInTheDocument();
  });
});

describe('R101 the save folder from Files', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.listFiles.mockResolvedValue(listing());
  });

  it('R101: double-clicking the path opens it in Explorer', async () => {
    const user = userEvent.setup();
    render(Files);
    const path = await screen.findByRole('button', { name: ROOT });
    await user.click(path);
    expect(api.showSaveFolder).not.toHaveBeenCalled();
    await user.dblClick(path);
    expect(api.showSaveFolder).toHaveBeenCalledTimes(1);
  });

  it('R101: Enter on the path opens it too, and a failure says why', async () => {
    const user = userEvent.setup();
    api.showSaveFolder.mockRejectedValueOnce('LeGaJ couldn’t open that folder.');
    render(Files);
    (await screen.findByRole('button', { name: ROOT })).focus();
    await user.keyboard('{Enter}');
    expect(api.showSaveFolder).toHaveBeenCalledTimes(1);
    expect(await screen.findByRole('alert')).toHaveTextContent('LeGaJ couldn’t open that folder.');
  });

  it('R101: Change folder… opens the save-folder picker, and a choice lists the new folder', async () => {
    const user = userEvent.setup();
    const picked = 'D:\\Jobs\\LeGaJ';
    api.pickSaveFolder.mockResolvedValue({ cancelled: false, current: false, check: { path: picked, ok: true, reason: '', synced: '', exists: false } });
    render(Files);
    await screen.findByRole('button', { name: ROOT });
    expect(screen.queryByRole('region', { name: 'Change the save folder' })).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Change folder…' }));
    const picker = await screen.findByRole('region', { name: 'Change the save folder' });
    await waitFor(() => expect(api.pickSaveFolder).toHaveBeenCalledTimes(1));
    expect(await within(picker).findByText(picked)).toBeInTheDocument();
    expect(within(picker).getByText('Saves to:')).toBeInTheDocument();
    expect(api.chooseSaveFolder).not.toHaveBeenCalled();

    const before = api.listFiles.mock.calls.length;
    await user.click(within(picker).getByRole('button', { name: 'Move LeGaJ’s files here' }));
    expect(api.chooseSaveFolder).toHaveBeenCalledWith(picked);
    expect(await within(picker).findByRole('status')).toHaveTextContent(`LeGaJ saves your documents in ${picked}.`);
    await waitFor(() => expect(api.listFiles.mock.calls.length).toBeGreaterThan(before));
  });

  it('R101: Change folder… is there before any folder is chosen', async () => {
    const user = userEvent.setup();
    api.listFiles.mockResolvedValue({ ...listing([]), chosen: false });
    api.saveFolder.mockResolvedValue({ path: ROOT, chosen: false, synced: '' });
    api.pickSaveFolder.mockResolvedValue({ cancelled: true, current: false, check: { path: '', ok: false, reason: '', synced: '', exists: false } });
    render(Files);
    await user.click(await screen.findByRole('button', { name: 'Change folder…' }));
    const picker = await screen.findByRole('region', { name: 'Change the save folder' });
    expect(await within(picker).findByRole('button', { name: 'Use this folder' })).toBeInTheDocument();
  });
});
