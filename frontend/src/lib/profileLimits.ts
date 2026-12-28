/**
 * The profile's limits as the backend enforces them (internal/profile,
 * validate.go; R9, R59, R60). The form shows them and stops at them, so a
 * save is never refused for a count the user couldn't see.
 * TestR60_ProfileLimitsMatchTheUI (internal/profile) keeps the two in step.
 */
export const PROFILE_LIMITS = {
  /** Names, titles, places, one technology. */
  short: 200,
  /** One bullet, one detail, one item, one web address. */
  bullet: 1000,
  /** Other links, besides LinkedIn, GitHub and Portfolio. */
  links: 10,
  projects: 20,
  /** Research entries, which have a project's fields and limits (R93). */
  research: 20,
  /** Technologies per project. */
  techs: 30,
  /** Details per project. */
  details: 30,
  gpa: 20,
  sections: 10,
  /** Items per extra section. */
  sectionRows: 30,
  /** Distinct tags across the profile (R92). */
  tags: 4,
  /** Characters in one tag. */
  tagLength: 24,
} as const;

/** An absolute http(s) address the backend accepts (profile.IsWebURL). */
export function isWebUrl(text: string): boolean {
  if (text.length > PROFILE_LIMITS.bullet) return false;
  try {
    const u = new URL(text);
    return (u.protocol === 'https:' || u.protocol === 'http:') && u.host !== '';
  } catch {
    return false;
  }
}

/** Text typed one entry per line, as the profile stores it. */
export const linesOf = (text: string): string[] => text.split('\n');
