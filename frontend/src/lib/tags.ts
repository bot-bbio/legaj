import type { Profile } from './api';

/**
 * Tags name kinds of job ("Sales", "Research") on experiences, projects and
 * Research entries (R92, R93). These follow the backend's rules (internal/profile, tags.go):
 * spacing collapses, and case and spacing don't make two tags different.
 */
export const cleanTag = (tag: string): string => tag.trim().split(/\s+/).filter((w) => w !== '').join(' ');

export const tagKey = (tag: string): string => cleanTag(tag).toLowerCase();

/** The profile's distinct tags, each in its first spelling: projects' first, then Research's, then the jobs'. */
export function profileTags(p: Pick<Profile, 'projects' | 'research' | 'experiences'>): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  const all = [...p.projects.flatMap((pr) => pr.tags), ...p.research.flatMap((r) => r.tags), ...p.experiences.flatMap((e) => e.tags)];
  for (const tag of all) {
    const key = tagKey(tag);
    if (key !== '' && !seen.has(key)) {
      seen.add(key);
      out.push(cleanTag(tag));
    }
  }
  return out;
}
