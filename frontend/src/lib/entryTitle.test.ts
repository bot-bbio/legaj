import { describe, expect, it } from 'vitest';

import type { Profile } from './api';
import { nameEntry } from './entryTitle';

const none = { year: 0, month: 0 };
const project = (name: string) => ({ id: '', name, description: '', technologies: [], link: '', details: [], tags: [] });
const profile: Profile = {
  fullName: '',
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
    { id: '', company: '', title: '', location: '', start: none, end: none, current: false, bullets: [], tags: [] },
    { id: '', company: ' Babbage & Co', title: 'Analyst ', location: '', start: none, end: none, current: false, bullets: [], tags: [] },
  ],
  education: [{ id: '', school: 'Home', degree: 'BSc', field: 'Mathematics', location: '', start: none, end: none, gpa: '', details: '' }],
  projects: [project('Engine')],
  research: [project('Bernoulli numbers')],
  // Saving drops the empty ones first, so the next one is number 1.
  skills: [{ category: 'Empty', items: [' '] }, { category: 'Math', items: ['Calculus'] }],
  sections: [{ id: '', title: 'Empty', items: [] }, { id: '', title: 'Awards', items: ['Medal'] }],
};

describe('R113 a save error names the entry its row shows', () => {
  // The messages as internal/profile/validate.go words them.
  it.each([
    ['Experience 2: the end date is before the start date', 'Experience 2 (Analyst, Babbage & Co): the end date is before the start date'],
    ['Education 1 has a field that’s too long.', 'Education 1 (BSc Mathematics, Home) has a field that’s too long.'],
    ['Project 1 lists more than 30 technologies.', 'Project 1 (Engine) lists more than 30 technologies.'],
    ['Research entry 1 needs a name.', 'Research entry 1 (Bernoulli numbers) needs a name.'],
    ['Skill group 1 is too large.', 'Skill group 1 (Math) is too large.'],
    ['Section 1 has more than 30 items.', 'Section 1 (Awards) has more than 30 items.'],
  ])('R113: %s', (message, want) => {
    expect(nameEntry(message, profile)).toBe(want);
  });

  it.each([
    'Experience 1 needs a company or a title.', // no name: its row says "Experience 1"
    'Experience 9 needs a company or a title.',
    'Link 2 must be a web address starting with https://.',
    'Keep it to 50 experiences.',
    'That email address doesn’t look right.',
  ])('R113: left as it is: %s', (message) => {
    expect(nameEntry(message, profile)).toBe(message);
  });
});
