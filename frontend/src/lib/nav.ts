/** The app's top-level sections (R44). The order here is the order of the tabs. */
export type SectionId = 'home' | 'pipeline' | 'interviews' | 'files' | 'profile' | 'settings' | 'help';

export interface NavSection {
  readonly id: SectionId;
  readonly label: string;
}

/**
 * Exactly these seven tabs. The Answer bank and a job's letter and answers
 * live inside them, never as tabs of their own (R43); follow-ups live
 * under Interviews.
 */
export const NAV_SECTIONS: readonly NavSection[] = [
  { id: 'home', label: 'Home' },
  { id: 'pipeline', label: 'Pipeline' },
  { id: 'interviews', label: 'Interviews' },
  { id: 'files', label: 'Files' },
  { id: 'profile', label: 'Profile' },
  { id: 'settings', label: 'Settings' },
  { id: 'help', label: 'Help' },
];

/** Home is where the user lands once setup is finished (R44). */
export const DEFAULT_SECTION: SectionId = 'home';

export function sectionLabel(id: SectionId): string {
  const section = NAV_SECTIONS.find((s) => s.id === id);
  return section ? section.label : id;
}
