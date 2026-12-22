import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { DueView } from '../lib/api';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

const due = (appId: number): DueView => ({
  kind: 'applied_nudge',
  appId,
  roundId: 0,
  company: `Co ${appId}`,
  role: 'Dev',
  interviewer: '',
  dueSince: '2026-11-02T00:00:00Z',
  daysSince: 7,
});

const api = { followupsDue: vi.fn<() => Promise<DueView[]>>() };
vi.mock('../lib/api', () => ({ api }));

const { default: TopBar } = await import('./TopBar.svelte');

const tabs = (): string[] =>
  within(screen.getByRole('navigation', { name: 'Main' }))
    .getAllByRole('button')
    .map((b) => b.textContent.trim());

describe('R44 top bar', () => {
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.clearAllMocks();
    api.followupsDue.mockResolvedValue([]);
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it('holds the mark and exactly these tabs, in order', async () => {
    render(TopBar, { active: 'home', onselect: () => {} });
    await vi.advanceTimersByTimeAsync(10);
    const bar = screen.getByRole('banner');
    expect(within(bar).getByText('LeGa')).toBeInTheDocument();
    expect(bar.querySelector('svg')).not.toBeNull();
    // Hard-coded on purpose: the test must not import the list it checks.
    expect(tabs()).toEqual(['Home', 'Pipeline', 'Interviews', 'Files', 'Profile', 'Settings', 'Help']);
  });

  it('marks the current tab and reports a choice', async () => {
    const onselect = vi.fn();
    render(TopBar, { active: 'files', onselect });
    const nav = screen.getByRole('navigation', { name: 'Main' });
    expect(within(nav).getByRole('button', { current: 'page' })).toHaveTextContent('Files');
    expect(within(nav).getAllByRole('button').filter((b) => b.hasAttribute('aria-current'))).toHaveLength(1);
    await userEvent.click(within(nav).getByRole('button', { name: 'Help' }));
    expect(onselect).toHaveBeenCalledWith('help');
  });

  it('shows the due follow-ups on Interviews, and refreshes as time passes', async () => {
    api.followupsDue.mockResolvedValue([due(1), due(2)]);
    render(TopBar, { active: 'pipeline', onselect: () => {} });
    expect(await screen.findByRole('button', { name: 'Interviews, 2 follow-ups due' })).toBeInTheDocument();

    // Nothing changed in the DB, but a round ended: the next minute's refresh shows it.
    api.followupsDue.mockResolvedValue([due(1), due(2), due(3)]);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(await screen.findByRole('button', { name: 'Interviews, 3 follow-ups due' })).toBeInTheDocument();

    api.followupsDue.mockResolvedValue([due(1)]);
    await vi.advanceTimersByTimeAsync(60_000);
    expect(await screen.findByRole('button', { name: 'Interviews, 1 follow-up due' })).toBeInTheDocument();
  });

  it('shows no badge when nothing is due', async () => {
    render(TopBar, { active: 'pipeline', onselect: () => {} });
    await vi.advanceTimersByTimeAsync(10);
    expect(screen.getByRole('button', { name: /^interviews$/i })).toBeInTheDocument();
    expect(tabs()).toHaveLength(7);
  });
});
