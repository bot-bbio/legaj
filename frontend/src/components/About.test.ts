import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

const api = {
  version: vi.fn<() => Promise<string>>(() => Promise.resolve('2.0.0')),
  openURL: vi.fn<(u: string) => Promise<void>>(() => Promise.resolve()),
};
vi.mock('../lib/api', () => ({ api }));

const { default: About } = await import('./About.svelte');

describe('R41 about line', () => {
  it('shows the version, the license and the author', async () => {
    render(About);
    expect(await screen.findByText(/legaj 2\.0\.0/i)).toBeInTheDocument();
    expect(screen.getByText(/mit license/i)).toBeInTheDocument();
    expect(screen.getByText(/made by roberto montero/i)).toBeInTheDocument();
  });

  it('R114: the credits link GitHub and LinkedIn by name', async () => {
    const user = userEvent.setup();
    const { container } = render(About);
    await user.click(screen.getByRole('button', { name: 'GitHub' }));
    expect(api.openURL).toHaveBeenLastCalledWith('https://github.com/bot-bbio');
    await user.click(screen.getByRole('button', { name: 'LinkedIn' }));
    expect(api.openURL).toHaveBeenLastCalledWith('https://linkedin.com/in/alvvays');
    expect(container).not.toHaveTextContent('bot-bbio');
  });
});
