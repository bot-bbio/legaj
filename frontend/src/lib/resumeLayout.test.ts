import { describe, expect, it } from 'vitest';

import type { ResumeArrangement } from './api';
import { choicesFor, headingOf, isLead, leadOf, placeUnder, withHeading } from './resumeLayout';

const parts = [
  { id: 'experience', title: 'Professional Experience' },
  { id: 'education', title: 'Education' },
  { id: 'skills', title: 'Skills' },
  { id: 'section:pub', title: 'Published Research' },
  { id: 'section:talks', title: 'Conference Presentations' },
];
const none: ResumeArrangement = { parts, groups: [] };
const one: ResumeArrangement = { parts, groups: [{ heading: 'Education and Research', parts: ['education', 'section:pub'] }] };

describe('R121: section groups', () => {
  it('putting a section under another starts a group headed with both titles', () => {
    expect(placeUnder(none, 'section:pub', 'education')).toEqual([
      { heading: 'Education and Published Research', parts: ['education', 'section:pub'] },
    ]);
  });

  it('a second one joins the group, keeping its heading', () => {
    expect(placeUnder(one, 'section:talks', 'education')).toEqual([
      { heading: 'Education and Research', parts: ['education', 'section:pub', 'section:talks'] },
    ]);
  });

  it('moving one to another section takes it out of its group, and a group of one goes', () => {
    expect(placeUnder(one, 'section:pub', 'skills')).toEqual([{ heading: 'Skills and Published Research', parts: ['skills', 'section:pub'] }]);
    expect(placeUnder(one, 'section:pub', '')).toEqual([]);
  });

  it('a section with others under it stays where it is', () => {
    expect(placeUnder(one, 'education', 'skills')).toEqual(one.groups);
  });

  it('a new heading is cut to 80 characters', () => {
    const long = { parts: [...parts, { id: 'section:x', title: 'X'.repeat(90) }], groups: [] };
    const [g] = placeUnder(long, 'section:x', 'education');
    expect(g?.heading).toHaveLength(80);
  });

  it('reads where a section is and what it can go under', () => {
    expect(leadOf(one.groups, 'section:pub')).toBe('education');
    expect(leadOf(one.groups, 'education')).toBe('');
    expect(isLead(one.groups, 'education')).toBe(true);
    expect(isLead(one.groups, 'section:pub')).toBe(false);
    expect(headingOf(one.groups, 'education')).toBe('Education and Research');
    // Not itself, and not a section that is under another: one level deep.
    expect(choicesFor(one, 'section:talks').map((p) => p.id)).toEqual(['experience', 'education', 'skills']);
  });

  it('renames a group, leaving the others alone', () => {
    const two = [...one.groups, { heading: 'Skills and Talks', parts: ['skills', 'section:talks'] }];
    expect(withHeading(two, 'education', 'Education & Research')).toEqual([
      { heading: 'Education & Research', parts: ['education', 'section:pub'] },
      { heading: 'Skills and Talks', parts: ['skills', 'section:talks'] },
    ]);
  });
});
