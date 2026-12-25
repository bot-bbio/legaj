import { render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { AppQuestions, RoundView } from '../lib/api';
import type { EntityChange } from '../lib/events';

// A controllable change feed, so a test can play the backend's refresh.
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

const base: RoundView = {
  id: 31,
  appId: 7,
  company: 'Acme',
  role: 'Dev',
  stage: 'interviewing',
  local: '2026-11-03T18:00',
  zone: 'America/New_York',
  startsAt: '2026-11-03T23:00:00Z',
  endsAt: '2026-11-04T00:00:00Z',
  durationMin: 60,
  kind: 'video',
  location: '',
  link: '',
  interviewers: [],
  prepNotes: '',
  postNotes: '',
  outcome: '',
  questions: [],
};

const api = {
  questions: vi.fn<(appId: number) => Promise<AppQuestions>>(),
  suggestQuestions: vi.fn<(appId: number, roundId?: number) => Promise<AppQuestions>>(),
  copyText: vi.fn<(t: string) => Promise<void>>(() => Promise.resolve()),
};
vi.mock('../lib/api', () => ({ api }));

const { default: QuestionsPanel } = await import('./QuestionsPanel.svelte');

beforeEach(() => {
  vi.clearAllMocks();
  api.questions.mockImplementation((appId) => Promise.resolve({ appId, questions: [], hasDescription: true }));
});

describe('R32 questions to ask', () => {
  // R85 replaced R32's Interviewing-only rule: the panel is offered at every stage.
  it('is offered at any stage, with no Interviewing note (R85)', () => {
    for (const stage of ['lead', 'applied', 'offer']) {
      const { unmount } = render(QuestionsPanel, { appId: 7, round: { ...base, stage } });
      expect(screen.getByRole('button', { name: /suggest questions/i })).toBeEnabled();
      expect(screen.queryByText(/only for applications in interviewing/i)).not.toBeInTheDocument();
      unmount();
    }
  });

  it('generates on request, shows them, and copies them all', async () => {
    const user = userEvent.setup();
    const qs = Array.from({ length: 8 }, (_, i) => `Question ${i + 1}?`);
    api.suggestQuestions.mockResolvedValue({ appId: 7, questions: qs, hasDescription: true });
    render(QuestionsPanel, { appId: 7, round: base });
    expect(api.suggestQuestions).not.toHaveBeenCalled();
    await user.click(screen.getByRole('button', { name: /suggest questions/i }));
    expect(api.suggestQuestions).toHaveBeenCalledWith(7, 31); // its application, with this round (R85)
    expect(await screen.findByText('Question 8?')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /copy all/i }));
    expect(api.copyText).toHaveBeenCalledWith(qs.map((q) => `- ${q}`).join('\n'));
  });

  it('shows saved questions and the backend reason on failure', async () => {
    const user = userEvent.setup();
    api.suggestQuestions.mockRejectedValue('Gemini is busy right now. Try again in a minute.');
    render(QuestionsPanel, { appId: 7, round: { ...base, questions: ['Saved question?'] } });
    expect(screen.getByText('Saved question?')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /suggest questions again/i }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/gemini is busy/i);
    expect(screen.getByText('Saved question?')).toBeInTheDocument();
  });
});

describe('R85 questions per application', () => {
  it('R85: no description disables it and says why', async () => {
    const user = userEvent.setup();
    api.questions.mockResolvedValue({ appId: 7, questions: [], hasDescription: false });
    render(QuestionsPanel, { appId: 7, round: base });
    expect(await screen.findByText(/written from the job description.*add it in details first/i)).toBeInTheDocument();
    expect(api.questions).toHaveBeenCalledWith(7);
    const suggest = screen.getByRole('button', { name: /suggest questions/i });
    expect(suggest).toBeDisabled();
    await user.click(suggest);
    expect(api.suggestQuestions).not.toHaveBeenCalled();

    // A description saved in Details is an application change: read again, it's offered.
    api.questions.mockResolvedValue({ appId: 7, questions: [], hasDescription: true });
    emit({ entity: 'application', ids: [7] });
    await waitFor(() => expect(suggest).toBeEnabled());
    expect(screen.queryByText(/add it in details first/i)).not.toBeInTheDocument();
  });
});
