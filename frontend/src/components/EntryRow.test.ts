import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { createRawSnippet } from 'svelte';
import { describe, expect, it, vi } from 'vitest';

import EntryRow from './EntryRow.svelte';

const html = (markup: string) => createRawSnippet(() => ({ render: () => markup }));
const details = html('<ul><li>Notes A-G</li></ul>');
const children = html('<label>Company <input type="text" /></label>');
const base = { title: 'Analyst, Babbage & Co', legend: 'Experience 1', onremove: () => {}, children };

describe('R113 an entry’s short row', () => {
  it('R113: a title shows and hides the details, by mouse and keyboard, with no field on screen', async () => {
    const user = userEvent.setup();
    render(EntryRow, { ...base, details });
    const title = screen.getByRole('button', { name: 'Analyst, Babbage & Co' });
    expect(title).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByText('Notes A-G')).not.toBeInTheDocument();

    await user.click(title);
    expect(title).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('Notes A-G')).toBeVisible();
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    await user.click(title);
    expect(screen.queryByText('Notes A-G')).not.toBeInTheDocument();

    title.focus();
    await user.keyboard('{Enter}');
    expect(screen.getByText('Notes A-G')).toBeVisible();
    await user.keyboard(' ');
    expect(screen.queryByText('Notes A-G')).not.toBeInTheDocument();
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
  });

  it('R113: nothing to show means no button', () => {
    render(EntryRow, { ...base, line: 'Calculus, Algebra' });
    expect(screen.getByRole('heading', { name: 'Analyst, Babbage & Co' })).toBeInTheDocument();
    expect(screen.getByText('Calculus, Algebra')).toBeInTheDocument();
    expect(screen.getAllByRole('button').map((b) => b.getAttribute('aria-label'))).toEqual(['Edit Analyst, Babbage & Co']);
  });

  it('R113: the muted line holds the dates, then the tags', () => {
    render(EntryRow, { ...base, line: 'Jan 2024 to now', tags: ['Sales', 'Research'] });
    expect(screen.getByText('Jan 2024 to now · Tags: Sales, Research')).toBeInTheDocument();
  });

  it('R113: Edit opens the form at its first field, and Done puts the row back', async () => {
    const user = userEvent.setup();
    render(EntryRow, { ...base, details });
    await user.click(screen.getByRole('button', { name: 'Edit Analyst, Babbage & Co' }));
    expect(screen.getByRole('group', { name: 'Experience 1' })).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Company' })).toHaveFocus();
    await user.click(screen.getByRole('button', { name: 'Done' }));
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Edit Analyst, Babbage & Co' })).toHaveFocus();
  });

  it('R113: Done stays open on a field it can’t read', async () => {
    const user = userEvent.setup();
    render(EntryRow, { ...base, children: html('<label>Start <input type="text" aria-invalid="true" /></label>') });
    await user.click(screen.getByRole('button', { name: /^Edit/ }));
    await user.click(screen.getByRole('button', { name: 'Done' }));
    expect(screen.getByRole('textbox', { name: 'Start' })).toHaveFocus();
  });

  it('R113: a new entry starts as its form, and Remove asks for its removal', async () => {
    const user = userEvent.setup();
    const onremove = vi.fn();
    render(EntryRow, { ...base, fresh: true, onremove });
    expect(screen.getByRole('textbox', { name: 'Company' })).toHaveFocus();
    await user.click(screen.getByRole('button', { name: 'Remove' }));
    expect(onremove).toHaveBeenCalledTimes(1);
  });
});
