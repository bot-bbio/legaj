/**
 * A stand-in for LeGaJ's Go backend in the real-browser layout suite (R70).
 *
 * The Wails bindings call `window.go.main.<API>.<Method>()` and
 * `window.runtime.*`, so the suite serves the real production build and
 * defines those objects before the app loads. Reads return the typed data
 * below; the writes the suite makes (a stage change, a follow-up draft
 * saved, switched or guided, the Gmail address) succeed and change
 * nothing. A call the fake doesn't handle is rejected and recorded in
 * `window.__legajUnhandled`, which `expectAllHandled` turns into a failure
 * naming the method, instead of a mysterious blank screen.
 */
import { expect, type Page } from '@playwright/test';

import type {
  Answer,
  ApplicationRow,
  ClipStatus,
  DueView,
  FileListing,
  LetterFocusView,
  LetterPrefsView,
  LetterTemplate,
  OnboardingState,
  Profile,
  ResumeArrangement,
  ResumeFileView,
  ReviewItem,
  RoundLists,
  SettingsView,
  StartupView,
  StatsView,
  UpdateResult,
} from '../src/lib/api';

/** Everything the fake backend answers. */
export interface FakeData {
  startup: StartupView;
  version: string;
  update: UpdateResult;
  clip: ClipStatus;
  settings: SettingsView;
  /** Models Gemini stopped offering, not yet dismissed (R68). */
  modelNotice: string[];
  profile: Profile;
  resume: ResumeFileView;
  /** Arrange sections' list and saved groups (R121). */
  resumeLayout: ResumeArrangement;
  onboarding: OnboardingState;
  applications: ApplicationRow[];
  stats: StatsView;
  reviewQueue: ReviewItem[];
  bank: Answer[];
  /** Every job page's answers (R97: one draft, so the redo controls show). */
  answers: Answer[];
  due: DueView[];
  rounds: RoundLists;
  /** Each application's questions to ask, by application ID (R85); none if absent. */
  questions: Record<number, string[]>;
  /** The save folder's listing (R58). */
  files: FileListing;
  /** The Gmail account drafts open in, which the open button names (R107); "" for none. */
  gmailAccount: string;
  /** Letter style's template: the user's own, so the checks see R98's mode and note. */
  letterTemplate: LetterTemplate;
  /** Letter style's focus answers (R83), mode and note (R98). */
  letterPrefs: LetterPrefsView;
  /** Every job's letter focus (R94). */
  letterFocus: LetterFocusView;
}

/** Installs the fake before any page script runs. */
export async function installFakeBackend(page: Page, data: FakeData): Promise<void> {
  // This function is serialized into the page: it may use only its argument.
  await page.addInitScript((d: FakeData) => {
    type Handler = (...args: unknown[]) => unknown;
    const reads: Record<string, Record<string, Handler>> = {
      App: {
        Startup: () => d.startup,
        Version: () => d.version,
        CheckForUpdate: () => d.update,
        ClipStatus: () => d.clip,
      },
      SettingsAPI: {
        GetSettings: () => d.settings,
        ModelNotice: () => d.modelNotice,
        Models: () => ({
          models: [
            { id: 'gemini-3.5-flash-lite', displayName: 'Gemini 3.5 Flash-Lite' },
            { id: 'gemini-3.5-flash', displayName: 'Gemini 3.5 Flash' },
          ],
          order: ['gemini-3.5-flash-lite', 'gemini-3.5-flash'],
        }),
        SaveFolder: () => ({ path: d.files.folder, chosen: d.files.chosen, synced: '' }),
        LetterMove: () => ({ moved: 0, failed: [] }),
        // The folder dialog's pick, already turned into the folder it saves to (R101).
        PickSaveFolder: () => ({
          cancelled: false,
          current: false,
          check: { path: 'D:\\Job Hunt\\LeGaJ', ok: true, reason: '', synced: '', exists: false },
        }),
        // Send with's Gmail address (R89): stored trimmed; one "@" or nothing.
        SaveGmailAddress: (address) => {
          const a = String(address).trim();
          if (a !== '' && a.split('@').length !== 2) throw new Error('Enter one email address, like name@gmail.com, or leave it empty.');
          return a;
        },
      },
      ProfileAPI: {
        GetProfile: () => d.profile,
        CurrentResume: () => d.resume,
        // R104: a made-up path; the layout suite never reads the file.
        ExportResume: (useAsCurrent) => ({
          path: `C:\\Users\\you\\Documents\\LeGaJ\\Resumes\\${d.profile.fullName} - Resume.pdf`,
          current: useAsCurrent === true,
        }),
        ResumeLayout: () => d.resumeLayout,
        // R121: saved as asked; the next read gives the fixture's again.
        SaveResumeLayout: (l) => ({ parts: d.resumeLayout.parts, groups: (l as { groups: unknown }).groups }),
      },
      OnboardingAPI: { OnboardingState: () => d.onboarding },
      PipelineAPI: {
        ListApplications: () => d.applications,
        PipelineStats: () => d.stats,
        GetApplication: (id) => {
          const row = d.applications.find((a) => a.id === id);
          return row ? { row, description: 'Own the reporting for the supply chain team.', notes: row.notes } : null;
        },
        SetStage: () => ({ changed: [], skipped: [] }),
      },
      LettersAPI: {
        ReviewQueue: () => d.reviewQueue,
        LetterTemplate: () => d.letterTemplate,
        // Editing the template checks its lines as the user types (R72): none flagged.
        CheckLetterTemplate: () => [],
        LetterPrefs: () => d.letterPrefs,
        LetterFocus: () => d.letterFocus,
        LetterFile: (appId) => {
          const f = d.files.files.find((x) => x.appId === appId && x.kind === 'letter');
          return { documentId: Number(appId), path: f ? f.path : '', missing: !f };
        },
        GetDraft: () => ({
          rev: 1,
          salutation: 'Dear Hiring Team,',
          opening: 'I am applying for the analyst role.',
          body: ['A paragraph about the work.', 'A paragraph about the team.'],
          closing: 'I would welcome a conversation.',
          signOff: 'Sincerely,',
          tooLong: false,
        }),
      },
      AnswersAPI: { Bank: () => d.bank, List: () => d.answers },
      FollowupsAPI: {
        Due: () => d.due,
        GmailAccount: () => d.gmailAccount,
        // A fresh draft, answering the due item its kind and round answer (R84).
        Draft: (kind, appId, roundId) => ({
          kind,
          appId,
          roundId,
          to: '',
          subject: 'Following up on my application',
          body: 'Hello,\n\nI applied last week and wanted to follow up.\n\nBest regards,\nAlex Rivera',
          due:
            kind === 'applied_nudge' || kind === 'check_in'
              ? { kind, roundId: 0 }
              : kind === 'thank_you' && roundId !== 0
                ? { kind, roundId }
                : { kind: 'none', roundId: 0 },
          model: '',
          edited: false,
          problems: [],
          warnings: [],
        }),
        // Echoes the draft, its model included (R87).
        SaveDraft: (input) => ({ ...(input as Record<string, unknown>), edited: false, problems: [], warnings: [] }),
        // The same draft as the new kind; a nudge has no round.
        Switch: (input, kind) => ({
          ...(input as Record<string, unknown>),
          kind,
          roundId: kind === 'applied_nudge' ? 0 : (input as { roundId: number }).roundId,
          model: '', // a template has no model (R87)
          edited: false,
          problems: [],
          warnings: [],
        }),
        // Guide it (R87): the body's first line, a new one, then the rest, as a model wrote it.
        Guide: (input, direction) => {
          if (String(direction).trim().length > 80) throw new Error('A direction is at most 80 characters.');
          const draft = input as { body: string };
          const [first = '', ...rest] = draft.body.split('\n');
          return {
            ...(input as Record<string, unknown>),
            body: [first, 'Thanks again for your time.', ...rest].join('\n'),
            model: 'gemini-2.5-flash',
            edited: false,
            problems: [],
            warnings: [],
          };
        },
      },
      InterviewsAPI: {
        Lists: () => d.rounds,
        Questions: (appId) => ({ appId, questions: d.questions[Number(appId)] ?? [], hasDescription: true }),
      },
      FilesAPI: { ListFiles: () => d.files, PreviewFile: () => 'about:blank' },
    };
    const unhandled: string[] = [];
    const binding = (api: string): unknown =>
      new Proxy(
        {},
        {
          get: (_target, method) => {
            if (typeof method !== 'string') return undefined;
            return (...args: unknown[]) => {
              const handler = reads[api]?.[method];
              if (!handler) {
                unhandled.push(`${api}.${method}`);
                return Promise.reject(new Error(`fake backend: ${api}.${method} is not handled`));
              }
              return Promise.resolve(structuredClone(handler(...args)));
            };
          },
        },
      );
    const apis = [
      'App',
      'SettingsAPI',
      'ProfileAPI',
      'OnboardingAPI',
      'PipelineAPI',
      'LettersAPI',
      'AnswersAPI',
      'FollowupsAPI',
      'InterviewsAPI',
      'FilesAPI',
    ];
    // Runtime calls (events, clipboard, logging) all succeed and do nothing.
    const runtime = new Proxy(
      {},
      {
        get: (_target, name) => {
          if (typeof name !== 'string') return undefined;
          if (name.startsWith('EventsOn')) return () => () => undefined;
          return () => Promise.resolve(true);
        },
      },
    );
    const w = window as unknown as Record<string, unknown>;
    w['go'] = { main: Object.fromEntries(apis.map((api) => [api, binding(api)])) };
    w['runtime'] = runtime;
    w['__legajUnhandled'] = unhandled;
  }, data);
}

/** Fails the test if the app called a method the fake doesn't handle. */
export async function expectAllHandled(page: Page): Promise<void> {
  const unhandled = await page.evaluate(
    () => (window as unknown as { __legajUnhandled?: string[] }).__legajUnhandled ?? [],
  );
  expect(unhandled, 'backend calls the fake backend does not handle').toEqual([]);
}
