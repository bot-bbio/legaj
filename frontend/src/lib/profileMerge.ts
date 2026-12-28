import type { Profile } from './api';

const pick = (draft: string, saved: string): string => (draft.trim() !== '' ? draft : saved);

/**
 * Combines a freshly parsed resume (draft) with the saved profile, so
 * reading a new resume never silently erases what the user typed:
 * - contact details and summary come from the draft only where it has them;
 * - the target role is the user's own words and is kept (U1);
 * - LinkedIn, GitHub and Website come from the draft where it has them;
 *   other links are merged by URL, leaving out any now in a named field;
 * - experience, education, projects, research, skills and extra sections
 *   come from the draft when it has any (the resume is their source),
 *   otherwise the saved ones stay.
 */
export function mergeDraft(saved: Profile, draft: Profile): Profile {
  const linkedIn = pick(draft.linkedIn, saved.linkedIn);
  const gitHub = pick(draft.gitHub, saved.gitHub);
  const website = pick(draft.website, saved.website);
  const named = new Set([linkedIn, gitHub, website]);
  const urls = new Set(saved.links.map((l) => l.url));
  const links = [...saved.links, ...draft.links.filter((l) => !urls.has(l.url))];
  return {
    fullName: pick(draft.fullName, saved.fullName),
    email: pick(draft.email, saved.email),
    phone: pick(draft.phone, saved.phone),
    location: pick(draft.location, saved.location),
    headline: pick(draft.headline, saved.headline),
    summary: pick(draft.summary, saved.summary),
    targetRole: pick(saved.targetRole, draft.targetRole),
    linkedIn,
    gitHub,
    website,
    links: links.filter((l) => !named.has(l.url)),
    experiences: draft.experiences.length > 0 ? draft.experiences : saved.experiences,
    education: draft.education.length > 0 ? draft.education : saved.education,
    projects: draft.projects.length > 0 ? draft.projects : saved.projects,
    research: draft.research.length > 0 ? draft.research : saved.research,
    skills: draft.skills.length > 0 ? draft.skills : saved.skills,
    sections: draft.sections.length > 0 ? draft.sections : saved.sections,
  };
}

/**
 * True when saving the merge would replace experience, education,
 * projects, research, skills or extra sections already saved.
 */
export function replacesHistory(saved: Profile, draft: Profile): boolean {
  return (
    (draft.experiences.length > 0 && saved.experiences.length > 0) ||
    (draft.education.length > 0 && saved.education.length > 0) ||
    (draft.projects.length > 0 && saved.projects.length > 0) ||
    (draft.research.length > 0 && saved.research.length > 0) ||
    (draft.skills.length > 0 && saved.skills.length > 0) ||
    (draft.sections.length > 0 && saved.sections.length > 0)
  );
}
