import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { DueView, StatsView } from '../lib/api';
import type { EntityChange } from '../lib/events';

// A controllable change feed, so a test can play the backend's change events.
const listeners = new Set<(c: EntityChange) => void>();
vi.mock('../lib/events', () => ({
  onEntityChanged: (cb: (c: EntityChange) => void) => {
    listeners.add(cb);
    return () => listeners.delete(cb);
  },
}));
function emit(c: EntityChange): void {
  for (const l of listeners) l(c);
}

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

const recent = (id: number, company: string): StatsView['recent'][number] => ({
  id,
  company,
  role: `Role ${id}`,
  stage: 'lead',
  createdAt: `2026-11-0${id}T09:00:00Z`,
});

const stats: StatsView = {
  counts: { lead: 2, ready: 0, applied: 6, interviewing: 1, offer: 1, rejected: 2, withdrawn: 1, ghosted: 3 },
  total: 16,
  draftsWaiting: 3,
  recent: [recent(6, 'Initech'), recent(5, 'Globex'), recent(4, ''), recent(3, 'Hooli'), recent(2, 'Acme')],
  nextInterview: { applicationId: 1, company: 'Acme', role: 'Dev', startsAt: '2026-11-03T14:00:00Z', zone: 'Europe/Warsaw', kind: 'video' },
};

const api = {
  pipelineStats: vi.fn<() => Promise<StatsView>>(),
  followupsDue: vi.fn<() => Promise<DueView[]>>(),
};
vi.mock('../lib/api', () => ({ api }));

const { default: Home } = await import('./Home.svelte');
const { route } = await import('../lib/stores/route');
const { wizard, closeWizard } = await import('../lib/stores/onboarding');
const { takePipelineIntent } = await import('../lib/stores/pipelineIntent');
const { takeInterviewsIntent } = await import('../lib/stores/interviewsIntent');

async function shown(): Promise<HTMLElement> {
  render(Home);
  return screen.findByRole('region', { name: 'Your pipeline' });
}

describe('R45 Home', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.pipelineStats.mockResolvedValue(stats);
    api.followupsDue.mockResolvedValue([due(1)]);
    route.set('home');
    closeWizard();
    takePipelineIntent();
  });

  it('says "Let\'s get a job!" and shows a bar per open stage with its count', async () => {
    const pipeline = await shown();
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent("Let's get a job!");
    const bars = within(pipeline).getAllByRole('button').map((b) => b.getAttribute('aria-label'));
    expect(bars).toEqual(['Lead 2', 'Ready 0', 'Applied 6', 'Interviewing 1', 'Offer 1']);
  });

  it('draws each bar on its stage colour, the longest for the biggest stage', async () => {
    const pipeline = await shown();
    const fill = (name: string): HTMLElement => {
      const el = within(pipeline).getByRole('button', { name }).querySelector('.fill');
      if (!(el instanceof HTMLElement)) throw new Error(`no fill in ${name}`);
      return el;
    };
    expect(fill('Applied 6').style.width).toBe('100%');
    expect(fill('Lead 2').style.width).toBe(`${(2 / 6) * 100}%`);
    expect(fill('Ready 0').style.width).toBe('0%');
    expect(fill('Offer 1').classList).toContain('fill-offer');
    expect(fill('Interviewing 1').classList).toContain('fill-interviewing');
  });

  it('puts the closed stages on one line', async () => {
    const pipeline = await shown();
    expect(within(pipeline).getByText(/rejected/i)).toHaveTextContent('Rejected 2 · Withdrawn 1 · Ghosted 3');
  });

  it('a stage bar opens Pipeline showing that stage', async () => {
    const pipeline = await shown();
    await userEvent.click(within(pipeline).getByRole('button', { name: 'Interviewing 1' }));
    expect(get(route)).toBe('pipeline');
    expect(takePipelineIntent()).toEqual({ stage: 'interviewing' });
  });

  it('lists what needs the user today, each with its way in', async () => {
    await shown();
    const today = screen.getByRole('region', { name: 'Needs you today' });
    expect(within(today).getByText('3 letters waiting for review')).toBeInTheDocument();
    expect(await within(today).findByText('1 follow-up due')).toBeInTheDocument();
    expect(within(today).getByText(/next interview/i)).toHaveTextContent(/Acme, Dev/);

    await userEvent.click(within(today).getByRole('button', { name: 'Review' }));
    expect(get(route)).toBe('pipeline');
    expect(takePipelineIntent()).toEqual({ waiting: true });

    route.set('home');
    await userEvent.click(within(today).getByRole('button', { name: 'Open' }));
    expect(get(route)).toBe('interviews');
    expect(takeInterviewsIntent()).toEqual({ tab: 'followups' });
  });

  it('offers no way in when nothing is waiting', async () => {
    api.pipelineStats.mockResolvedValue({ counts: stats.counts, total: stats.total, draftsWaiting: 0, recent: stats.recent });
    api.followupsDue.mockResolvedValue([]);
    await shown();
    const today = screen.getByRole('region', { name: 'Needs you today' });
    expect(within(today).getByText('0 letters waiting for review')).toBeInTheDocument();
    expect(within(today).getByText('0 follow-ups due')).toBeInTheDocument();
    expect(within(today).getByText('No interviews scheduled.')).toBeInTheDocument();
    expect(within(today).queryAllByRole('button')).toEqual([]);
  });

  it('shows the 5 newest, newest first', async () => {
    await shown();
    const list = screen.getByRole('list', { name: 'Recently added' });
    expect(within(list).getAllByRole('listitem').map((li) => li.textContent)).toEqual([
      expect.stringContaining('Initech'),
      expect.stringContaining('Globex'),
      expect.stringContaining('Needs company'),
      expect.stringContaining('Hooli'),
      expect.stringContaining('Acme'),
    ]);
  });

  it('with no applications, points to the clipper instead', async () => {
    api.pipelineStats.mockResolvedValue({ counts: {}, total: 0, draftsWaiting: 0, recent: [] });
    render(Home);
    const empty = await screen.findByRole('region', { name: 'No jobs yet' });
    expect(screen.queryByRole('region', { name: 'Your pipeline' })).toBeNull();
    await userEvent.click(within(empty).getByRole('button', { name: 'Install the clipper' }));
    expect(get(wizard)).toEqual({ open: true, step: 'clipper' });
  });

  it('refreshes when a letter is drafted or approved', async () => {
    await shown();
    expect(screen.getByText('3 letters waiting for review')).toBeInTheDocument();
    api.pipelineStats.mockResolvedValue({ ...stats, draftsWaiting: 4 });
    emit({ entity: 'document', ids: [9] });
    expect(await screen.findByText('4 letters waiting for review')).toBeInTheDocument();
  });

  it('"Run setup again" opens setup at its first step', async () => {
    await shown();
    await userEvent.click(screen.getByRole('button', { name: 'Run setup again' }));
    expect(get(wizard)).toEqual({ open: true, step: 'welcome' });
  });

  it("says so when the numbers can't be read", async () => {
    api.pipelineStats.mockRejectedValue('LeGaJ couldn’t read the pipeline.');
    render(Home);
    expect(await screen.findByRole('alert')).toHaveTextContent('LeGaJ couldn’t read the pipeline.');
  });
});
