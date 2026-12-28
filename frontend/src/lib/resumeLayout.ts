/**
 * Arrange sections' rules (R121): mix and match the resume's sections, one
 * level deep. A group is its first section (the one the others are under)
 * and the sections under it; Go prints them under the group's heading.
 */
import type { ResumeArrangement, ResumeGroup, ResumePart } from './api';

/** A group's heading, in characters (settings.MaxGroupHeading). */
export const MAX_GROUP_HEADING = 80;

/** The section key is under, or '' when it has its own heading. */
export function leadOf(groups: readonly ResumeGroup[], key: string): string {
  for (const g of groups) if (g.parts.indexOf(key) > 0) return g.parts[0] ?? '';
  return '';
}

/** Whether other sections are under key. */
export function isLead(groups: readonly ResumeGroup[], key: string): boolean {
  return groups.some((g) => g.parts[0] === key);
}

/** The heading of the group key leads, or ''. */
export function headingOf(groups: readonly ResumeGroup[], key: string): string {
  return groups.find((g) => g.parts[0] === key)?.heading ?? '';
}

/** What key can go under: any other section on its own heading. */
export function choicesFor(a: ResumeArrangement, key: string): ResumePart[] {
  return a.parts.filter((p) => p.id !== key && leadOf(a.groups, p.id) === '');
}

const copy = (groups: readonly ResumeGroup[]): ResumeGroup[] => groups.map((g) => ({ heading: g.heading, parts: [...g.parts] }));

/** Cuts a heading to the limit, by characters. */
const clip = (s: string): string => Array.from(s).slice(0, MAX_GROUP_HEADING).join('').trim();

/**
 * The groups with key moved under lead ('' for its own heading). A new group
 * is headed "<lead> and <key>"; a group left with one section goes. A section
 * with others under it stays where it is.
 */
export function placeUnder(a: ResumeArrangement, key: string, lead: string): ResumeGroup[] {
  if (isLead(a.groups, key)) return copy(a.groups);
  const groups = copy(a.groups)
    .map((g) => ({ heading: g.heading, parts: g.parts.filter((p) => p !== key) }))
    .filter((g) => g.parts.length >= 2);
  if (lead === '') return groups;
  const into = groups.find((g) => g.parts[0] === lead);
  if (into) {
    into.parts.push(key);
    return groups;
  }
  const title = (k: string): string => a.parts.find((p) => p.id === k)?.title ?? '';
  return [...groups, { heading: clip(`${title(lead)} and ${title(key)}`), parts: [lead, key] }];
}

/** The groups with lead's heading changed. */
export function withHeading(groups: readonly ResumeGroup[], lead: string, heading: string): ResumeGroup[] {
  return copy(groups).map((g) => (g.parts[0] === lead ? { heading, parts: g.parts } : g));
}
