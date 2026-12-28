import { render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ResumeArrangement, ResumeLayout } from '../lib/api';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

const parts = [
  { id: 'experience', title: 'Professional Experience' },
  { id: 'education', title: 'Education' },
  { id: 'section:pub', title: 'Published Research' },
  { id: 'section:talks', title: 'Conference Presentations' },
];
let saved: ResumeArrangement;

const api = {
  resumeLayout: vi.fn<() => Promise<ResumeArrangement>>(),
  saveResumeLayout: vi.fn<(l: ResumeLayout) => Promise<ResumeArrangement>>(),
};
vi.mock('../lib/api', () => ({ api }));

const { default: ResumeArrange } = await import('./ResumeArrange.svelte');

const open = async (): Promise<void> => {
  await userEvent.click(screen.getByRole('button', { name: 'Arrange sections' }));
  await screen.findByRole('combobox', { name: 'Education' });
};
const where = (title: string): HTMLSelectElement => screen.getByRole('combobox', { name: title });
const options = (title: string): string[] => Array.from(where(title).options).map((o) => o.text);

describe('R121 Arrange sections', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    saved = { parts, groups: [] };
    api.resumeLayout.mockImplementation(() => Promise.resolve(saved));
    api.saveResumeLayout.mockImplementation((l) => {
      saved = { parts, groups: l.groups };
      return Promise.resolve(saved);
    });
  });

  it('R121: each section offers its own heading or under another', async () => {
    render(ResumeArrange);
    // Nothing is asked of Go until it's opened.
    expect(api.resumeLayout).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Arrange sections' })).toHaveAttribute('aria-expanded', 'false');
    await open();
    expect(screen.getByRole('button', { name: 'Arrange sections' })).toHaveAttribute('aria-expanded', 'true');
    for (const p of parts) expect(where(p.title).value).toBe('');
    expect(options('Published Research')).toEqual([
      'Its own heading',
      'Under Professional Experience',
      'Under Education',
      'Under Conference Presentations',
    ]);
  });

  it('R121: putting one under another saves at once and shows the heading', async () => {
    render(ResumeArrange);
    await open();
    await userEvent.selectOptions(where('Published Research'), 'Under Education');
    expect(api.saveResumeLayout).toHaveBeenCalledWith({ groups: [{ heading: 'Education and Published Research', parts: ['education', 'section:pub'] }] });
    const heading = await screen.findByRole('textbox', { name: 'Heading for Education' });
    expect(heading).toHaveValue('Education and Published Research');
    expect(where('Published Research').value).toBe('education');

    // A second joins the same group and heading.
    await userEvent.selectOptions(where('Conference Presentations'), 'Under Education');
    expect(api.saveResumeLayout).toHaveBeenLastCalledWith({
      groups: [{ heading: 'Education and Published Research', parts: ['education', 'section:pub', 'section:talks'] }],
    });

    // And back to its own heading.
    await waitFor(() => expect(where('Conference Presentations').value).toBe('education'));
    await userEvent.selectOptions(where('Conference Presentations'), 'Its own heading');
    expect(api.saveResumeLayout).toHaveBeenLastCalledWith({ groups: [{ heading: 'Education and Published Research', parts: ['education', 'section:pub'] }] });
  });

  it('R121: the list stays off until the saved groups are read back, so a quick second change keeps the first', async () => {
    render(ResumeArrange);
    await open();
    let readBack = (): void => {};
    api.resumeLayout.mockImplementationOnce(
      () =>
        new Promise<ResumeArrangement>((done) => {
          readBack = () => done(saved);
        }),
    );
    await userEvent.selectOptions(where('Published Research'), 'Under Education');
    await waitFor(() => expect(api.resumeLayout).toHaveBeenCalledTimes(2));
    await new Promise((r) => setTimeout(r, 20));
    // Saved, and not yet read back: nothing here can be changed.
    expect(where('Conference Presentations')).toBeDisabled();
    readBack();
    await waitFor(() => expect(where('Conference Presentations')).toBeEnabled());
    await userEvent.selectOptions(where('Conference Presentations'), 'Under Education');
    expect(api.saveResumeLayout).toHaveBeenLastCalledWith({
      groups: [{ heading: 'Education and Published Research', parts: ['education', 'section:pub', 'section:talks'] }],
    });
  });

  it('R121: the heading’s wording saves, and a refused one goes back', async () => {
    saved = { parts, groups: [{ heading: 'Education and Published Research', parts: ['education', 'section:pub'] }] };
    render(ResumeArrange);
    await open();
    const heading = screen.getByRole('textbox', { name: 'Heading for Education' });
    await userEvent.clear(heading);
    await userEvent.type(heading, 'Education and Research');
    await userEvent.tab();
    expect(api.saveResumeLayout).toHaveBeenCalledWith({ groups: [{ heading: 'Education and Research', parts: ['education', 'section:pub'] }] });
    await waitFor(() => expect(heading).toHaveValue('Education and Research'));

    api.saveResumeLayout.mockRejectedValueOnce('Give each group of sections a heading.');
    await userEvent.clear(heading);
    await userEvent.tab();
    expect(await screen.findByRole('alert')).toHaveTextContent('Give each group of sections a heading.');
    expect(heading).toHaveValue('Education and Research');
  });

  it('R121: a refused move goes back to where it was', async () => {
    render(ResumeArrange);
    await open();
    api.saveResumeLayout.mockRejectedValueOnce("LeGaJ couldn't save your settings. Try again.");
    await userEvent.selectOptions(where('Published Research'), 'Under Education');
    expect(await screen.findByRole('alert')).toHaveTextContent("LeGaJ couldn't save your settings. Try again.");
    expect(where('Published Research').value).toBe('');
  });

  it('R121: a section with others under it can’t go under one, nor can one go under it from under another', async () => {
    saved = { parts, groups: [{ heading: 'Education and Research', parts: ['education', 'section:pub'] }] };
    render(ResumeArrange);
    await open();
    expect(where('Education')).toBeDisabled();
    expect(where('Published Research')).toBeEnabled();
    expect(options('Conference Presentations')).toEqual(['Its own heading', 'Under Professional Experience', 'Under Education']);
  });

  it('R121: with fewer than two sections there is nothing to arrange', async () => {
    saved = { parts: parts.slice(0, 1), groups: [] };
    render(ResumeArrange);
    await userEvent.click(screen.getByRole('button', { name: 'Arrange sections' }));
    expect(await screen.findByText(/two sections or more/)).toBeInTheDocument();
    expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
  });
});
