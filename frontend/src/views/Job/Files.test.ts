import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ApplicationRow, FileListing, LetterFile, LocateResult } from '../../lib/api';

vi.mock('../../lib/events', () => ({ onEntityChanged: () => () => {} }));

const DIR = 'C:\\Users\\ada\\Documents\\LeGaJ';
const file = (name: string, appId: number, folder = 'Cover Letters'): FileListing['files'][number] => ({
  path: `${DIR}\\${folder}\\${name}`,
  name,
  folder,
  kind: appId > 0 ? 'letter' : '',
  appId,
  company: appId === 7 ? 'Acme' : 'Globex',
  role: 'Dev',
  size: 2048,
  modified: '2026-12-01T09:00:00Z',
});

const listing: FileListing = {
  folder: DIR,
  chosen: true,
  truncated: false,
  files: [
    file('Acme - Dev.pdf', 7),
    file('Acme - Dev v2.pdf', 7),
    file('Globex - Dev.pdf', 9),
    file('My notes.txt', 0, ''),
  ],
};

const api = {
  listFiles: vi.fn<() => Promise<FileListing>>(),
  letterFile: vi.fn<(id: number) => Promise<LetterFile>>(),
  locateLetter: vi.fn<(id: number) => Promise<LocateResult>>(),
  remakeLetter: vi.fn<(id: number) => Promise<LetterFile>>(),
  openFile: vi.fn<(path: string) => Promise<void>>(() => Promise.resolve()),
  openPosting: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  openResume: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
};
vi.mock('../../lib/api', () => ({ api }));

const { default: Files } = await import('./Files.svelte');
const { navigate, route } = await import('../../lib/stores/route');
const { takeFilesIntent } = await import('../../lib/stores/filesIntent');

const row = (over: Partial<ApplicationRow> = {}): ApplicationRow => ({
  id: 7,
  company: 'Acme',
  role: 'Dev',
  location: '',
  url: 'https://jobs.example.com/7',
  stage: 'applied',
  source: 'clip',
  materials: 'letter',
  letterVersion: 2,
  notes: '',
  draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z',
  appliedAt: '2026-11-03T09:00:00Z',
  ...over,
});

const v2 = `${DIR}\\Cover Letters\\Acme - Dev v2.pdf`;

describe('R55/R58 the job page Files section', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    navigate('pipeline');
    takeFilesIntent();
    api.listFiles.mockResolvedValue(listing);
    api.letterFile.mockResolvedValue({ documentId: 5, path: v2, missing: false });
  });

  it("lists only this job's files", async () => {
    render(Files, { row: row(), onerror: () => {} });
    const list = await screen.findByRole('list', { name: 'Files for this job' });
    expect(within(list).getAllByRole('listitem').map((li) => li.querySelector('.name')?.textContent)).toEqual([
      'Acme - Dev.pdf',
      'Acme - Dev v2.pdf',
    ]);
    expect(screen.queryByText('Globex - Dev.pdf')).toBeNull();
    expect(screen.queryByText('My notes.txt')).toBeNull();
  });

  it('opens a file, the posting and the resume sent through the safe opener', async () => {
    const user = userEvent.setup();
    render(Files, { row: row(), onerror: () => {} });
    const list = await screen.findByRole('list', { name: 'Files for this job' });
    const second = within(list).getAllByRole('listitem')[1];
    if (!second) throw new Error('no second file');
    await user.click(within(second).getByRole('button', { name: 'Open' }));
    expect(api.openFile).toHaveBeenCalledWith(v2);
    await user.click(screen.getByRole('button', { name: 'Open posting' }));
    expect(api.openPosting).toHaveBeenCalledWith(7);
    await user.click(screen.getByRole('button', { name: 'Open resume sent' }));
    expect(api.openResume).toHaveBeenCalledWith(7);
  });

  it('Show in Files opens the Files tab with that file selected', async () => {
    const user = userEvent.setup();
    render(Files, { row: row(), onerror: () => {} });
    const list = await screen.findByRole('list', { name: 'Files for this job' });
    const second = within(list).getAllByRole('listitem')[1];
    if (!second) throw new Error('no second file');
    await user.click(within(second).getByRole('button', { name: 'Show in Files' }));
    expect(get(route)).toBe('files');
    expect(takeFilesIntent()).toEqual({ select: v2 });
  });

  it('a letter moved away reads "File not found"; Locate… points LeGaJ at it', async () => {
    api.letterFile.mockResolvedValue({ documentId: 5, path: v2, missing: true });
    const found = `${DIR}\\Cover Letters\\Sent\\Acme.pdf`;
    api.locateLetter.mockResolvedValueOnce({ cancelled: true, file: { documentId: 0, path: '', missing: false } });
    api.locateLetter.mockResolvedValueOnce({ cancelled: false, file: { documentId: 5, path: found, missing: false } });
    const user = userEvent.setup();
    render(Files, { row: row(), onerror: () => {} });
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('File not found: Acme - Dev v2.pdf');

    // Cancelling the dialog changes nothing.
    await user.click(within(alert).getByRole('button', { name: 'Locate…' }));
    expect(api.locateLetter).toHaveBeenCalledWith(7);
    expect(screen.getByRole('alert')).toBeInTheDocument();

    await user.click(within(screen.getByRole('alert')).getByRole('button', { name: 'Locate…' }));
    expect(await screen.findByRole('status')).toHaveTextContent('Found: Acme.pdf.');
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('a letter renamed outside LeGaJ while the page is open reads "File not found" once the window has focus again (G3-S3-4)', async () => {
    render(Files, { row: row(), onerror: () => {} });
    await screen.findByRole('list', { name: 'Files for this job' });
    expect(screen.queryByRole('alert')).toBeNull();
    api.letterFile.mockResolvedValue({ documentId: 5, path: v2, missing: true });
    api.listFiles.mockResolvedValue({ ...listing, files: listing.files.filter((f) => f.path !== v2) });
    window.dispatchEvent(new Event('focus'));
    expect(await screen.findByRole('alert')).toHaveTextContent('File not found: Acme - Dev v2.pdf');
    expect(api.listFiles).toHaveBeenCalledTimes(2);
  });

  it('a look again the file dialog started never undoes what Locate… found (G3R2-CR1)', async () => {
    api.letterFile.mockResolvedValue({ documentId: 5, path: v2, missing: true });
    const found = `${DIR}\\Cover Letters\\Sent\\Acme.pdf`;
    let located!: (r: LocateResult) => void;
    api.locateLetter.mockReturnValueOnce(new Promise((resolve) => (located = resolve)));
    const user = userEvent.setup();
    render(Files, { row: row(), onerror: () => {} });
    await user.click(within(await screen.findByRole('alert')).getByRole('button', { name: 'Locate…' }));
    // The dialog closes and the window gets focus back while Locate… is
    // still recording the file: that look reads the old, missing record.
    let stale!: (f: LetterFile) => void;
    api.letterFile.mockReturnValueOnce(new Promise((resolve) => (stale = resolve)));
    window.dispatchEvent(new Event('focus'));
    located({ cancelled: false, file: { documentId: 5, path: found, missing: false } });
    expect(await screen.findByRole('status')).toHaveTextContent('Found: Acme.pdf.');
    stale({ documentId: 5, path: v2, missing: true });
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('Make it again writes the approved letter again', async () => {
    api.letterFile.mockResolvedValue({ documentId: 5, path: v2, missing: true });
    api.remakeLetter.mockResolvedValue({ documentId: 6, path: v2, missing: false });
    const user = userEvent.setup();
    render(Files, { row: row(), onerror: () => {} });
    await user.click(within(await screen.findByRole('alert')).getByRole('button', { name: 'Make it again' }));
    expect(api.remakeLetter).toHaveBeenCalledWith(7);
    expect(await screen.findByRole('status')).toHaveTextContent('Made again as Acme - Dev v2.pdf.');
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('a look again begun while Make it again runs never undoes it (G3R2-CR1)', async () => {
    api.letterFile.mockResolvedValue({ documentId: 5, path: v2, missing: true });
    let made!: (f: LetterFile) => void;
    api.remakeLetter.mockReturnValueOnce(new Promise((resolve) => (made = resolve)));
    const user = userEvent.setup();
    render(Files, { row: row(), onerror: () => {} });
    await user.click(within(await screen.findByRole('alert')).getByRole('button', { name: 'Make it again' }));
    let stale!: (f: LetterFile) => void;
    api.letterFile.mockReturnValueOnce(new Promise((resolve) => (stale = resolve)));
    window.dispatchEvent(new Event('focus'));
    made({ documentId: 6, path: v2, missing: false });
    expect(await screen.findByRole('status')).toHaveTextContent('Made again as Acme - Dev v2.pdf.');
    stale({ documentId: 5, path: v2, missing: true });
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('a failure goes to the job page', async () => {
    api.openFile.mockRejectedValueOnce('That file is outside your LeGaJ folders.');
    const onerror = vi.fn<(m: string) => void>();
    const user = userEvent.setup();
    render(Files, { row: row(), onerror });
    const list = await screen.findByRole('list', { name: 'Files for this job' });
    const first = within(list).getAllByRole('listitem')[0];
    if (!first) throw new Error('no file');
    await user.click(within(first).getByRole('button', { name: 'Open' }));
    expect(onerror).toHaveBeenCalledWith('That file is outside your LeGaJ folders.');
  });

  it('a job with nothing yet says so; no letter, no file check', async () => {
    api.listFiles.mockResolvedValue({ ...listing, files: [] });
    render(Files, { row: row({ url: '', appliedAt: '', letterVersion: 0 }), onerror: () => {} });
    expect(await screen.findByText('No files yet.')).toBeInTheDocument();
    expect(api.letterFile).not.toHaveBeenCalled();
  });
});
