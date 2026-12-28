/**
 * The frontend's single doorway to Go. Every backend call goes through
 * `api`, so tests mock this one module. Types come from the Wails-generated
 * bindings (C13), minus the generated helper methods.
 */
import * as AnswersAPI from '../../wailsjs/go/main/AnswersAPI';
import * as App from '../../wailsjs/go/main/App';
import * as FilesAPI from '../../wailsjs/go/main/FilesAPI';
import * as FollowupsAPI from '../../wailsjs/go/main/FollowupsAPI';
import * as InterviewsAPI from '../../wailsjs/go/main/InterviewsAPI';
import * as LettersAPI from '../../wailsjs/go/main/LettersAPI';
import * as OnboardingAPI from '../../wailsjs/go/main/OnboardingAPI';
import * as PipelineAPI from '../../wailsjs/go/main/PipelineAPI';
import * as ProfileAPI from '../../wailsjs/go/main/ProfileAPI';
import * as SettingsAPI from '../../wailsjs/go/main/SettingsAPI';
import {
  ClipboardSetText,
  WindowSetDarkTheme,
  WindowSetLightTheme,
  WindowSetSystemDefaultTheme,
} from '../../wailsjs/runtime/runtime';
import {
  followups,
  interviews,
  letters,
  profile,
  type answers,
  type documents,
  type main,
  type onboarding,
  type pipeline,
  type resume,
  type savefolder,
  settings,
  type store,
  type update,
} from '../../wailsjs/go/models';

/** The data fields of a generated model class (deeply), without its helper methods. */
export type Plain<T> = T extends readonly (infer U)[]
  ? Plain<U>[]
  : T extends object
    ? { [K in keyof T as T[K] extends (...args: never[]) => unknown ? never : K]: Plain<T[K]> }
    : T;

export type StartupView = Plain<main.StartupView>;
export type BackupView = Plain<main.BackupView>;
export type Settings = Plain<settings.Settings>;
export type SettingsView = Plain<main.SettingsView>;
export type Materials = 'letter' | 'answers' | 'both';
export type Profile = Plain<profile.Profile>;
export type Experience = Plain<profile.Experience>;
export type Education = Plain<profile.Education>;
export type Project = Plain<profile.Project>;
export type Link = Plain<profile.Link>;
export type SkillGroup = Plain<profile.SkillGroup>;
export type Section = Plain<profile.Section>;
export type YearMonth = Plain<profile.YearMonth>;
export type OnboardingState = Plain<onboarding.State>;
export type KeyResult = Plain<onboarding.KeyResult>;
export type ResumeImport = Plain<main.ResumeImport>;
export type ResumeIssue = Plain<profile.Issue>;
/** A re-read merged by the user's choices, with the read's tags it left out (R92). */
export type Applied = Plain<main.Applied>;
export type ReRead = Plain<main.ReRead>;
export type SectionCompare = Plain<profile.SectionCompare>;
export type WritingReadiness = Plain<main.WritingReadiness>;
/** A re-read's choice for one section (R64); "both" only for lists. */
export type SectionChoice = 'now' | 'new' | 'both';
export type StepID = 'key' | 'folder' | 'resume' | 'profile' | 'letter' | 'clipper';
export type ApplicationRow = Plain<main.ApplicationRow>;
export type StageResult = Plain<pipeline.StageResult>;
export type DeleteResult = Plain<pipeline.DeleteResult>;
export type UndoResult = Plain<pipeline.UndoResult>;
export type StatsView = Plain<main.StatsView>;
export type ResumeFileView = Plain<main.ResumeFileView>;
/** A resume built from the saved profile (R104): where it was saved, and whether it became the current one. */
export type ResumeExport = Plain<resume.Exported>;
export type ResumeArrangement = Plain<resume.Arrangement>;
export type ResumePart = Plain<resume.Part>;
export type ResumeLayout = Plain<settings.ResumeLayout>;
export type ResumeGroup = Plain<settings.ResumeGroup>;
export type Draft = Plain<letters.Draft>;
export type DocumentVersion = Plain<documents.Version>;
export type DraftPart = 'opening' | 'body' | 'closing';
export type ReviewItem = Plain<main.ReviewItem>;
export type ReviewStatus = 'queued' | 'running' | 'draft' | 'failed';
export type GenerateResult = Plain<main.GenerateResult>;
export type ApproveAllResult = Plain<letters.ApproveAllResult>;
export type LetterTemplate = Plain<letters.Template>;
/** Where a letter template comes from (R71). */
export type TemplateSource = 'builtin' | 'own';
export type TemplateFlag = Plain<letters.TemplateFlag>;
export type TemplateDraft = Plain<letters.TemplateDraft>;
export type TemplateUpload = Plain<main.TemplateUpload>;
/** R83's letter-focus answers, as saved. */
export type LetterPrefs = Plain<letters.Prefs>;
/** R83's answers and R95's style: what Letter focus saves; the mode and the note are saved apart (R98). */
export type LetterFocusAnswers = Omit<LetterPrefs, 'mode' | 'note'>;
/** The answers with what Letter style offers: the roles newest first and the skills to pick from. */
export type LetterPrefsView = Plain<letters.PrefsView>;
/** A job's letter focus (R94): its kind, the words that matched, what it features and the tags to pick from. */
export type LetterFocusView = Plain<letters.FocusView>;
/** The job page's pick: auto matches the job; otherwise tag names the kind, and '' is Default. */
export type LetterFocusPick = Plain<letters.FocusPick>;
export type SaveFolder = Plain<savefolder.Folder>;
export type SaveFolderCheck = Plain<savefolder.Check>;
export type SaveFolderPick = Plain<main.SaveFolderPick>;
export type LetterFile = Plain<documents.LetterFile>;
export type LocateResult = Plain<main.LocateResult>;
export type LetterMove = Plain<documents.Migration>;
export type FileEntry = Plain<savefolder.File>;
export type FileListing = Plain<savefolder.Listing>;
export type CopyResult = Plain<main.CopyResult>;
export type ModelChoice = Plain<settings.ModelChoice>;
export type ModelsView = Plain<main.ModelsView>;
export type Answer = Plain<answers.Answer>;
export type Suggestion = Plain<answers.Suggestion>;
export type DueView = Plain<main.DueView>;
export type FollowupDraft = Plain<followups.DraftView>;
export type FollowupInput = Plain<followups.DraftInput>;
export type FollowupKind = 'applied_nudge' | 'thank_you' | 'check_in' | 'custom';
export type MailClient = 'gmail' | 'outlook' | 'outlook365' | 'mailto';
export type RoundView = Plain<main.RoundView>;
export type RoundLists = Plain<main.RoundLists>;
export type RoundInput = Plain<interviews.RoundInput>;
/** An application's questions to ask, and whether it has a description to write them from (R85). */
export type AppQuestions = Plain<interviews.AppQuestions>;
export type Interviewer = Plain<store.Interviewer>;
export type UpdateResult = Plain<update.Result>;
export type PasteInput = Plain<pipeline.PasteInput>;
export type PasteResult = Plain<pipeline.PasteResult>;
export type ApplicationDetail = Plain<main.ApplicationDetail>;
/** The job page's Details form (R51); `description` left out keeps it. */
export type JobEdit = Plain<pipeline.Edit>;
export type EditView = Plain<main.EditView>;
export type ClipStatus = Plain<main.ClipStatusView>;
export type Stage = 'lead' | 'ready' | 'applied' | 'interviewing' | 'offer' | 'rejected' | 'withdrawn' | 'ghosted';

export const api = {
  startup: (): Promise<StartupView> => App.Startup(),
  restoreBackup: (name: string): Promise<StartupView> => App.RestoreBackup(name),
  quit: (): Promise<void> => App.Quit(),
  version: (): Promise<string> => App.Version(),
  openURL: (link: string): Promise<void> => App.OpenURL(link),
  /** Notify-only release check (R40); no request when Settings turns it off. */
  checkForUpdate: (): Promise<UpdateResult> => App.CheckForUpdate(),
  /** Where the clipper listens, and whether the bookmarklet needs reinstalling (R18). */
  clipStatus: (): Promise<ClipStatus> => App.ClipStatus(),

  getSettings: (): Promise<SettingsView> => SettingsAPI.GetSettings(),
  saveSettings: (s: Settings): Promise<SettingsView> => SettingsAPI.SaveSettings(settings.Settings.createFrom(s)),
  /** The Gmail account drafts open in (R89), alone; returns it as stored, trimmed. */
  saveGmailAddress: (address: string): Promise<string> => SettingsAPI.SaveGmailAddress(address),
  saveApiKey: (key: string): Promise<void> => SettingsAPI.SaveAPIKey(key),
  removeApiKey: (): Promise<void> => SettingsAPI.RemoveAPIKey(),
  /** Models Gemini stopped offering that the user hasn't been told about (R68). */
  modelNotice: (): Promise<string[]> => SettingsAPI.ModelNotice(),
  dismissModelNotice: (): Promise<void> => SettingsAPI.DismissModelNotice(),
  /** The save folder, or Documents\LeGaJ while none is chosen (R54). */
  saveFolder: (): Promise<SaveFolder> => SettingsAPI.SaveFolder(),
  /** Opens the save folder in File Explorer (R80). */
  showSaveFolder: (): Promise<void> => SettingsAPI.ShowSaveFolder(),
  /** Settings › Models (R67): the models the key can use, and the order in use. */
  models: (): Promise<ModelsView> => SettingsAPI.Models(),
  /** Can LeGaJ save there, and does it sync to the cloud? Creates nothing. */
  checkSaveFolder: (path: string): Promise<SaveFolderCheck> => SettingsAPI.CheckSaveFolder(path),
  /** The folder dialog; the folder picked comes back checked. */
  pickSaveFolder: (): Promise<SaveFolderPick> => SettingsAPI.PickSaveFolder(),
  /** Makes the folder, moves LeGaJ's files there, copies the resume. */
  chooseSaveFolder: (path: string): Promise<SaveFolder> => SettingsAPI.ChooseSaveFolder(path),
  /** The latest move of the data folder's letters into the save folder: how many moved, and the ones that stayed (R56). */
  letterMove: (): Promise<LetterMove> => SettingsAPI.LetterMove(),

  /** The save folder's files, newest first, with each letter's job (R58). */
  listFiles: (): Promise<FileListing> => FilesAPI.ListFiles(),
  /** The URL path the preview pane loads a PDF, text or Markdown file from. */
  previewFile: (path: string): Promise<string> => FilesAPI.PreviewFile(path),
  openFile: (path: string): Promise<void> => FilesAPI.OpenFile(path),
  /** Opens the folder holding the file. */
  showInExplorer: (path: string): Promise<void> => FilesAPI.ShowInExplorer(path),
  /** Returns the new path; a letter or resume copy LeGaJ keeps stays known. */
  renameFile: (path: string, name: string): Promise<string> => FilesAPI.RenameFile(path, name),
  /** To the Recycle Bin; files.no_recycle_bin on a drive without one: ask, then deleteFilePermanently. */
  deleteFile: (path: string): Promise<void> => FilesAPI.DeleteFile(path),
  deleteFilePermanently: (path: string): Promise<void> => FilesAPI.DeleteFilePermanently(path),
  /** Asks for a folder and copies the file there, beside any file with the same name. */
  copyFileTo: (path: string): Promise<CopyResult> => FilesAPI.CopyFileTo(path),

  getProfile: (): Promise<Profile> => ProfileAPI.GetProfile(),
  saveProfile: (p: Profile): Promise<Profile> => ProfileAPI.SaveProfile(profile.Profile.createFrom(p)),
  currentResume: (): Promise<ResumeFileView> => ProfileAPI.CurrentResume(),
  uploadNewResume: (): Promise<ResumeImport> => ProfileAPI.UploadNewResume(),
  openCurrentResume: (): Promise<void> => ProfileAPI.OpenCurrentResume(),
  /** Builds a PDF from the saved profile into the save folder's Resumes (R104). */
  exportResume: (useAsCurrent: boolean): Promise<ResumeExport> => ProfileAPI.ExportResume(useAsCurrent),
  /** Arrange sections (R121): the sections the saved profile prints and the saved groups. */
  resumeLayout: (): Promise<ResumeArrangement> => ProfileAPI.ResumeLayout(),
  /** Saves Arrange sections' groups at once, with no profile Save (R121). */
  saveResumeLayout: (l: ResumeLayout): Promise<ResumeArrangement> => ProfileAPI.SaveResumeLayout(settings.ResumeLayout.createFrom(l)),
  /** Reads the current resume again and compares it with the saved profile (R64). Saves nothing. */
  reReadResume: (): Promise<ReRead> => ProfileAPI.ReReadResume(),
  /** Merges a re-read by section choice; returns the profile for review and the tags it left out (R92). Saves nothing. */
  applyReRead: (draft: Profile, choices: Record<string, SectionChoice>): Promise<Applied> =>
    ProfileAPI.ApplyReRead(profile.Profile.createFrom(draft), choices),
  /** Saves the reviewed profile and records read as the last read's baseline (R64). */
  saveReadProfile: (p: Profile, read: Profile): Promise<Profile> =>
    ProfileAPI.SaveReadProfile(profile.Profile.createFrom(p), profile.Profile.createFrom(read)),
  /** Whether the profile is enough to write a letter or answers from, and if not why (R66). */
  writingReady: (): Promise<WritingReadiness> => ProfileAPI.WritingReady(),

  onboardingState: (): Promise<OnboardingState> => OnboardingAPI.OnboardingState(),
  saveKeyAndTest: (key: string): Promise<KeyResult> => OnboardingAPI.SaveKey(key),
  uploadResume: (): Promise<ResumeImport> => OnboardingAPI.UploadResume(),
  parseResume: (fileId: number): Promise<ResumeImport> => OnboardingAPI.ParseResume(fileId),
  finishOnboarding: (): Promise<void> => OnboardingAPI.FinishOnboarding(),
  /** Completes the setup's resume step without a read (R65). */
  fillInByHand: (): Promise<void> => OnboardingAPI.FillInByHand(),

  listApplications: (): Promise<ApplicationRow[]> => PipelineAPI.ListApplications(),
  setStage: (ids: number[], stage: string): Promise<StageResult> => PipelineAPI.SetStage(ids, stage),
  deleteApplications: (ids: number[]): Promise<DeleteResult> => PipelineAPI.DeleteApplications(ids),
  undoDelete: (undoId: string): Promise<UndoResult> => PipelineAPI.UndoDelete(undoId),
  pipelineStats: (): Promise<StatsView> => PipelineAPI.PipelineStats(),
  pasteJob: (input: PasteInput): Promise<PasteResult> => PipelineAPI.PasteJob(input),
  getApplication: (id: number): Promise<ApplicationDetail> => PipelineAPI.GetApplication(id),
  updateApplication: (id: number, edit: JobEdit): Promise<EditView> => PipelineAPI.UpdateApplication(id, edit),
  openPosting: (id: number): Promise<void> => PipelineAPI.OpenPosting(id),
  openResume: (id: number): Promise<void> => PipelineAPI.OpenResume(id),

  getDraft: (appId: number): Promise<Draft> => LettersAPI.GetDraft(appId),
  saveDraft: (appId: number, d: Draft): Promise<Draft> => LettersAPI.SaveDraft(appId, letters.Draft.createFrom(d)),
  regenerateParagraph: (appId: number, part: DraftPart, index: number): Promise<Draft> =>
    LettersAPI.RegenerateParagraph(appId, part, index),
  approveLetter: (appId: number): Promise<DocumentVersion> => LettersAPI.ApproveLetter(appId),
  /** Opens the newest approved letter (PDF) in the default viewer. */
  openLetter: (appId: number): Promise<void> => LettersAPI.OpenLetter(appId),
  /** Opens the folder holding an application's letters, to attach one on a job site. */
  showLetterFolder: (appId: number): Promise<void> => LettersAPI.ShowLetterFolder(appId),
  /** The newest letter's file, and whether it's still where LeGaJ saved it (R55). */
  letterFile: (appId: number): Promise<LetterFile> => LettersAPI.LetterFile(appId),
  /** Locate…: points a moved or renamed letter at the PDF the user picks in the save folder. */
  locateLetter: (appId: number): Promise<LocateResult> => LettersAPI.LocateLetter(appId),
  /** Make it again: writes the approved letter afresh under its name. */
  remakeLetter: (appId: number): Promise<LetterFile> => LettersAPI.RemakeLetter(appId),
  generateLetters: (appIds: number[]): Promise<GenerateResult> => LettersAPI.Generate(appIds),
  approveAll: (appIds: number[]): Promise<ApproveAllResult> => LettersAPI.ApproveAll(appIds),
  reviewQueue: (): Promise<ReviewItem[]> => LettersAPI.ReviewQueue(),
  dismissJob: (appId: number): Promise<void> => LettersAPI.Dismiss(appId),
  /** A redraft for review of an approved letter (R99): never approved straight away. */
  redraftLetter: (appId: number): Promise<GenerateResult> => LettersAPI.Redraft(appId),
  /** The template letters follow: the saved one, or the built-in one (R71). */
  letterTemplate: (): Promise<LetterTemplate> => LettersAPI.LetterTemplate(),
  /** LeGaJ's built-in template; no AI call. */
  builtInLetterTemplate: (): Promise<LetterTemplate> => LettersAPI.BuiltInLetterTemplate(),
  /** The lines of a template that break the letter rules (R72). */
  checkLetterTemplate: (text: string): Promise<TemplateFlag[]> => LettersAPI.CheckLetterTemplate(text),
  /** Turns a pasted letter into a template for review. Saves nothing. */
  templateFromLetterText: (text: string): Promise<TemplateDraft> => LettersAPI.TemplateFromLetterText(text),
  /** Opens the file dialog and turns the chosen letter into a template. Saves nothing. */
  templateFromLetterFile: (): Promise<TemplateUpload> => LettersAPI.TemplateFromLetterFile(),
  /** Saves the template; refused while it has flagged lines. */
  saveLetterTemplate: (t: LetterTemplate): Promise<LetterTemplate> =>
    LettersAPI.SaveLetterTemplate(letters.Template.createFrom(t)),
  /** R83's answers, apart from the template. */
  letterPrefs: (): Promise<LetterPrefsView> => LettersAPI.LetterPrefs(),
  /** Saves the answers; they apply to the next draft. */
  saveLetterPrefs: (p: LetterFocusAnswers): Promise<LetterPrefsView> =>
    LettersAPI.SaveLetterPrefs(letters.Prefs.createFrom(p)),
  /** The template mode and note (R98), saved apart from the focus answers. */
  saveLetterMode: (mode: string, note: string): Promise<LetterPrefsView> => LettersAPI.SaveLetterMode(mode, note),
  /** A job's letter focus (R94). */
  letterFocus: (appId: number): Promise<LetterFocusView> => LettersAPI.LetterFocus(appId),
  /** Saves the job page's pick; it wins over matching. */
  setLetterFocus: (appId: number, pick: LetterFocusPick): Promise<LetterFocusView> =>
    LettersAPI.SetLetterFocus(appId, letters.FocusPick.createFrom(pick)),
  setMaterials: (id: number, materials: Materials): Promise<ApplicationRow> => PipelineAPI.SetMaterials(id, materials),

  generateAnswer: (appId: number, question: string): Promise<Answer> => AnswersAPI.Generate(appId, question),
  /** Rewrites a draft answer as the instruction asks (R97); the instruction isn't saved. */
  redoAnswer: (id: number, current: string, instruction: string): Promise<Answer> =>
    AnswersAPI.Redo(id, current, instruction),
  listAnswers: (appId: number): Promise<Answer[]> => AnswersAPI.List(appId),
  approveAnswer: (id: number, text: string): Promise<Answer> => AnswersAPI.Approve(id, text),
  deleteAnswer: (id: number): Promise<void> => AnswersAPI.Delete(id),
  answerBank: (): Promise<Answer[]> => AnswersAPI.Bank(),
  suggestAnswers: (question: string): Promise<Suggestion[]> => AnswersAPI.Suggest(question),
  removeFromBank: (id: number): Promise<void> => AnswersAPI.RemoveFromBank(id),

  followupsDue: (): Promise<DueView[]> => FollowupsAPI.Due(),
  followupDraft: (kind: FollowupKind, appId: number, roundId: number): Promise<FollowupDraft> =>
    FollowupsAPI.Draft(kind, appId, roundId),
  saveFollowupDraft: (d: FollowupInput): Promise<FollowupDraft> =>
    FollowupsAPI.SaveDraft(followups.DraftInput.createFrom(d)),
  /**
   * Changes a draft's kind (R84): the kind's template, keeping the recipient,
   * the round (a nudge has none) and the due item it answers. It replaces the
   * subject and body, so ask before switching an edited draft.
   */
  switchFollowup: (d: FollowupInput, kind: FollowupKind): Promise<FollowupDraft> =>
    FollowupsAPI.Switch(followups.DraftInput.createFrom(d), kind),
  /**
   * Has Gemini rewrite the draft as shown the way `direction` asks (R87,
   * "Guide it"), sending only its kind, the job's company and role, the
   * subject, the body and the direction. The rewrite is stored with its
   * model; on any failure the stored draft is unchanged.
   */
  guideFollowup: (d: FollowupInput, direction: string): Promise<FollowupDraft> =>
    FollowupsAPI.Guide(followups.DraftInput.createFrom(d), direction),
  /** Opens a compose window in the user's mail client; nothing is sent from LeGaJ (D10). */
  openCompose: (d: FollowupInput, client: MailClient): Promise<void> =>
    FollowupsAPI.OpenCompose(followups.DraftInput.createFrom(d), client),
  logFollowup: (d: FollowupInput, status: 'sent' | 'skipped'): Promise<void> =>
    FollowupsAPI.Log(followups.DraftInput.createFrom(d), status),
  /** The Gmail account a draft opens in, as its link names it (R89, R107); "" for none. */
  gmailAccount: (): Promise<string> => FollowupsAPI.GmailAccount(),

  interviewLists: (): Promise<RoundLists> => InterviewsAPI.Lists(),
  addRound: (r: RoundInput): Promise<RoundView> => InterviewsAPI.Add(interviews.RoundInput.createFrom(r)),
  updateRound: (id: number, r: RoundInput): Promise<RoundView> =>
    InterviewsAPI.Update(id, interviews.RoundInput.createFrom(r)),
  deleteRound: (id: number): Promise<void> => InterviewsAPI.Delete(id),
  /** Writes the round's .ics file and opens it in the default calendar app (R31). */
  addToCalendar: (id: number): Promise<void> => InterviewsAPI.AddToCalendar(id),
  /** The application's questions to ask (R85); the list is [] when there are none. */
  questions: (appId: number): Promise<AppQuestions> => InterviewsAPI.Questions(appId),
  /** Suggests 8–12 questions for the application, replacing its list; a round (0 = none) adds its type (R85). */
  suggestQuestions: (appId: number, roundId = 0): Promise<AppQuestions> =>
    InterviewsAPI.SuggestQuestions(appId, roundId),

  /** The window's title bar follows Settings › Appearance (R76). */
  setWindowTheme: (appearance: 'system' | 'light' | 'dark'): void => {
    if (appearance === 'dark') WindowSetDarkTheme();
    else if (appearance === 'light') WindowSetLightTheme();
    else WindowSetSystemDefaultTheme();
  },

  /** Puts text on the system clipboard through the Wails runtime. */
  copyText: async (text: string): Promise<void> => {
    if (!(await ClipboardSetText(text))) throw new Error('LeGaJ couldn’t copy to the clipboard.');
  },
};
