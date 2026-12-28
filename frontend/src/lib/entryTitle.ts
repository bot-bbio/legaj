import type { Education, Experience, Profile, Project, Section, SkillGroup } from './api';

/** The parts that say something, trimmed and joined. */
const named = (sep: string, ...parts: string[]): string =>
  parts
    .map((p) => p.trim())
    .filter((p) => p !== '')
    .join(sep);

// What each kind of entry is called on its row (R113); empty while it has no name.
export const experienceTitle = (e: Experience): string => named(', ', e.title, e.company);
export const educationTitle = (e: Education): string => named(', ', named(' ', e.degree, e.field), e.school);
export const projectTitle = (p: Project): string => p.name.trim();
export const skillGroupTitle = (g: SkillGroup): string => g.category.trim();
export const sectionTitle = (s: Section): string => s.title.trim();

// Saving drops a skill group or an extra section with no items before it numbers them.
const hasItems = (e: { items: string[] }): boolean => e.items.some((i) => i.trim() !== '');

/** Each kind's titles in the order the save numbers them, by the name its messages use. */
const TITLES: Record<string, (p: Profile) => string[]> = {
  Experience: (p) => p.experiences.map(experienceTitle),
  Education: (p) => p.education.map(educationTitle),
  Project: (p) => p.projects.map(projectTitle),
  'Research entry': (p) => p.research.map(projectTitle),
  'Skill group': (p) => p.skills.filter(hasItems).map(skillGroupTitle),
  Section: (p) => p.sections.filter(hasItems).map(sectionTitle),
};

/**
 * A refused save says which entry by its number ("Experience 3: …",
 * internal/profile/validate.go), but a row shows its title. This adds the
 * title after the number; a message about anything else stays as it is.
 */
export function nameEntry(message: string, profile: Profile): string {
  const found = /^(Experience|Education|Project|Research entry|Skill group|Section) (\d+)/.exec(message);
  if (!found) return message;
  const [place, kind = '', number] = found;
  const title = TITLES[kind]?.(profile)[Number(number) - 1] ?? '';
  return title === '' ? message : `${place} (${title})${message.slice(place.length)}`;
}
