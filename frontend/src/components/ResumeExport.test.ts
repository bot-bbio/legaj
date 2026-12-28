import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ResumeExport, ResumeFileView, SaveFolder } from '../lib/api';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

const cv: ResumeFileView = { id: 1, fileName: 'cv.pdf', sizeBytes: 2048, uploadedAt: '2026-10-01T09:00:00Z' };
const noResume: ResumeFileView = { id: 0, fileName: '', sizeBytes: 0, uploadedAt: '' };
const PATH = 'C:\\Users\\ada\\Documents\\LeGaJ\\Resumes\\Ada Lovelace - Resume.pdf';

const api = {
  currentResume: vi.fn<() => Promise<ResumeFileView>>(),
  exportResume: vi.fn<(useAsCurrent: boolean) => Promise<ResumeExport>>(),
  saveFolder: vi.fn<() => Promise<SaveFolder>>(),
};
vi.mock('../lib/api', () => ({ api }));

const { default: ResumeExportButton } = await import('./ResumeExport.svelte');

const box = (): HTMLElement => screen.getByRole('checkbox', { name: 'Use as my current resume' });

describe('R104 Export resume (PDF)', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.currentResume.mockResolvedValue(cv);
    api.exportResume.mockImplementation((useAsCurrent) => Promise.resolve({ path: PATH, current: useAsCurrent }));
    api.saveFolder.mockResolvedValue({ path: 'C:\\Users\\ada\\Documents\\LeGaJ', chosen: true, synced: '' });
  });

  it('R104: Export saves and shows where', async () => {
    render(ResumeExportButton, { onfolder: vi.fn() });
    await screen.findByRole('checkbox', { name: 'Use as my current resume' });
    await userEvent.click(screen.getByRole('button', { name: 'Export resume (PDF)' }));
    expect(api.exportResume).toHaveBeenCalledWith(false);
    const status = await screen.findByRole('status');
    expect(status).toHaveTextContent(`Saved to ${PATH}.`);
    expect(status).not.toHaveTextContent('current resume');
  });

  it('R104: the box is unticked when a resume exists', async () => {
    render(ResumeExportButton, { onfolder: vi.fn() });
    expect(await screen.findByRole('checkbox', { name: 'Use as my current resume' })).not.toBeChecked();
    await userEvent.click(box());
    await userEvent.click(screen.getByRole('button', { name: 'Export resume (PDF)' }));
    expect(api.exportResume).toHaveBeenCalledWith(true);
    expect(await screen.findByRole('status')).toHaveTextContent('It’s now your current resume: new applications will use it.');
    // The current resume is read again, and the box is unticked for the next export.
    expect(api.currentResume).toHaveBeenCalledTimes(2);
    expect(box()).not.toBeChecked();
  });

  it('R104: with no resume yet there is no box, and the export becomes the current one', async () => {
    api.currentResume.mockResolvedValue(noResume);
    api.exportResume.mockResolvedValue({ path: PATH, current: true });
    render(ResumeExportButton, { onfolder: vi.fn() });
    await userEvent.click(await screen.findByRole('button', { name: 'Export resume (PDF)' }));
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    expect(api.exportResume).toHaveBeenCalledWith(false);
    expect(await screen.findByRole('status')).toHaveTextContent('It’s now your current resume');
  });

  it('R104: no save folder shows the link to choose one', async () => {
    api.exportResume.mockRejectedValue('Choose a save folder first.');
    api.saveFolder.mockResolvedValue({ path: 'C:\\Users\\ada\\Documents\\LeGaJ', chosen: false, synced: '' });
    const onfolder = vi.fn();
    render(ResumeExportButton, { onfolder });
    await userEvent.click(await screen.findByRole('button', { name: 'Export resume (PDF)' }));
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('Choose a save folder first.');
    await userEvent.click(await screen.findByRole('button', { name: 'Choose a save folder' }));
    expect(onfolder).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('R104: another refusal shows its message alone', async () => {
    api.exportResume.mockRejectedValue('Add your name first.');
    render(ResumeExportButton, { onfolder: vi.fn() });
    await userEvent.click(await screen.findByRole('button', { name: 'Export resume (PDF)' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Add your name first.');
    expect(screen.queryByRole('button', { name: 'Choose a save folder' })).not.toBeInTheDocument();
  });

  it('R104: a step that saves first can stop the export', async () => {
    const prepare = vi.fn(() => Promise.resolve(false));
    render(ResumeExportButton, { onfolder: vi.fn(), label: 'Export as PDF', prepare });
    await userEvent.click(await screen.findByRole('button', { name: 'Export as PDF' }));
    expect(prepare).toHaveBeenCalledTimes(1);
    expect(api.exportResume).not.toHaveBeenCalled();
  });

  it('R104: off while the profile has unsaved changes, saying why', async () => {
    render(ResumeExportButton, { onfolder: vi.fn(), unsaved: true });
    expect(await screen.findByRole('button', { name: 'Export resume (PDF)' })).toBeDisabled();
    expect(screen.getByText('Save your profile changes first to export them.')).toBeInTheDocument();
  });
});
