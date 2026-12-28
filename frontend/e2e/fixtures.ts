/**
 * Data for the fake backend: a finished setup and a pipeline full of
 * realistic rows, with long names that stress the layout the way real job
 * titles do. All of it is made up.
 */
import type { ApplicationRow, RoundLists, StatsView } from '../src/lib/api';
import type { FakeData } from './fake-backend';

const companies = [
  'Northwind Logistics',
  'Contoso Health Systems International',
  'Fabrikam',
  'Wide World Importers & Distribution Co.',
  'Tailspin Toys',
  'Adventure Works Cycles',
  'Woodgrove Bank',
  'Lucerne Publishing Group',
];
const roles = [
  'Senior Data Analyst, Supply Chain Forecasting and Planning',
  'Business Intelligence Developer II',
  'Analyst',
  'Product Analyst – Growth & Monetization (Remote, North America)',
  'Junior Data Scientist',
  'Reporting Specialist',
];
const locations = ['Springfield, IL', 'Remote', 'Toronto, ON, Canada', 'New York, NY (Hybrid, 3 days in office)'];
const notes = [
  'Referred by Sam; ask about the team size and the on-call rotation before the second round',
  'Recruiter call Tuesday',
  'Salary band 95–110k. Hybrid two days. Follow up with Priya after the hiring freeze lifts in January.',
];
const stages = ['lead', 'ready', 'applied', 'interviewing', 'offer', 'rejected', 'withdrawn', 'ghosted'] as const;

/** n made-up applications, newest first. */
export function applications(n: number): ApplicationRow[] {
  return Array.from({ length: n }, (_, i): ApplicationRow => {
    const created = new Date(Date.UTC(2026, 9, 28, 15, 4, 5) - i * 6 * 3_600_000).toISOString();
    const stage = stages[i % stages.length] ?? 'lead';
    return {
      id: i + 1,
      company: i % 11 === 5 ? '' : (companies[i % companies.length] ?? ''),
      role: roles[i % roles.length] ?? '',
      location: locations[i % locations.length] ?? '',
      url: `https://jobs.example.com/posting/${i + 1}`,
      stage,
      source: i % 2 === 0 ? 'clip' : 'paste',
      materials: i % 32 === 24 ? 'answers' : 'letter',
      letterVersion: i % 3 === 0 ? 1 : 0,
      notes: i % 4 === 1 ? notes[i % notes.length] ?? '' : '',
      draftWaiting: stage === 'lead' && i % 16 === 0,
      createdAt: created,
      appliedAt: stage === 'lead' || stage === 'ready' ? '' : created,
    };
  });
}

/** The questions to ask of the job at Interviewing (R85), long enough to wrap. */
const questions = [
  'What would make the first ninety days in this role a success, and how would you measure it?',
  'How does the analytics team decide which requests from Growth and Monetization to take on first?',
  'Which reports does the team own end to end today, and which are still built by hand each month?',
  'How do analysts and engineers share the work of keeping the data pipelines healthy?',
  'What is the hardest forecasting problem the team has faced this year?',
  'How is feedback on an analysis shared before it reaches leadership?',
  'Which tools does the team use every day, and which would you like to replace?',
  'How has the team grown over the last year, and where is it heading next?',
  'What do the people who do well on this team have in common?',
  'What are the next steps after this interview, and when should I expect to hear back?',
];

/** The job at Interviewing (fixture i = 3): a round coming up and one past, each carrying its application's list (R85). */
function roundsFor(app: ApplicationRow | undefined): RoundLists {
  if (!app) return { upcoming: [], past: [] };
  const common = {
    appId: app.id,
    company: app.company,
    role: app.role,
    stage: app.stage,
    zone: 'America/Chicago',
    location: '',
    link: '',
    prepNotes: '',
    postNotes: '',
    outcome: '',
    questions,
  };
  return {
    upcoming: [
      {
        ...common,
        id: 41,
        local: '2026-11-12T14:00',
        startsAt: '2026-11-12T20:00:00Z',
        endsAt: '2026-11-12T21:00:00Z',
        durationMin: 60,
        kind: 'video',
        link: 'https://meet.example.com/abc-defg-hij',
        interviewers: [{ name: 'Priya Natarajan', title: 'Analytics Manager', email: '' }],
      },
    ],
    past: [
      {
        ...common,
        id: 40,
        local: '2026-10-28T10:30',
        startsAt: '2026-10-28T15:30:00Z',
        endsAt: '2026-10-28T16:00:00Z',
        durationMin: 30,
        kind: 'phone',
        interviewers: [{ name: 'Sam Okafor', title: 'Recruiter', email: '' }],
        outcome: 'Passed',
      },
    ],
  };
}

function statsFor(rows: ApplicationRow[]): StatsView {
  const counts: Record<string, number> = {};
  for (const r of rows) counts[r.stage] = (counts[r.stage] ?? 0) + 1;
  return {
    counts,
    total: rows.length,
    draftsWaiting: 0,
    recent: rows.slice(0, 5).map((r) => ({ id: r.id, company: r.company, role: r.role, stage: r.stage, createdAt: r.createdAt })),
  };
}

/** A finished setup with `rows` applications. */
export function baseData(rows = 60): FakeData {
  const apps = applications(rows);
  return {
    startup: { kind: 'ready', movedAside: '', backups: [], message: '' },
    version: '3.0.0-e2e',
    update: { available: false, latest: '', url: '' },
    clip: { running: true, port: 47123, needsReinstall: false, message: '' },
    settings: {
      settings: {
        models: [],
        skipReview: false,
        defaultMaterials: 'letter',
        followUpDays: 7,
        updateCheck: false,
        appearance: 'system',
      },
      key: { saved: true, masked: '••••WXYZ' },
    },
    profile: {
      fullName: 'Alex Rivera',
      email: 'alex.rivera@example.com',
      phone: '(555) 010-0199',
      location: 'Springfield, IL',
      headline: 'Data analyst',
      targetRole: 'Data Analyst',
      summary: 'Four years turning operational data into forecasts.',
      linkedIn: '',
      gitHub: '',
      website: '',
      links: [],
      experiences: [],
      education: [],
      projects: [],
      research: [],
      skills: [],
      sections: [],
    },
    resume: { id: 1, fileName: 'Alex Rivera Resume.pdf', sizeBytes: 92_000, uploadedAt: '2026-10-01T12:00:00Z' },
    resumeLayout: {
      parts: [
        { id: 'experience', title: 'Professional Experience' },
        { id: 'education', title: 'Education' },
        { id: 'skills', title: 'Skills' },
        { id: 'section:pub', title: 'Published Research' },
        { id: 'section:talks', title: 'Conference Presentations' },
      ],
      groups: [{ heading: 'Education and Research', parts: ['education', 'section:pub', 'section:talks'] }],
    },
    onboarding: {
      finished: true,
      steps: [
        { id: 'key', done: true },
        { id: 'resume', done: true },
        { id: 'profile', done: true },
        { id: 'clipper', done: true },
      ],
    },
    applications: apps,
    stats: statsFor(apps),
    reviewQueue: apps
      .filter((a) => a.draftWaiting)
      .map((a) => ({ appId: a.id, company: a.company, role: a.role, status: 'draft', reason: '', model: 'gemini-3.1-flash-lite' })),
    bank: [],
    answers: [
      {
        id: 1,
        appId: 1,
        question: 'Describe a time you turned messy shipment data into a decision your operations team acted on, and what changed afterwards.',
        answer: '',
        options: [
          'At Northwind Traders International Logistics I rebuilt the weekly carrier scorecard in SQL and Power BI. Late deliveries had been argued about for months, with each region keeping its own spreadsheet. I merged the feeds, agreed one definition of late with the three regional managers, and published the scorecard every Monday. Within two quarters late deliveries fell by 18%, and the carrier reviews moved from blame to a short list of fixes each carrier owned.',
        ],
        status: 'draft',
        inBank: false,
        updated: '2026-11-02T09:00:00Z',
      },
    ],
    due: [],
    rounds: roundsFor(apps[3]),
    questions: apps[3] ? { [apps[3].id]: questions } : {},
    // 40 characters: the open button wraps it, never the page (R107, R70).
    gmailAccount: 'alex.rivera.job.applications.1@gmail.com',
    files: {
      folder: 'C:\\Users\\alex\\Documents\\LeGaJ',
      chosen: true,
      // Every job with a letter has its PDF in the save folder.
      files: apps
        .filter((a) => a.letterVersion > 0)
        .map((a) => ({
          path: `C:\\Users\\alex\\Documents\\LeGaJ\\${a.company}\\Cover letter v1.pdf`,
          name: 'Cover letter v1.pdf',
          folder: a.company,
          kind: 'letter',
          appId: a.id,
          company: a.company,
          role: a.role,
          size: 48_000,
          modified: '2026-11-03T10:00:00Z',
        })),
      truncated: false,
    },
    modelNotice: [],
    letterTemplate: {
      source: 'own',
      text: 'Dear [Hiring Manager],\n\nI am applying for the [Target Role] role at [Target Company].\n\nBest regards,\n\n[Full Name]',
    },
    // Long labels and a full set of picks, so the layout checks see every control (R83, R98).
    letterPrefs: {
      count: 2,
      emphasis: [],
      keySkills: ['Supply chain analytics'],
      emphasisGone: false,
      roles: [
        { section: 'experience', id: 'e1', label: 'Senior Supply Chain Data Analyst, Northwind Traders International Logistics' },
        { section: 'experience', id: 'e2', label: 'Research Analyst, Lumen Labs' },
        { section: 'experience', id: 'e3', label: 'Sales Associate, Contoso Retail' },
      ],
      skills: ['SQL', 'Power BI', 'Forecasting', 'Survey design'],
      style: 'growth',
      mode: 'strict',
      note: 'Shorter. Plainer words',
    },
    letterFocus: {
      kind: 'Research',
      matched: ['research', 'analysis'],
      picked: false,
      pickGone: false,
      emphasisGone: false,
      featured: [
        { section: 'experience', id: 'e2', label: 'Research Analyst, Lumen Labs' },
        { section: 'research', id: 'r1', label: 'Weather and bus ridership in Springfield' },
      ],
      count: 2,
      keySkills: ['Supply chain analytics'],
      style: 'growth',
      tags: ['Research', 'Sales'],
    },
  };
}
