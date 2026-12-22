import { render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const api = {
  openURL: vi.fn<(url: string) => Promise<void>>(() => Promise.resolve()),
};
vi.mock('../lib/api', () => ({ api }));

const { default: Help } = await import('./Help.svelte');
const { route } = await import('../lib/stores/route');
const { AI_DISCLAIMER } = await import('../lib/disclaimer');

const SECTIONS = [
  'Getting started',
  'The clipper',
  'Your files',
  'Troubleshooting and file locations',
  'Privacy and security',
  'AI disclaimer',
  'License',
  'Credits',
];

const section = (name: string): HTMLDetailsElement => {
  const summary = screen.getByText(name, { selector: 'summary' });
  const d = summary.closest('details');
  if (!(d instanceof HTMLDetailsElement)) throw new Error(`${name} is not a collapsible section`);
  return d;
};

beforeEach(() => {
  vi.clearAllMocks();
});

describe('R75 Help', () => {
  it('has its sections, in order, each one opening and closing', async () => {
    render(Help);
    const summaries = Array.from(document.querySelectorAll('details > summary')).map((s) => s.textContent.trim());
    expect(summaries).toEqual(SECTIONS);
    expect(section('Getting started').open).toBe(true);
    expect(section('Credits').open).toBe(false);
    await userEvent.click(screen.getByText('Credits', { selector: 'summary' }));
    expect(section('Credits').open).toBe(true);
  });

  it('getting started walks through applying in batches', () => {
    render(Help);
    const s = section('Getting started');
    expect(s).toHaveTextContent(/Run setup/);
    expect(s).toHaveTextContent(/select the jobs to apply to and choose Generate letters/);
    expect(s).toHaveTextContent(/choose Approve letter/);
  });

  it('shows the AI disclaimer the setup Welcome step shows', () => {
    render(Help);
    const s = section('AI disclaimer');
    for (const line of AI_DISCLAIMER) expect(s).toHaveTextContent(line);
  });

  it('privacy says data stays local, nothing is submitted for you, and how Gemini uses what it gets', () => {
    render(Help);
    const s = section('Privacy and security');
    expect(s).toHaveTextContent(/stays on your computer/);
    expect(s).toHaveTextContent(/never sends an email or submits an application for you/);
    expect(s).toHaveTextContent(/Free tier/);
    expect(s).toHaveTextContent(/Paid tier/);
    expect(s).toHaveTextContent(/which models your key can use/);
  });

  it('the clipper section leads to Settings', async () => {
    render(Help);
    await userEvent.click(screen.getByText('The clipper', { selector: 'summary' }));
    await userEvent.click(screen.getByRole('button', { name: 'Settings › Browser clipper' }));
    expect(get(route)).toBe('settings');
  });

  it('the license and credits link the MIT license, GitHub bot-bbio and LinkedIn', async () => {
    render(Help);
    await userEvent.click(screen.getByText('License', { selector: 'summary' }));
    await userEvent.click(screen.getByRole('button', { name: 'Read the license' }));
    expect(api.openURL).toHaveBeenLastCalledWith('https://github.com/bot-bbio/legaj/blob/master/LICENSE');
    await userEvent.click(screen.getByText('Credits', { selector: 'summary' }));
    await userEvent.click(screen.getByRole('button', { name: 'bot-bbio' }));
    expect(api.openURL).toHaveBeenLastCalledWith('https://github.com/bot-bbio');
    await userEvent.click(screen.getByRole('button', { name: 'Roberto Montero' }));
    expect(api.openURL).toHaveBeenLastCalledWith('https://linkedin.com/in/alvvays');
  });
});
