import { fireEvent, render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ApplicationDetail, ApplicationRow, EditView, JobEdit, Materials } from '../../lib/api';

const api = {
  getApplication: vi.fn<(id: number) => Promise<ApplicationDetail>>(),
  updateApplication: vi.fn<(id: number, e: JobEdit) => Promise<EditView>>(),
  setMaterials: vi.fn<(id: number, m: Materials) => Promise<ApplicationRow>>(),
};
vi.mock('../../lib/api', () => ({ api }));

const { default: Details } = await import('./Details.svelte');
const { jobRoute, navigate, pendingLeave } = await import('../../lib/stores/route');

const row = (over: Partial<ApplicationRow> = {}): ApplicationRow => ({
  id: 7,
  company: 'Acme',
  role: 'Dev',
  location: 'Remote',
  url: 'https://jobs.example.com/7',
  stage: 'lead',
  source: 'clip',
  materials: 'letter',
  letterVersion: 0,
  notes: 'Called Mia',
  draftWaiting: false,
  createdAt: '2026-10-05T15:04:05Z',
  appliedAt: '',
  ...over,
});

const detail = (over: Partial<ApplicationRow> = {}, notes = 'Called Mia', description = 'Build things.'): ApplicationDetail => ({
  row: row(over),
  description,
  notes,
});

/** The edit Save sends: only the fields that changed (G3-S2-2). */
const edit = (over: Partial<JobEdit> = {}): JobEdit => ({ createdAt: '', ...over });

const saveButton = (): HTMLElement => screen.getByRole('button', { name: 'Save' });

/** Details as the job page shows it: the job's live row, and where errors go. */
const props = (over: { focus?: 'company' | 'role' | 'location' | 'notes'; onerror?: (m: string) => void } = {}) => ({
  row: row(),
  onerror: () => {},
  ...over,
});

describe('R51 Details', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    navigate('pipeline');
    api.getApplication.mockResolvedValue(detail());
    // Like the backend, a field not sent keeps its value.
    api.updateApplication.mockImplementation((_id, e) =>
      Promise.resolve({
        detail: detail(
          { company: e.company ?? 'Acme', role: e.role ?? 'Dev', location: e.location ?? 'Remote', url: e.url ?? 'https://jobs.example.com/7' },
          e.notes ?? 'Called Mia',
        ),
        duplicateOf: 0,
      }),
    );
  });

  it('shows every field; Save stays off until something changes', async () => {
    render(Details, props());
    expect(await screen.findByLabelText('Company')).toHaveValue('Acme');
    expect(screen.getByLabelText('Role')).toHaveValue('Dev');
    expect(screen.getByLabelText('Location')).toHaveValue('Remote');
    expect(screen.getByLabelText('Link')).toHaveValue('https://jobs.example.com/7');
    expect(screen.getByLabelText('Description')).toHaveValue('Build things.');
    expect(screen.getByLabelText('Notes')).toHaveValue('Called Mia');
    const added = screen.getByLabelText<HTMLInputElement>('Date added');
    expect(added.value).toMatch(/^2026-10-0[456]$/);
    expect(saveButton()).toBeDisabled();
  });

  it('saves the edits together on Save, and keeps the description unless it was edited', async () => {
    const user = userEvent.setup();
    render(Details, props());
    const company = await screen.findByLabelText('Company');
    await user.clear(company);
    await user.type(company, 'Acme Corp');
    await user.type(screen.getByLabelText('Notes'), ' twice');
    await user.click(saveButton());
    expect(api.updateApplication).toHaveBeenCalledWith(7, edit({ company: 'Acme Corp', notes: 'Called Mia twice' }));
    expect(await screen.findByText('Saved.')).toBeInTheDocument();
    expect(saveButton()).toBeDisabled();
    expect(screen.getByLabelText('Company')).toHaveValue('Acme Corp');
  });

  it('sends the description and the date added when they change', async () => {
    const user = userEvent.setup();
    render(Details, props());
    const description = await screen.findByLabelText('Description');
    await user.clear(description);
    await user.type(description, 'Own the reports.');
    await fireEvent.input(screen.getByLabelText('Date added'), { target: { value: '2026-09-30' } });
    await user.click(saveButton());
    expect(api.updateApplication).toHaveBeenCalledWith(
      7,
      edit({ description: 'Own the reports.', createdAt: new Date('2026-09-30T12:00:00').toISOString() }),
    );
  });

  it('a link must be http(s); none at all is fine', async () => {
    const user = userEvent.setup();
    render(Details, props());
    const link = await screen.findByLabelText('Link');
    await user.clear(link);
    await user.type(link, 'ftp://jobs.example.com/7');
    expect(screen.getByText('A link must start with http:// or https://.')).toBeInTheDocument();
    expect(link).toHaveAttribute('aria-invalid', 'true');
    expect(saveButton()).toBeDisabled();

    await user.clear(link);
    expect(screen.queryByText(/a link must start/i)).not.toBeInTheDocument();
    await user.click(saveButton());
    expect(api.updateApplication).toHaveBeenCalledWith(7, edit({ url: '' }));
  });

  it('a link another job already has offers that job, and saves nothing (R15)', async () => {
    api.updateApplication.mockResolvedValue({ detail: detail(), duplicateOf: 9 });
    api.getApplication.mockImplementation((id) =>
      Promise.resolve(id === 9 ? detail({ id: 9, company: 'Globex', role: 'Analyst' }) : detail()),
    );
    const user = userEvent.setup();
    render(Details, props());
    const link = await screen.findByLabelText('Link');
    await user.clear(link);
    await user.type(link, 'https://jobs.example.com/9');
    await user.click(saveButton());
    expect(await screen.findByText('Globex · Analyst already has this link, so nothing was saved.')).toBeInTheDocument();
    expect(screen.queryByText('Saved.')).not.toBeInTheDocument();

    // The edit is still unsaved, so going there asks first.
    await user.click(screen.getByRole('button', { name: 'Open that job' }));
    expect(get(pendingLeave)).not.toBeNull();
    await user.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(get(jobRoute)).toEqual({ id: 9, section: 'details' });
  });

  it('notes stop at 10,000 characters, with a count', async () => {
    render(Details, props());
    const notes = await screen.findByLabelText('Notes');
    expect(notes).toHaveAttribute('maxlength', '10000');
    expect(screen.getByText('10 / 10,000')).toBeInTheDocument();
    await fireEvent.input(notes, { target: { value: 'x'.repeat(10_000) } });
    expect(screen.getByText('10,000 / 10,000')).toBeInTheDocument();
  });

  it('a field filled meanwhile, by clip enrichment, shows up unless edited, and Save never empties it (G3-S2-2)', async () => {
    const user = userEvent.setup();
    const bare = { company: '', role: '', location: '' };
    api.getApplication.mockResolvedValue(detail(bare));
    const view = render(Details, { ...props(), row: row(bare) });
    const location = await screen.findByLabelText('Location');
    await user.type(location, 'Lyon');

    // Enrichment fills company, role and location; the live row brings them.
    api.getApplication.mockResolvedValue(detail());
    await view.rerender({ ...props(), row: row() });
    await vi.waitFor(() => expect(screen.getByLabelText('Company')).toHaveValue('Acme'));
    expect(screen.getByLabelText('Role')).toHaveValue('Dev');
    expect(location).toHaveValue('Lyon'); // typed by the user: kept

    await user.type(screen.getByLabelText('Notes'), ' twice');
    await user.click(saveButton());
    expect(api.updateApplication).toHaveBeenCalledWith(7, { createdAt: '', location: 'Lyon', notes: 'Called Mia twice' });
  });

  it('an answer about the live row that predates a Save never undoes it (G3R2-CR2)', async () => {
    const user = userEvent.setup();
    const bare = { company: '' };
    api.getApplication.mockResolvedValue(detail(bare));
    const view = render(Details, { ...props(), row: row(bare) });
    const notes = await screen.findByLabelText('Notes');
    // Enrichment fills the company; its read is slow, still out at Save.
    let late!: (d: ApplicationDetail) => void;
    api.getApplication.mockReturnValueOnce(new Promise((resolve) => (late = resolve)));
    await view.rerender({ ...props(), row: row() });
    await vi.waitFor(() => expect(api.getApplication).toHaveBeenCalledTimes(2));
    await user.type(notes, ' twice');
    await user.click(saveButton());
    expect(await screen.findByText('Saved.')).toBeInTheDocument();
    late(detail(bare)); // read before the save committed
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.getByLabelText('Notes')).toHaveValue('Called Mia twice');
    expect(screen.getByLabelText('Company')).toHaveValue('Acme');
  });

  it('shows why a save failed, and keeps the edits', async () => {
    api.updateApplication.mockRejectedValue('Company, role and location must be under 200 characters.');
    const user = userEvent.setup();
    render(Details, props());
    await user.type(await screen.findByLabelText('Role'), ' lead');
    await user.click(saveButton());
    expect(await screen.findByRole('alert')).toHaveTextContent('Company, role and location must be under 200 characters.');
    expect(screen.getByLabelText('Role')).toHaveValue('Dev lead');
  });

  it('Undo changes puts the saved values back', async () => {
    const user = userEvent.setup();
    render(Details, props());
    await user.type(await screen.findByLabelText('Location'), ', CA');
    await user.click(screen.getByRole('button', { name: 'Undo changes' }));
    expect(screen.getByLabelText('Location')).toHaveValue('Remote');
    expect(saveButton()).toBeDisabled();
  });

  it('a cell click lands in its field, ready to type (D63)', async () => {
    const user = userEvent.setup();
    render(Details, props({ focus: 'role' }));
    const role = await screen.findByLabelText('Role');
    expect(role).toHaveFocus();
    await user.keyboard(' II');
    expect(role).toHaveValue('Dev II');
  });
});

describe('R26 the materials choice is on Details (D69)', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    navigate('pipeline');
    api.getApplication.mockResolvedValue(detail());
  });

  const choice = (): HTMLElement => screen.getByRole('combobox', { name: 'Materials for Acme' });

  it('shows the stored choice and saves a new one at once, outside Save (D71)', async () => {
    api.setMaterials.mockResolvedValue(row({ materials: 'both' }));
    const user = userEvent.setup();
    render(Details, props());
    await screen.findByLabelText('Company');
    expect(choice()).toHaveValue('letter');
    await user.selectOptions(choice(), 'both');
    expect(api.setMaterials).toHaveBeenCalledWith(7, 'both');
    expect(api.updateApplication).not.toHaveBeenCalled();
    // Not an unsaved change: Save stays off and leaving doesn't ask.
    expect(saveButton()).toBeDisabled();
    navigate('home');
    expect(get(pendingLeave)).toBeNull();
  });

  it('R103: the Materials line', async () => {
    render(Details, props());
    await screen.findByLabelText('Company');
    const line = screen.getByText('Materials', { selector: '.materials-label' }).parentElement;
    expect(line).toHaveTextContent('A Lead moves to Ready when these are approved.');
    expect(line).not.toHaveTextContent(/what must be approved/i);
  });

  it('a failed save puts the stored choice back and says why', async () => {
    api.setMaterials.mockRejectedValue('Choose at least one of letter or answers.');
    const onerror = vi.fn<(m: string) => void>();
    const user = userEvent.setup();
    render(Details, props({ onerror }));
    await screen.findByLabelText('Company');
    await user.selectOptions(choice(), 'answers');
    await vi.waitFor(() => expect(onerror).toHaveBeenCalledWith('Choose at least one of letter or answers.'));
    expect(choice()).toHaveValue('letter');
  });

  it('sits apart from the fields Save sends', async () => {
    render(Details, props());
    await screen.findByLabelText('Company');
    const form = screen.getByLabelText('Company').closest('form');
    if (!form) throw new Error('no form');
    expect(within(form).queryByRole('combobox', { name: 'Materials for Acme' })).toBeNull();
  });
});
