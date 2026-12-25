import type { Profile } from './api';
import { formatYearMonth } from './dates';

/** A re-read's sections, in the order the comparison shows them (R64, profile.SectionIDs). */
export const PROFILE_SECTIONS: readonly { id: string; label: string }[] = [
  { id: 'about', label: 'About you' },
  { id: 'links', label: 'Links' },
  { id: 'experience', label: 'Experience' },
  { id: 'education', label: 'Education' },
  { id: 'projects', label: 'Projects' },
  { id: 'research', label: 'Research' },
  { id: 'skills', label: 'Skills' },
  { id: 'sections', label: 'Extra sections' },
];

export const sectionLabel = (id: string): string => PROFILE_SECTIONS.find((s) => s.id === id)?.label ?? id;

const joined = (...parts: string[]): string => parts.filter((p) => p !== '').join(', ');
const span = (start: string, end: string): string => [start, end].filter((x) => x !== '').join(' to ');
const short = (text: string, max = 120): string => (text.length > max ? `${text.slice(0, max - 1)}…` : text);
// An entry's tags are part of it (R64, R92), so a re-read shows them.
const withTags = (line: string, tags: string[]): string => (tags.length > 0 ? `${line} [${tags.join(', ')}]` : line);

/**
 * One section of a profile as a few lines of text, to set what's saved
 * beside what the resume gives. The target role is the user's own words and
 * a re-read never changes it (U1), so it isn't shown.
 */
export function sectionLines(p: Profile, id: string): string[] {
  switch (id) {
    case 'about':
      return [p.fullName, p.headline, joined(p.email, p.phone, p.location), short(p.summary)].filter((l) => l !== '');
    case 'links':
      return [p.linkedIn, p.gitHub, p.website, ...p.links.map((l) => joined(l.label, l.url))].filter((l) => l !== '');
    case 'experience':
      return p.experiences.map((e) =>
        withTags(joined(joined(e.title, e.company), span(formatYearMonth(e.start), e.current ? 'now' : formatYearMonth(e.end))), e.tags),
      );
    case 'education':
      return p.education.map((e) => joined(e.degree, e.field, e.school));
    case 'projects':
      return p.projects.map((pr) => withTags(pr.name, pr.tags));
    case 'research':
      return p.research.map((r) => withTags(r.name, r.tags));
    case 'skills':
      return p.skills.map((g) => (g.category ? `${g.category}: ${g.items.join(', ')}` : g.items.join(', ')));
    case 'sections':
      return p.sections.map((s) => `${s.title} (${s.items.length} ${s.items.length === 1 ? 'item' : 'items'})`);
    default:
      return [];
  }
}
