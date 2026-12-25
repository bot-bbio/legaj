import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it } from 'vitest';

const { default: SendWith } = await import('./SendWith.svelte');
const { mailClient } = await import('../lib/stores/mailClient');

const NOTE = 'Opens your default mail app. To change it: Windows Settings › Apps › Default apps.';

// The choice is kept per device: every test starts from a fresh store and storage.
beforeEach(() => {
  mailClient.set('gmail');
  localStorage.clear();
});

describe('R88 where the mail app is set', () => {
  it('R88: the note shows under My mail app', async () => {
    const user = userEvent.setup();
    render(SendWith);
    const select = screen.getByRole('combobox', { name: /^Send with/ });
    expect(screen.queryByText(NOTE)).not.toBeInTheDocument();
    expect(select).not.toHaveAttribute('aria-describedby');

    await user.selectOptions(select, 'mailto');
    const note = screen.getByText(NOTE);
    expect(note).toHaveClass('muted');
    expect(select).toHaveAccessibleDescription(NOTE);
    expect(localStorage.getItem('legaj.mailClient')).toBe('mailto');

    await user.selectOptions(select, 'gmail');
    expect(screen.queryByText(NOTE)).not.toBeInTheDocument();
    expect(select).not.toHaveAttribute('aria-describedby');
    expect(select).toHaveAccessibleDescription('');
  });

  it('R88: a saved My mail app shows the note at once', () => {
    mailClient.set('mailto');
    render(SendWith);
    const select = screen.getByRole('combobox', { name: /^Send with/ });
    expect(select).toHaveValue('mailto');
    expect(select).toHaveAccessibleDescription(NOTE);
  });

  it('R88: only My mail app has a note', async () => {
    const user = userEvent.setup();
    render(SendWith);
    const select = screen.getByRole('combobox', { name: /^Send with/ });
    for (const id of ['gmail', 'outlook', 'outlook365']) {
      await user.selectOptions(select, id);
      expect(select).not.toHaveAttribute('aria-describedby');
      expect(screen.queryByText(/default mail app/)).not.toBeInTheDocument();
    }
  });
});
