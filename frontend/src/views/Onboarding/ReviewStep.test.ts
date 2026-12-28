import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { Profile, ResumeFileView } from '../../lib/api';

// The step's Export as PDF (R104) follows the current resume.
vi.mock('../../lib/events', () => ({ onEntityChanged: () => () => {} }));

const saved = (): Profile => ({
  fullName: 'Ada King',
  email: '',
  phone: '',
  location: '',
  headline: '',
  targetRole: '',
  summary: '',
  linkedIn: '',
  gitHub: '',
  website: '',
  links: [],
  experiences: [
    {
      id: 'e1',
      company: 'Babbage & Co',
      title: 'Analyst',
      location: '',
      start: { year: 1842, month: 1 },
      end: { year: 1843, month: 9 },
      current: false,
      bullets: [],
      tags: ['Research'],
    },
  ],
  education: [],
  projects: [],
  research: [],
  skills: [],
  sections: [],
});

const api = {
  getProfile: vi.fn<() => Promise<Profile>>(),
  saveProfile: vi.fn<(p: Profile) => Promise<Profile>>((p) => Promise.resolve(p)),
  currentResume: vi.fn<() => Promise<ResumeFileView>>(() =>
    Promise.resolve({ id: 0, fileName: '', sizeBytes: 0, uploadedAt: '' }),
  ),
};
vi.mock('../../lib/api', () => ({ api }));

const { default: ReviewStep } = await import('./ReviewStep.svelte');

beforeEach(() => {
  vi.clearAllMocks();
});

describe('R92 tags in the wizard’s review', () => {
  it('R92: the review asks about projects only when there are some', async () => {
    api.getProfile.mockResolvedValue(saved());
    const { unmount } = render(ReviewStep, { props: { onnext: () => {} } });
    expect(await screen.findByRole('heading', { name: 'Check your profile' })).toBeInTheDocument();
    // The job's tags show as chips, but there's nothing to ask about.
    expect(screen.getByRole('group', { name: 'Tags: Analyst, Babbage & Co' })).toBeInTheDocument();
    expect(screen.queryByText(/tag your projects/i)).not.toBeInTheDocument();
    unmount();

    const user = userEvent.setup();
    api.getProfile.mockResolvedValue({
      ...saved(),
      projects: [{ id: 'p1', name: 'Bernoulli table', description: '', technologies: [], link: '', details: [], tags: [] }],
    });
    render(ReviewStep, { props: { onnext: () => {} } });
    expect(await screen.findByText(/tag your projects\?/i)).toBeInTheDocument();
    const project = within(screen.getByRole('group', { name: 'Tags: Bernoulli table' }));
    // The profile's tags are quick picks; a pick is saved with the profile.
    await user.click(project.getByRole('button', { name: 'Add tag Research' }));
    await user.click(screen.getByRole('button', { name: 'Save profile' }));
    const sent = api.saveProfile.mock.calls[0]?.[0];
    expect(sent?.projects[0]?.tags).toEqual(['Research']);
    expect(sent?.experiences[0]?.tags).toEqual(['Research']);
  });

  it('R93: the review asks about Research entries as it does projects', async () => {
    const user = userEvent.setup();
    api.getProfile.mockResolvedValue({
      ...saved(),
      research: [{ id: 'r1', name: 'Ridership study', description: '', technologies: [], link: '', details: [], tags: [] }],
    });
    render(ReviewStep, { props: { onnext: () => {} } });
    expect(await screen.findByRole('heading', { level: 3, name: 'Research' })).toBeInTheDocument();
    expect(screen.getByText(/tag your research\?/i)).toBeInTheDocument();
    expect(screen.queryByText(/tag your projects/i)).not.toBeInTheDocument();
    await user.click(within(screen.getByRole('group', { name: 'Tags: Ridership study' })).getByRole('button', { name: 'Add tag Research' }));
    await user.click(screen.getByRole('button', { name: 'Save profile' }));
    expect(api.saveProfile.mock.calls[0]?.[0].research[0]?.tags).toEqual(['Research']);
  });

  it('R92: a job’s tag is removed with a click and saved without it', async () => {
    const user = userEvent.setup();
    api.getProfile.mockResolvedValue(saved());
    render(ReviewStep, { props: { onnext: () => {} } });
    const job = within(await screen.findByRole('group', { name: 'Tags: Analyst, Babbage & Co' }));
    await user.click(job.getByRole('button', { name: 'Remove tag Research' }));
    await user.click(screen.getByRole('button', { name: 'Save profile' }));
    expect(api.saveProfile.mock.calls[0]?.[0].experiences[0]?.tags).toEqual([]);
  });
});
