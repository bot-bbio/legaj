import { fireEvent, render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { AppQuestions, ApplicationRow, DueView, RoundInput, RoundLists, RoundView } from '../lib/api';

vi.mock('../lib/events', () => ({ onEntityChanged: () => () => {} }));

const acme: ApplicationRow = {
  id: 7,
  company: 'Acme',
  role: 'Dev',
  location: '',
  url: '',
  stage: 'applied',
  source: 'clip',
  materials: 'letter',
  letterVersion: 0,
  notes: '',
  draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z',
  appliedAt: '2026-11-01T09:00:00Z',
};

const view = (r: RoundInput, id = 31): RoundView => ({
  ...r,
  id,
  company: 'Acme',
  role: 'Dev',
  stage: 'interviewing',
  startsAt: '2026-11-03T23:00:00Z',
  endsAt: '2026-11-04T00:00:00Z',
  durationMin: r.durationMin || 60,
  questions: [],
});

const api = {
  listApplications: vi.fn<() => Promise<ApplicationRow[]>>(),
  interviewLists: vi.fn<() => Promise<RoundLists>>(),
  followupsDue: vi.fn<() => Promise<DueView[]>>(() => Promise.resolve([])),
  addRound: vi.fn<(r: RoundInput) => Promise<RoundView>>(),
  updateRound: vi.fn<(id: number, r: RoundInput) => Promise<RoundView>>(),
  deleteRound: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  addToCalendar: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  openURL: vi.fn<(u: string) => Promise<void>>(() => Promise.resolve()),
  questions: vi.fn<(appId: number) => Promise<AppQuestions>>((appId) =>
    Promise.resolve({ appId, questions: [], hasDescription: true }),
  ),
  suggestQuestions: vi.fn<(appId: number, roundId?: number) => Promise<AppQuestions>>(),
};
vi.mock('../lib/api', () => ({ api }));

const { default: Interviews } = await import('./Interviews.svelte');
const { roundsStore } = await import('../lib/stores/rounds');

describe('R30 Interviews view', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.listApplications.mockResolvedValue([acme]);
    api.interviewLists.mockResolvedValue({ upcoming: [], past: [] });
    api.addRound.mockImplementation((r) => {
      const v = view(r);
      api.interviewLists.mockResolvedValue({ upcoming: [v], past: [] });
      return Promise.resolve(v);
    });
  });

  it('create a round and it appears under Upcoming; Add to calendar calls export', async () => {
    const user = userEvent.setup();
    render(Interviews);
    await user.click(await screen.findByRole('button', { name: /add round/i }));
    const form = screen.getByRole('form', { name: /interview round/i });

    await user.selectOptions(await within(form).findByRole('combobox', { name: /application/i }), '7');
    await fireEvent.input(within(form).getByLabelText(/date and time/i), { target: { value: '2026-11-03T18:00' } });
    await user.selectOptions(within(form).getByRole('combobox', { name: /time zone/i }), 'America/New_York');
    await user.selectOptions(within(form).getByRole('combobox', { name: /type/i }), 'video');
    await user.click(within(form).getByRole('button', { name: /add interviewer/i }));
    await user.type(within(form).getByRole('textbox', { name: /interviewer 1 name/i }), 'Grace Hopper');
    await user.click(within(form).getByRole('button', { name: /save round/i }));

    expect(api.addRound).toHaveBeenCalledWith(
      expect.objectContaining({
        appId: 7,
        local: '2026-11-03T18:00',
        zone: 'America/New_York',
        kind: 'video',
        interviewers: [{ name: 'Grace Hopper', title: '', email: '' }],
      }),
    );
    const upcoming = await screen.findByRole('tabpanel', { name: 'Upcoming' });
    const card = await within(upcoming).findByRole('article', { name: /acme/i });
    expect(card).toHaveTextContent('Grace Hopper');
    expect(card).toHaveTextContent(/america\/new_york/i);

    await user.click(within(card).getByRole('button', { name: /add to calendar/i }));
    expect(api.addToCalendar).toHaveBeenCalledWith(31);
  });

  it('shows the backend reason when a round is refused', async () => {
    const user = userEvent.setup();
    api.addRound.mockRejectedValue('Enter the interview’s date and time.');
    render(Interviews);
    await user.click(await screen.findByRole('button', { name: /add round/i }));
    const form = screen.getByRole('form', { name: /interview round/i });
    await user.selectOptions(await within(form).findByRole('combobox', { name: /application/i }), '7');
    await user.click(within(form).getByRole('button', { name: /save round/i }));
    expect(await within(form).findByRole('alert')).toHaveTextContent(/date and time/i);
  });

  it('lists past rounds on their own sub-tab (R73)', async () => {
    const past = view(
      {
        appId: 7,
        local: '2026-10-20T09:00',
        zone: 'UTC',
        durationMin: 60,
        kind: 'phone',
        location: '',
        link: '',
        interviewers: [],
        prepNotes: '',
        postNotes: 'Went well.',
        outcome: 'Passed',
      },
      12,
    );
    api.interviewLists.mockResolvedValue({ upcoming: [], past: [past] });
    const user = userEvent.setup();
    render(Interviews);
    const upcoming = screen.getByRole('tabpanel', { name: 'Upcoming' });
    expect(await within(upcoming).findByText(/no upcoming interviews/i)).toBeInTheDocument();
    expect(within(upcoming).queryByRole('article')).not.toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Past' }));
    const panel = screen.getByRole('tabpanel', { name: 'Past' });
    const card = await within(panel).findByRole('article', { name: /acme/i });
    expect(card).toHaveTextContent('Passed');
  });
});

describe('R85 questions on the round cards', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    api.listApplications.mockResolvedValue([acme]);
  });

  it("R85: a round card shows the application's list", async () => {
    const user = userEvent.setup();
    const input: RoundInput = {
      appId: 7,
      local: '2026-11-03T18:00',
      zone: 'UTC',
      durationMin: 60,
      kind: 'video',
      location: '',
      link: '',
      interviewers: [],
      prepNotes: '',
      postNotes: '',
      outcome: '',
    };
    // Two rounds of a job at Offer: each carries the application's one list.
    const listed = ['What does a good first month look like?', 'Who would I work with most?'];
    const first: RoundView = { ...view(input, 31), stage: 'offer', questions: listed };
    const second: RoundView = { ...view({ ...input, kind: 'onsite', local: '2026-11-05T10:00' }, 32), stage: 'offer', questions: listed };
    api.interviewLists.mockResolvedValue({ upcoming: [first, second], past: [] });
    api.questions.mockResolvedValue({ appId: 7, questions: listed, hasDescription: true });
    api.suggestQuestions.mockResolvedValue({ appId: 7, questions: ['A fresh question?'], hasDescription: true });
    render(Interviews);

    const upcoming = screen.getByRole('tabpanel', { name: 'Upcoming' });
    const cards = await within(upcoming).findAllByRole('article');
    expect(cards).toHaveLength(2);
    const [card1, card2] = cards as [HTMLElement, HTMLElement];
    for (const card of cards) {
      const panel = within(card).getByRole('region', { name: 'Questions to ask' });
      expect(within(panel).getAllByRole('listitem').map((li) => li.textContent)).toEqual(listed);
      expect(within(panel).getByRole('button', { name: 'Suggest questions again' })).toBeEnabled();
      expect(within(panel).queryByText(/only for applications in interviewing/i)).not.toBeInTheDocument();
    }

    // Suggesting on a card sends its round's type and shows the new list at once...
    await user.click(within(card2).getByRole('button', { name: 'Suggest questions again' }));
    expect(api.suggestQuestions).toHaveBeenCalledWith(7, 32);
    expect(await within(card2).findByText('A fresh question?')).toBeInTheDocument();
    // ...and the saved list reaches every card of the job when the rounds refresh.
    api.interviewLists.mockResolvedValue({
      upcoming: [
        { ...first, questions: ['A fresh question?'] },
        { ...second, questions: ['A fresh question?'] },
      ],
      past: [],
    });
    await roundsStore.refresh();
    expect(await within(card1).findByText('A fresh question?')).toBeInTheDocument();
    expect(within(card1).queryByText(listed[0] ?? '')).not.toBeInTheDocument();
  });
});
