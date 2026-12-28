import { render, screen, waitFor, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const api = {
  version: vi.fn<() => Promise<string>>(() => Promise.resolve('3.0.0')),
  openURL: vi.fn<(url: string) => Promise<void>>(() => Promise.resolve()),
};
vi.mock('../lib/api', () => ({ api }));

const { default: Help } = await import('./Help.svelte');
const { route } = await import('../lib/stores/route');
const { AI_DISCLAIMER } = await import('../lib/disclaimer');
const { STAGES } = await import('../lib/stages');
const { settingsIntent } = await import('../lib/stores/settingsIntent');
const { default: WelcomeStep } = await import('./Onboarding/WelcomeStep.svelte');

// R102's disclaimer, word for word.
const CHUNK = [
  'AI and the Internet are inherently dangerous. Any tool that inputs unverified information from the web is vulnerable to prompt injection. Use at your own risk.',
  'Read every letter and answer before you send it. LeGaJ never sends or submits anything for you.',
];

const TOPICS = ['Getting started', 'Stages', 'The clipper', 'Your files', 'Fixing problems', 'Privacy and AI', 'About'];

const topicTab = (name: string): HTMLElement => screen.getByRole('tab', { name });
const panel = (): HTMLElement => screen.getByRole('tabpanel');

/** Shows a topic, and returns its panel. */
async function openTopic(name: string): Promise<HTMLElement> {
  await userEvent.click(topicTab(name));
  return screen.getByRole('tabpanel', { name });
}

beforeEach(() => {
  vi.clearAllMocks();
});

describe('R114 Help in topics', () => {
  it('R114: seven topics in order, one at a time, nothing collapsible', async () => {
    render(Help);
    expect(screen.getAllByRole('tab').map((t) => t.textContent)).toEqual(TOPICS);
    expect(topicTab('Getting started')).toHaveAttribute('aria-selected', 'true');

    const seen = new Set<string>();
    for (const name of TOPICS) {
      const p = await openTopic(name);
      expect(screen.getAllByRole('tab', { selected: true })).toEqual([topicTab(name)]);
      expect(screen.getAllByRole('tabpanel')).toHaveLength(1);
      expect(within(p).getAllByRole('heading', { level: 2 }).length).toBeGreaterThan(0);
      seen.add(p.textContent);
    }
    expect(seen.size).toBe(TOPICS.length);
    expect(document.querySelector('details')).toBeNull();
  });

  it('R114: getting started leads with the routine, then what you need, then where to look', () => {
    render(Help);
    const headings = within(panel()).getAllByRole('heading', { level: 2 });
    expect(headings.map((h) => h.textContent)).toEqual(['Your routine', 'Before you start', 'If something goes wrong']);
    const steps = within(panel()).getAllByRole('listitem');
    expect(steps.map((s) => s.querySelector('strong')?.textContent)).toEqual(['Clip', 'Generate', 'Apply', 'Follow up']);
  });

  it('R114: getting started leads to Fixing problems, and the focus goes with it', async () => {
    render(Help);
    await userEvent.click(within(panel()).getByRole('button', { name: 'Fixing problems' }));
    expect(screen.getByRole('tabpanel', { name: 'Fixing problems' })).toBeInTheDocument();
    expect(topicTab('Fixing problems')).toHaveFocus();
  });

  it('R114: the credits link GitHub and LinkedIn by name', async () => {
    render(Help);
    const about = await openTopic('About');
    expect(about).toHaveTextContent('Made by Roberto Montero');
    expect(about).not.toHaveTextContent('bot-bbio');
    await userEvent.click(within(about).getByRole('button', { name: 'GitHub' }));
    expect(api.openURL).toHaveBeenLastCalledWith('https://github.com/bot-bbio');
    await userEvent.click(within(about).getByRole('button', { name: 'LinkedIn' }));
    expect(api.openURL).toHaveBeenLastCalledWith('https://linkedin.com/in/alvvays');
  });

  it('R114: About shows the version and links the MIT license', async () => {
    render(Help);
    const about = await openTopic('About');
    await waitFor(() => expect(about).toHaveTextContent('LeGaJ 3.0.0'));
    expect(about).toHaveTextContent('MIT License');
    await userEvent.click(within(about).getByRole('button', { name: 'Read the license' }));
    expect(api.openURL).toHaveBeenLastCalledWith('https://github.com/bot-bbio/legaj/blob/master/LICENSE');
  });

  it('R114: About stays readable when the version can’t be read', async () => {
    api.version.mockRejectedValueOnce(new Error('no'));
    render(Help);
    const about = await openTopic('About');
    expect(about).toHaveTextContent('Made by Roberto Montero');
    expect(about).not.toHaveTextContent('undefined');
  });
});

describe('R115 the stage guide', () => {
  it('R115: eight stages in pipeline order, two marked Automatic', async () => {
    render(Help);
    const stages = await openTopic('Stages');
    const rows = within(stages).getAllByRole('row').slice(1);
    expect(rows.map((r) => within(r).getByRole('rowheader').textContent.trim())).toEqual(STAGES.map((s) => s.label));
    // Each has its own colour, what it means and how a job gets there.
    rows.forEach((r, i) => {
      expect(r.querySelector(`.stage-${STAGES[i]?.id ?? ''}`)).not.toBeNull();
      const cells = within(r).getAllByRole('cell');
      expect(cells).toHaveLength(2);
      for (const c of cells) expect(c.textContent.trim()).not.toBe('');
    });

    const automatic = rows.filter((r) => within(r).queryByText('Automatic') !== null);
    expect(automatic).toHaveLength(2);
    expect(automatic[0]).toHaveTextContent(/Ready.*Automatic.*when everything you chose for a Lead is approved/);
    expect(automatic[1]).toHaveTextContent(/Interviewing.*Automatic.*when you add the first interview round to a Lead, Ready or Applied job/);
  });
});

describe('R75 the facts Help keeps', () => {
  it('getting started walks through applying in batches', () => {
    render(Help);
    expect(panel()).toHaveTextContent(/Generate letters for the jobs you select/);
    expect(panel()).toHaveTextContent(/Turn off Skip review in Settings/);
    expect(panel()).toHaveTextContent(/choose Approve letter/);
    expect(panel()).toHaveTextContent(/Setup asks for each one, and you can run it again/);
  });

  it('privacy shows the AI disclaimer the setup Welcome step shows', async () => {
    render(Help);
    const s = await openTopic('Privacy and AI');
    for (const line of AI_DISCLAIMER) expect(s).toHaveTextContent(line);
  });

  it('R102: Welcome and Help show the same chunk', async () => {
    const said = (p: Element): string => p.textContent.replace(/\s+/g, ' ').trim();
    render(Help);
    const s = await openTopic('Privacy and AI');
    const lines: string[] = [];
    let el = within(s).getByRole('heading', { name: 'AI disclaimer' }).nextElementSibling;
    for (; el instanceof HTMLParagraphElement; el = el.nextElementSibling) lines.push(said(el));
    expect(lines).toEqual(CHUNK);
    document.body.innerHTML = '';
    render(WelcomeStep, { onnext: () => {} });
    expect(Array.from(screen.getByRole('complementary', { name: 'AI disclaimer' }).querySelectorAll('p')).map(said)).toEqual(CHUNK);
  });

  it('R102: privacy says what a clip sends Gemini when it lacks its company or role', async () => {
    render(Help);
    const text = (await openTopic('Privacy and AI')).textContent.replace(/\s+/g, ' ');
    expect(text).toContain('a clipped page’s title and description');
    expect(text).toContain('with your email and phone number removed');
    expect(text).toContain('when LeGaJ can’t find the company or role');
  });

  it('privacy says data stays local, nothing is submitted for you, and how Gemini uses what it gets', async () => {
    render(Help);
    const s = await openTopic('Privacy and AI');
    expect(s).toHaveTextContent(/stores everything you put into it on your computer/);
    expect(s).toHaveTextContent(/never sends an email or submits an application for you/);
    expect(s).toHaveTextContent(/Free tier/);
    expect(s).toHaveTextContent(/Paid tier/);
    expect(s).toHaveTextContent(/which models your key can use/);
    // What else Gemini gets, and the update check, as in PRIVACY.md.
    expect(s).toHaveTextContent(/your resume, when you ask LeGaJ to read it/);
    expect(s).toHaveTextContent(/a letter you wrote, when you use it to set your letter style/);
    expect(s).toHaveTextContent(/a follow-up draft, when you ask Gemini to rewrite it/);
    expect(s).toHaveTextContent(/a clipped page’s title and description, with your email and phone number removed, when LeGaJ can’t find the company or role/);
    expect(s).toHaveTextContent(/asks GitHub whether there is a newer version/);
    await userEvent.click(within(s).getByRole('button', { name: 'Read the full privacy notice' }));
    expect(api.openURL).toHaveBeenLastCalledWith('https://github.com/bot-bbio/legaj/blob/master/PRIVACY.md');
  });

  it('R100: the clipper topic says its window saves the job and closes itself', async () => {
    render(Help);
    const text = (await openTopic('The clipper')).textContent.replace(/\s+/g, ' ');
    expect(text).toContain('closes itself');
    expect(text).not.toMatch(/click Save/i);
  });

  it('R102: Help says LeGaJ has to be running for the clipper to work, and never Start with Windows', async () => {
    render(Help);
    const text = (await openTopic('Getting started')).textContent.replace(/\s+/g, ' ');
    expect(text).toContain('LeGaJ has to be running for the clipper to work.');
    for (const name of TOPICS) expect((await openTopic(name)).textContent).not.toMatch(/with windows/i);
  });

  it('the clipper topic leads to its part of Settings', async () => {
    render(Help);
    const s = await openTopic('The clipper');
    await userEvent.click(within(s).getByRole('button', { name: 'Settings › Browser clipper' }));
    expect(get(route)).toBe('settings');
    expect(get(settingsIntent)).toBe('clipper');
  });

  it('the clipper topic says the window closes itself, and what to do when a page won’t clip', async () => {
    render(Help);
    const s = await openTopic('The clipper');
    expect(s).toHaveTextContent(/saves the job and closes itself/);
    expect(s).toHaveTextContent(/Use Paste job in Pipeline/);
  });

  it.each([
    ['Settings › Browser clipper', 'clipper'],
    ['Settings › API key', 'key'],
  ])('fixing problems: %s leads to its part of Settings', async (name, part) => {
    render(Help);
    const s = await openTopic('Fixing problems');
    expect(s).toHaveTextContent(/choose Waiting for review/);
    await userEvent.click(within(s).getByRole('button', { name }));
    expect(get(route)).toBe('settings');
    expect(get(settingsIntent)).toBe(part);
  });
});
