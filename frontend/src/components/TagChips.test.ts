import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';

import { profileTags } from '../lib/tags';
import TagChips from './TagChips.svelte';

/**
 * Renders the chips with their props kept in step, as a parent would. The
 * profile's tags stay those given (another entry has them) plus this one's.
 */
function setup(tags: string[], all: string[]) {
  const changes: string[][] = [];
  const name = 'Analyst, Babbage & Co';
  function onchange(next: string[]): void {
    changes.push(next);
    void view.rerender({ tags: next, all: [...new Set([...all, ...next])], name, onchange });
  }
  const view = render(TagChips, { props: { tags, all, name, onchange } });
  return { changes, group: () => screen.getByRole('group', { name: `Tags: ${name}` }) };
}

describe('R92 tag chips', () => {
  it('R92: chips add and remove', async () => {
    const user = userEvent.setup();
    const { changes, group } = setup(['Sales'], ['Sales', 'Research']);
    const g = within(group());

    // A click on a chip removes it.
    await user.click(g.getByRole('button', { name: 'Remove tag Sales' }));
    expect(changes.at(-1)).toEqual([]);

    // One of the profile's other tags is a quick pick.
    await user.click(g.getByRole('button', { name: 'Add tag Research' }));
    expect(changes.at(-1)).toEqual(['Research']);
    expect(g.queryByRole('button', { name: 'Add tag Research' })).not.toBeInTheDocument();

    // One typed, with Enter: spacing collapses. A typed tag the profile
    // has takes the profile's spelling, and one already here adds nothing.
    await user.type(g.getByRole('textbox', { name: 'New tag: Analyst, Babbage & Co' }), '  data   work {Enter}');
    expect(changes.at(-1)).toEqual(['Research', 'data work']);
    const before = changes.length;
    await user.type(g.getByRole('textbox', { name: 'New tag: Analyst, Babbage & Co' }), 'RESEARCH{Enter}');
    expect(changes.length).toBe(before);
  });

  it('R92: a fifth tag is refused with a message', async () => {
    const user = userEvent.setup();
    const { changes, group } = setup(['Sales'], ['Sales', 'Research', 'Design', 'Ops']);
    const g = within(group());
    const box = g.getByRole('textbox', { name: 'New tag: Analyst, Babbage & Co' });
    await user.type(box, 'Teaching');
    await user.click(g.getByRole('button', { name: 'Add tag' }));
    expect(changes).toEqual([]);
    expect(screen.getByRole('alert')).toHaveTextContent('A profile keeps at most 4 tags: Sales, Research, Design, Ops.');
    // One the profile already has is still taken, typed in any case, with
    // the profile's spelling.
    await user.clear(box);
    await user.type(box, 'design{Enter}');
    expect(changes.at(-1)).toEqual(['Sales', 'Design']);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('a tag is at most 24 characters long as typed', () => {
    setup([], []);
    expect(screen.getByRole('textbox', { name: 'New tag: Analyst, Babbage & Co' })).toHaveAttribute('maxlength', '24');
  });

  it('the profile’s tags: projects’ first, one spelling each', () => {
    expect(
      profileTags({
        projects: [{ id: '', name: 'P', description: '', technologies: [], link: '', details: [], tags: [' Design '] }],
        // Research's tags come after the projects' and before the jobs' (R93).
        research: [{ id: '', name: 'R', description: '', technologies: [], link: '', details: [], tags: ['Field  work', 'DESIGN'] }],
        experiences: [
          {
            id: '',
            company: '',
            title: 'T',
            location: '',
            start: { year: 0, month: 0 },
            end: { year: 0, month: 0 },
            current: false,
            bullets: [],
            tags: ['Sales', 'design', 'sales  '],
          },
        ],
      }),
    ).toEqual(['Design', 'Field work', 'Sales']);
  });
});
