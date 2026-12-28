import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type {
  ApplicationDetail,
  ApplicationRow,
  DueView,
  EditView,
  GenerateResult,
  JobEdit,
  OnboardingState,
  ReviewItem,
  RoundLists,
  StageResult,
} from '../lib/api';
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

const row = (id: number, company: string, stage: string, extra: Partial<ApplicationRow> = {}): ApplicationRow => ({
  id,
  company,
  role: `Role ${id}`,
  location: '',
  url: '',
  stage,
  source: 'clip',
  materials: 'letter',
  letterVersion: 0,
  notes: '',
  draftWaiting: false,
  createdAt: '2026-11-01T09:00:00Z',
  appliedAt: '',
  ...extra,
});

const rows: ApplicationRow[] = [
  row(1, 'Acme', 'lead', { location: 'Remote', notes: 'Called Mia', url: 'https://jobs.example.com/1' }),
  row(2, 'Globex', 'applied', { appliedAt: '2026-11-02T09:00:00Z' }),
  ...Array.from({ length: 38 }, (_, i) => row(i + 3, `Company ${i + 3}`, 'lead')),
];

const api = {
  // The job page's letter focus (R94): Default, no tags to pick.
  letterFocus: vi.fn(() =>
    Promise.resolve({
      kind: '',
      matched: [],
      picked: false,
      pickGone: false,
      emphasisGone: false,
      featured: [],
      count: 2,
      keySkills: [],
      tags: [],
    }),
  ),
  listApplications: vi.fn<() => Promise<ApplicationRow[]>>(),
  followupsDue: vi.fn<() => Promise<DueView[]>>(),
  getApplication: vi.fn<(id: number) => Promise<ApplicationDetail>>(),
  setStage: vi.fn<(ids: number[], stage: string) => Promise<StageResult>>(),
  reviewQueue: vi.fn<() => Promise<ReviewItem[]>>(),
  generateLetters: vi.fn<(ids: number[]) => Promise<GenerateResult>>(),
  interviewLists: vi.fn<() => Promise<RoundLists>>(),
  openPosting: vi.fn<(id: number) => Promise<void>>(() => Promise.resolve()),
  setMaterials: vi.fn<(id: number, m: string) => Promise<ApplicationRow>>(),
  updateApplication: vi.fn<(id: number, e: JobEdit) => Promise<EditView>>(),
  onboardingState: vi.fn<() => Promise<OnboardingState>>(),
};
vi.mock('../lib/api', () => ({ api }));

const { default: Pipeline } = await import('./Pipeline.svelte');
const { default: SetupChecklist } = await import('../components/SetupChecklist.svelte');
const { jobRoute, navigate, route } = await import('../lib/stores/route');
const { closeWizard, wizard } = await import('../lib/stores/onboarding');

async function rowOf(company: string): Promise<HTMLElement> {
  const box = await screen.findByRole('checkbox', { name: new RegExp(`^select ${company},`, 'i') });
  const r = box.closest('[role="row"]');
  if (!(r instanceof HTMLElement)) throw new Error(`${company} row missing`);
  return r;
}

function cell(r: HTMLElement, index: number): HTMLElement {
  const c = within(r).getAllByRole('cell')[index];
  if (!c) throw new Error(`no cell ${index}`);
  return c;
}

const STAGE = 4;
const ADDED = 5;

const chip = (name: RegExp): HTMLElement =>
  within(screen.getByRole('group', { name: 'Show' })).getByRole('button', { name });

describe('R47 a click on a row opens its job page', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    listeners.clear();
    navigate('pipeline');
    api.listApplications.mockResolvedValue(rows);
    api.followupsDue.mockResolvedValue([]);
    api.reviewQueue.mockResolvedValue([]);
    api.getApplication.mockImplementation((id) => {
      const r = rows.find((x) => x.id === id);
      return r ? Promise.resolve({ row: r, description: 'Build things.', notes: r.notes }) : Promise.reject('Not found.');
    });
  });

  it('opens it on Details, inside the Pipeline tab', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(cell(await rowOf('Acme'), ADDED));
    expect(await screen.findByRole('heading', { level: 1, name: 'Acme · Role 1' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Details', selected: true })).toBeInTheDocument();
    expect(screen.queryByRole('table', { name: 'Applications' })).not.toBeInTheDocument();
    expect(get(route)).toBe('pipeline');
    expect(get(jobRoute)).toEqual({ id: 1, section: 'details' });
  });

  it.each([
    ['company', 'Company'],
    ['role', 'Role'],
    ['location', 'Location'],
    ['notes', 'Notes'],
  ])('a click on its %s lands in that Details field (D63)', async (field, label) => {
    const user = userEvent.setup();
    render(Pipeline);
    const target = (await rowOf('Acme')).querySelector(`[data-field="${field}"]`);
    if (!(target instanceof HTMLElement)) throw new Error(`no ${field} cell`);
    await user.click(target);
    await waitFor(() => expect(screen.getByLabelText(label)).toHaveFocus());
    expect(get(jobRoute)).toEqual({ id: 1, section: 'details', focus: field });
  });

  it('Enter on a row opens it', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    (await rowOf('Globex')).focus();
    await user.keyboard('{Enter}');
    expect(await screen.findByRole('heading', { level: 1, name: 'Globex · Role 2' })).toBeInTheDocument();
  });

  it('the checkbox, the stage control and the actions never navigate', async () => {
    api.setStage.mockResolvedValue({ changed: [1], skipped: [] });
    const user = userEvent.setup();
    render(Pipeline);
    const acme = await rowOf('Acme');
    await user.click(within(acme).getByRole('checkbox'));
    await user.click(cell(acme, 0));
    await user.selectOptions(within(acme).getByRole('combobox', { name: 'Stage for Acme' }), 'ready');
    await user.click(cell(acme, STAGE));
    await user.click(within(acme).getByRole('button', { name: 'Actions for Acme' }));
    const panel = screen.getByRole('group', { name: 'Actions for Acme' });
    await user.click(panel);
    expect(api.setStage).toHaveBeenCalledWith([1], 'ready');
    expect(get(jobRoute)).toBeNull();
    expect(screen.getByRole('table', { name: 'Applications' })).toBeInTheDocument();
    expect(screen.getByText(/1 selected/i)).toBeInTheDocument();
  });
});

describe('R50 the job page', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    listeners.clear();
    navigate('pipeline');
    api.listApplications.mockResolvedValue(rows);
    api.followupsDue.mockResolvedValue([]);
    api.reviewQueue.mockResolvedValue([]);
    api.interviewLists.mockResolvedValue({ upcoming: [], past: [] });
    api.getApplication.mockImplementation((id) => {
      const r = rows.find((x) => x.id === id);
      return r ? Promise.resolve({ row: r, description: 'Build things.', notes: r.notes }) : Promise.reject('Not found.');
    });
  });

  async function openAcme(user: ReturnType<typeof userEvent.setup>): Promise<void> {
    await user.click(cell(await rowOf('Acme'), ADDED));
    await screen.findByRole('heading', { level: 1, name: 'Acme · Role 1' });
  }

  it('shows Back, company · role, the stage control, and the five sections in order', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await openAcme(user);
    expect(screen.getByRole('button', { name: '← Back to Pipeline' })).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Stage for Acme' })).toHaveValue('lead');
    const tabs = within(screen.getByRole('tablist', { name: 'Job sections' })).getAllByRole('tab');
    expect(tabs.map((t) => t.textContent.trim())).toEqual(['Details', 'Letter', 'Answers', 'Interviews', 'Files']);
    expect(await screen.findByDisplayValue('Build things.')).toBeInTheDocument();
  });

  it('its sections switch in place', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await openAcme(user);
    await user.click(screen.getByRole('tab', { name: 'Letter' }));
    expect(await within(screen.getByRole('tabpanel', { name: 'Letter' })).findByText('No letter yet.')).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Interviews' }));
    expect(await within(screen.getByRole('tabpanel', { name: 'Interviews' })).findByText('None scheduled.')).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Files' }));
    await user.click(within(screen.getByRole('tabpanel', { name: 'Files' })).getByRole('button', { name: 'Open posting' }));
    expect(api.openPosting).toHaveBeenCalledWith(1);
  });

  it('the stage control moves the job and the page stays', async () => {
    api.setStage.mockResolvedValue({ changed: [1], skipped: [] });
    const user = userEvent.setup();
    render(Pipeline);
    await openAcme(user);
    await user.selectOptions(screen.getByRole('combobox', { name: 'Stage for Acme' }), 'interviewing');
    expect(api.setStage).toHaveBeenCalledWith([1], 'interviewing');
    expect(screen.getByRole('heading', { level: 1, name: 'Acme · Role 1' })).toBeInTheDocument();
  });

  it('R111: Back returns to the same order and place', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await rowOf('Acme');
    const byCompany = screen.getByText('Company', { selector: 'button' });
    await user.click(byCompany);
    await user.click(byCompany);
    const viewport = screen.getByTestId('virtual-viewport');
    viewport.scrollTop = 180;
    await fireEvent.scroll(viewport);
    const shown = (): (string | null)[] =>
      [...screen.getByTestId('virtual-viewport').querySelectorAll('[data-id]')].map((c) => c.getAttribute('data-id'));
    const before = shown();
    expect(before.slice(0, 3)).toEqual(['2', '40', '39']); // Globex, Company 40, Company 39

    await user.click(cell(await rowOf('Company 39'), ADDED));
    await screen.findByRole('heading', { level: 1, name: 'Company 39 · Role 39' });
    await user.click(screen.getByRole('button', { name: '← Back to Pipeline' }));

    expect(await screen.findByRole('columnheader', { name: 'Company' })).toHaveAttribute('aria-sort', 'descending');
    expect(screen.getByTestId('virtual-viewport').scrollTop).toBe(180);
    expect(shown()).toEqual(before);
  });

  it('Back restores the filter, the search, the selection and the scroll', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await rowOf('Acme');
    await user.click(chip(/^Lead/));
    await user.type(screen.getByLabelText(/search/i), 'company');
    await user.click(within(await rowOf('Company 4')).getByRole('checkbox'));
    const viewport = screen.getByTestId('virtual-viewport');
    viewport.scrollTop = 180;
    await fireEvent.scroll(viewport);

    await user.click(cell(await rowOf('Company 9'), ADDED));
    await screen.findByRole('heading', { level: 1, name: 'Company 9 · Role 9' });
    await user.click(screen.getByRole('button', { name: '← Back to Pipeline' }));

    expect(await screen.findByRole('table', { name: 'Applications' })).toBeInTheDocument();
    expect(chip(/^Lead/)).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByLabelText(/search/i)).toHaveValue('company');
    expect(screen.getByText(/1 selected/i)).toBeInTheDocument();
    expect(screen.getByText(/38 of 40 shown/i)).toBeInTheDocument();
    expect(screen.getByTestId('virtual-viewport').scrollTop).toBe(180);
  });

  it('a tab in the top bar closes the page', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await openAcme(user);
    navigate('pipeline');
    expect(await screen.findByRole('table', { name: 'Applications' })).toBeInTheDocument();
  });

  it('a job deleted meanwhile says so, and Back still works', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await openAcme(user);
    api.listApplications.mockResolvedValue(rows.filter((r) => r.id !== 1));
    emit({ entity: 'application', ids: [1] });
    expect(await screen.findByText('This application no longer exists.')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: '← Back to Pipeline' }));
    expect(await screen.findByRole('table', { name: 'Applications' })).toBeInTheDocument();
  });
});

describe('R51 leaving with unsaved changes asks first', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    listeners.clear();
    navigate('pipeline');
    api.listApplications.mockResolvedValue(rows);
    api.followupsDue.mockResolvedValue([]);
    api.reviewQueue.mockResolvedValue([]);
    api.getApplication.mockImplementation((id) => {
      const r = rows.find((x) => x.id === id);
      return r ? Promise.resolve({ row: r, description: 'Build things.', notes: r.notes }) : Promise.reject('Not found.');
    });
  });

  async function editAcme(user: ReturnType<typeof userEvent.setup>): Promise<void> {
    await user.click(cell(await rowOf('Acme'), ADDED));
    await user.type(await screen.findByLabelText('Company'), ' Corp');
  }

  const question = (): HTMLElement => screen.getByRole('alertdialog', { name: 'You have unsaved changes.' });

  it('Back asks; Keep editing stays with the edits; Discard changes goes back', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await editAcme(user);
    await user.click(screen.getByRole('button', { name: '← Back to Pipeline' }));
    expect(within(question()).getByRole('button', { name: 'Keep editing' })).toHaveFocus();
    await user.click(within(question()).getByRole('button', { name: 'Keep editing' }));
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    expect(screen.getByLabelText('Company')).toHaveValue('Acme Corp');

    await user.click(screen.getByRole('button', { name: '← Back to Pipeline' }));
    await user.click(within(question()).getByRole('button', { name: 'Discard changes' }));
    expect(await screen.findByRole('table', { name: 'Applications' })).toBeInTheDocument();
  });

  it('another section asks too', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await editAcme(user);
    await user.click(screen.getByRole('tab', { name: 'Letter' }));
    expect(screen.getByRole('tab', { name: 'Details', selected: true })).toBeInTheDocument();
    await user.click(within(question()).getByRole('button', { name: 'Discard changes' }));
    expect(await screen.findByRole('tabpanel', { name: 'Letter' })).toBeInTheDocument();
  });

  it('a setup checklist link asks too, and Discard changes opens setup there (G3-S2-1)', async () => {
    closeWizard();
    api.onboardingState.mockResolvedValue({
      finished: true,
      steps: [
        { id: 'key', done: true },
        { id: 'clipper', done: false },
      ],
    });
    const user = userEvent.setup();
    render(SetupChecklist);
    render(Pipeline);
    await editAcme(user);
    await user.click(await screen.findByRole('button', { name: 'Install the clipper' }));
    expect(get(wizard).open).toBe(false);
    await user.click(within(question()).getByRole('button', { name: 'Discard changes' }));
    expect(get(wizard)).toEqual({ open: true, step: 'clipper' });
    closeWizard();
  });

  it('a refresh that fails keeps the page and its edits (G3-S2-5)', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await editAcme(user);
    api.listApplications.mockRejectedValue('LeGaJ couldn’t read your applications.');
    emit({ entity: 'application', ids: [1] });
    await waitFor(() => expect(api.listApplications).toHaveBeenCalledTimes(2));
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByText('This application no longer exists.')).not.toBeInTheDocument();
    expect(screen.getByLabelText('Company')).toHaveValue('Acme Corp');
  });

  it("the open section's own tab changes nothing and asks nothing (G3-S2-3)", async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await editAcme(user);
    await user.click(screen.getByRole('tab', { name: 'Details', selected: true }));
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    expect(screen.getByLabelText('Company')).toHaveValue('Acme Corp');
  });

  it('a tab in the top bar asks too', async () => {
    const user = userEvent.setup();
    render(Pipeline);
    await editAcme(user);
    navigate('home');
    expect(get(route)).toBe('pipeline');
    await user.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Discard changes' }));
    expect(get(route)).toBe('home');
  });

  it('with nothing changed, or once saved, it leaves without asking', async () => {
    api.updateApplication.mockImplementation((_id, e) => {
      const acme = rows[0];
      if (!acme) throw new Error('no Acme');
      // Like the backend, a field not sent keeps its value.
      return Promise.resolve({
        detail: { row: { ...acme, company: e.company ?? acme.company }, description: 'Build things.', notes: e.notes ?? acme.notes },
        duplicateOf: 0,
      });
    });
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(cell(await rowOf('Acme'), ADDED));
    await screen.findByLabelText('Company');
    await user.click(screen.getByRole('button', { name: '← Back to Pipeline' }));
    expect(await screen.findByRole('table', { name: 'Applications' })).toBeInTheDocument();

    await editAcme(user);
    await user.click(screen.getByRole('button', { name: 'Save' }));
    await screen.findByText('Saved.');
    await user.click(screen.getByRole('button', { name: '← Back to Pipeline' }));
    expect(await screen.findByRole('table', { name: 'Applications' })).toBeInTheDocument();
  });
});

describe('R26 the materials choice is set on the job page (D69)', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    listeners.clear();
    navigate('pipeline');
    api.listApplications.mockResolvedValue(rows);
    api.followupsDue.mockResolvedValue([]);
    api.reviewQueue.mockResolvedValue([]);
    api.getApplication.mockImplementation((id) => {
      const r = rows.find((x) => x.id === id);
      return r ? Promise.resolve({ row: r, description: 'Build things.', notes: r.notes }) : Promise.reject('Not found.');
    });
  });

  it('Details shows the stored choice, follows a change made elsewhere, and saves a new one', async () => {
    const acme = rows[0];
    if (!acme) throw new Error('no Acme');
    api.setMaterials.mockResolvedValue({ ...acme, materials: 'both' });
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(cell(await rowOf('Acme'), ADDED));
    const choice = (): HTMLElement => screen.getByRole('combobox', { name: 'Materials for Acme' });
    await waitFor(() => expect(choice()).toHaveValue('letter'));

    // Changed elsewhere (another view, a bulk action): the live row brings it.
    api.listApplications.mockResolvedValue([{ ...acme, materials: 'answers' }, ...rows.slice(1)]);
    emit({ entity: 'application', ids: [1] });
    await waitFor(() => expect(choice()).toHaveValue('answers'));

    await user.selectOptions(choice(), 'both');
    expect(api.setMaterials).toHaveBeenCalledWith(1, 'both');
  });

  it('a failed save puts it back and says why on the job page', async () => {
    api.setMaterials.mockRejectedValue('Choose at least one of letter or answers.');
    const user = userEvent.setup();
    render(Pipeline);
    await user.click(cell(await rowOf('Acme'), ADDED));
    const choice = await screen.findByRole('combobox', { name: 'Materials for Acme' });
    await user.selectOptions(choice, 'answers');
    expect(await screen.findByRole('alert')).toHaveTextContent('Choose at least one of letter or answers.');
    expect(choice).toHaveValue('letter');
  });
});
