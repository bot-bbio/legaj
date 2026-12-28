import { describe, expect, it } from 'vitest';

import type { Profile } from './api';
import { mergeDraft, replacesHistory } from './profileMerge';

const empty = (): Profile => ({
  fullName: '', email: '', phone: '', location: '', headline: '', targetRole: '', summary: '',
  linkedIn: '', gitHub: '', website: '',
  links: [], experiences: [], education: [], projects: [], research: [], skills: [], sections: [],
});

const saved = (): Profile => ({
  ...empty(),
  fullName: 'Ada Lovelace',
  email: 'ada@old.example',
  summary: 'Hand-written summary.',
  targetRole: 'Junior Data Engineer',
  links: [{ label: 'Site', url: 'https://ada.example' }],
  skills: [{ category: 'Math', items: ['Calculus'] }],
  experiences: [{ id: 'e1', company: 'Old Co', title: 'Clerk', location: '', start: { year: 1840, month: 0 }, end: { year: 0, month: 0 }, current: false, bullets: [], tags: [] }],
});

const draft = (): Profile => ({
  ...empty(),
  fullName: 'Ada King',
  email: 'ada@new.example',
  links: [{ label: 'GitHub', url: 'https://github.com/ada' }, { label: 'Site', url: 'https://ada.example' }],
  experiences: [{ id: '', company: 'Babbage & Co', title: 'Analyst', location: '', start: { year: 1842, month: 1 }, end: { year: 1843, month: 9 }, current: false, bullets: ['Notes A-G'], tags: [] }],
});

describe('R9/R7 merging a resume draft into a saved profile (gate CR1)', () => {
  it('keeps what the draft lacks and takes the history the draft has', () => {
    const m = mergeDraft(saved(), draft());
    expect(m.fullName).toBe('Ada King');
    expect(m.email).toBe('ada@new.example');
    expect(m.summary).toBe('Hand-written summary.');
    expect(m.targetRole).toBe('Junior Data Engineer'); // never blanked (U1)
    expect(m.links.map((l) => l.url)).toEqual(['https://ada.example', 'https://github.com/ada']);
    expect(m.skills).toEqual([{ category: 'Math', items: ['Calculus'] }]);
    expect(m.experiences.map((e) => e.company)).toEqual(['Babbage & Co']);
  });

  it('says when saving would replace history the user already has', () => {
    expect(replacesHistory(saved(), draft())).toBe(true);
    expect(replacesHistory(empty(), draft())).toBe(false);
    expect(replacesHistory(saved(), { ...draft(), experiences: [] })).toBe(false);
  });
});

describe('R59/R60 the new profile fields survive a merge', () => {
  const project = { id: 'p1', name: 'Engine notes', description: '', technologies: ['Cards'], link: '', details: [], tags: [] };
  const section = { id: 's1', title: 'Awards', items: ['Royal Society guest'] };
  const withNew = (): Profile => ({
    ...saved(),
    linkedIn: 'https://linkedin.com/in/ada-old',
    website: 'https://ada.example',
    links: [{ label: 'Talk', url: 'https://talks.example/ada' }],
    projects: [project],
    sections: [section],
  });

  it('keeps saved named links, projects and sections the draft lacks', () => {
    const m = mergeDraft(withNew(), empty());
    expect([m.linkedIn, m.gitHub, m.website]).toEqual(['https://linkedin.com/in/ada-old', '', 'https://ada.example']);
    expect(m.links).toEqual([{ label: 'Talk', url: 'https://talks.example/ada' }]);
    expect(m.projects).toEqual([project]);
    expect(m.sections).toEqual([section]);
  });

  it('takes the draft\'s named links and drops other links now in a named field', () => {
    const m = mergeDraft(withNew(), { ...draft(), linkedIn: 'https://linkedin.com/in/ada', gitHub: 'https://github.com/ada' });
    expect([m.linkedIn, m.gitHub, m.website]).toEqual(['https://linkedin.com/in/ada', 'https://github.com/ada', 'https://ada.example']);
    expect(m.links.map((l) => l.url)).toEqual(['https://talks.example/ada']);
  });

  it('takes the draft\'s projects and sections, and says that replaces saved ones', () => {
    const other = { ...project, id: '', name: 'Bernoulli table' };
    const extra = { ...section, id: '', title: 'Languages' };
    const fromProjects = { ...empty(), projects: [other] };
    const fromSections = { ...empty(), sections: [extra] };
    // Research (R93) is a list of projects' shape and merges as they do.
    const fromResearch = { ...empty(), research: [{ ...other, name: 'Ridership study' }] };
    expect(mergeDraft({ ...withNew(), research: [project] }, empty()).research).toEqual([project]);
    expect(mergeDraft({ ...withNew(), research: [project] }, fromResearch).research).toEqual(fromResearch.research);
    expect(replacesHistory({ ...withNew(), research: [project] }, fromResearch)).toBe(true);
    expect(replacesHistory(empty(), fromResearch)).toBe(false);
    expect(mergeDraft(withNew(), fromProjects).projects).toEqual([other]);
    expect(mergeDraft(withNew(), fromSections).sections).toEqual([extra]);
    expect(replacesHistory(withNew(), fromProjects)).toBe(true);
    expect(replacesHistory(withNew(), fromSections)).toBe(true);
    expect(replacesHistory(empty(), fromProjects)).toBe(false);
  });
});
