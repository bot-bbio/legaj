# LeGaJ: Let's Get a Job

A free Windows desktop app that keeps a job hunt in one place: every posting you're considering, a tailored cover letter for each, answers to application-form questions, follow-up reminders, and your interviews. Everything is stored on your computer; the AI parts use your own free Google Gemini key.

## Mission

Applying for jobs is repetitive work spread across browser tabs, documents and calendars. LeGaJ takes the busywork out of it without taking you out of it:

- **One pipeline.** Each job moves from Lead to Ready, Applied, Interviewing and Offer (or Rejected, Withdrawn or Ghosted), and the app knows what each one still needs. You can move a job to any stage at any time.
- **Grounded writing.** Cover letters and form answers are drafted only from your own profile and that job's description: no invented experience, no placeholders. You review and approve every word.
- **You stay in charge.** LeGaJ never applies, sends email or installs anything on its own. It drafts and reminds; you decide and send.
- **Private by default.** No LeGaJ server, no account, no tracking. See [PRIVACY.md](PRIVACY.md).

## Setup

### Install

Download the installer from the [Releases page](https://github.com/bot-bbio/legaj/releases) and follow [INSTALL.md](INSTALL.md). It installs for your Windows account only, with no administrator password.

On first launch a short setup walks you through:

1. A **Gemini API key**, free from [Google AI Studio](https://aistudio.google.com/apikey). LeGaJ tests it and stores it in Windows Credential Manager.
2. A **save folder** for your documents, with `Cover Letters`, `Resumes` and `Old Docs` inside: `Documents\LeGaJ`, or a `LeGaJ` folder in a folder you pick (a folder named LeGaJ, or one that already holds those three, is used as it is).
3. Your **resume** (PDF, Word, plain text or Markdown). Gemini reads it into a profile draft, or you fill in your profile by hand. No resume? Build one from your profile: fill it in, then **Export as PDF** on the next step.
4. A quick **review of that profile**. Everything LeGaJ writes for you is based on it, so it's worth getting right.
5. Your **letter style**: a template made from a cover letter you wrote, or LeGaJ's built-in one.
6. The **clipper**, a bookmark that saves job postings to LeGaJ.

Any step can be skipped and finished later from the setup checklist on Home. **Run setup again** (Home or Settings) goes through it all again.

### Build from source

You need Windows, Go 1.26+, Node.js 24+, a MinGW-w64 `gcc` on `PATH` (for the race detector) and the Wails CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`). Inno Setup 6 is optional (to build the installer).

```powershell
powershell -NoProfile -File scripts/verify.ps1   # every check and test, then build/bin/legaj.exe
wails dev                                        # live development
```

`go test` refuses to run unless `LEGAJ_HOME` points to a scratch folder, so tests can never touch your real data; `verify.ps1` sets it for you.

## Usage

LeGaJ has seven tabs: **Home**, **Pipeline**, **Interviews**, **Files**, **Profile**, **Settings** and **Help**.

**Home** shows how many jobs are at each stage, what needs you today (letters waiting for review, follow-ups due, your next interview) and the jobs you added last.

### Add jobs

The quickest way is the **clipper**, a bookmark you install during setup (or from **Settings**). On a job posting, click the bookmark: the small window that opens saves the job and closes itself. LeGaJ has to be running for the clipper to work. On a site LeGaJ doesn't know, select the job description first.

A page that doesn't let LeGaJ read it, or a job you only have as text, goes in through **Paste job** in **Pipeline**, with the posting's link and description. Either way the same posting is never added twice: links are compared after removing tracking parameters.

### Pipeline and job pages

**Pipeline** is a table of every job, filtered by the stage chips above it. Each row's button does what that job needs next, such as **Generate letter**, **Review** or **Follow up**. Click a row to open its **job page**, with **Details**, **Letter**, **Answers**, **Interviews** and **Files**.

Select several rows to move them to any stage, **Generate letters**, **Approve all**, open their postings or delete them (with **Undo**).

### Cover letters

1. Choose each job's **materials**: a letter, form answers, or both.
2. Click **Generate letter** on a row (or select several rows and use **Generate letters**). Letters are drafted in the background, two at a time, in your **letter style**. Each letter features the entries that fit its job: when the job's title and description name one of your **tags** (such as "Research"), the jobs, projects and research tagged with it, newest first; otherwise the roles you emphasize in **Letter style** (your current role until you choose). The job page's **Letter** shows the focus and the words that matched; pick another tag, or Default, to change it for that job. A **narrative style** shapes the middle of each letter: **Depth** (the default) tells the featured role in depth, **Growth story** goes from an earlier role to what it led to, and **Skills bridge** shows each key skill in a different role. A letter the style can't apply to (one featured entry, or no key skills) uses Depth. With your own template, **Loose** (the default) follows its tone, style and structure in new words, **Strict** keeps its sentences and changes only the placeholders and the lines about the job and your achievements, and an optional **note** of up to 200 characters (such as "Shorter") applies to every letter.
3. On the job page's **Letter**, edit any of the letter's four paragraphs or regenerate a single one, then **Approve letter**. Under the **Waiting for review** chip, **Approve & next** opens the next draft.
4. Each approval saves a one-page PDF in your save folder's `Cover Letters`, named after the company and role. Once its chosen materials are approved, a Lead moves to Ready on its own.

**Skip review** is on from the start (switch it in Settings or in the bulk bar): generated letters go straight to PDF, a row's **Generate letter** stays on Pipeline and the row then offers **Letter saved · Open**. Look over the first few on their job pages to make sure you like them. A letter that doesn't fit on one page stays as a draft to review, and one that couldn't be drafted waits under **Waiting for review** with the reason and **Generate again**. **Redraft for review** on an approved letter's job page always makes a draft to edit; approving it saves the next version. With Skip review off, every letter waits for review as in steps 3 and 4.

### Form answers

On the job page's **Answers**, draft an answer to any application question ("Why this company?" if you leave it empty). It leads with the experience the job's letter focus features. Type what to change and press **Redo with this** to rewrite it, as often as you like; **Undo** puts back the text from before the last redo. If you've answered a similar question before, your answer bank suggests that answer first. Copy, edit and approve; approved answers are saved in the **Answer bank** in **Profile**.

### Interviews and follow-ups

**Interviews** lists your rounds under **Upcoming** and **Past**. Add each round with its date, time zone, type, link, interviewers and notes; the first round moves the job to Interviewing. **Add to calendar** opens the round in your calendar app.

**Suggest questions** drafts 8 to 12 questions to ask that the job description doesn't already answer. It's on each job page's **Interviews**, at any stage and with or without rounds (pick one of the job's rounds to fit the questions to its type), and on each round in **Interviews**; a job keeps one list, so its rounds all show the same questions.

Its **Follow-ups** list shows what's due: a nudge a week after you apply (the delay is in Settings) and a thank-you note after each interview. A check-in falls due, once per quiet spell, when a job in Interviewing has gone that long since its last interview (or its move to Interviewing) with no interview booked. Drafts are filled in from the application. LeGaJ opens them in Gmail, Outlook or your mail app; you press Send there, then tell LeGaJ whether you sent it. With Gmail, you can name the account drafts open in; otherwise LeGaJ uses your profile email when it's a Gmail address. The open button names the account, since Gmail's compose window doesn't show it. Each job page shows that job's rounds and follow-ups too. Any kind (a nudge, a thank-you, a check-in or your own) can be started from a job's page or Interviews › Follow-ups, with or without one of its interviews, and a draft can be switched to another kind. Guide it rewrites a draft with Gemini from your chosen direction, sending only the draft, its kind and the job's company and role.

### Files

**Files** lists the documents in your save folder: `Cover Letters`, `Resumes` and `Old Docs`. Double-click the folder's path to open it in Explorer, or move to another with **Change folder…**. Filter by folder, search by name and sort; select a file to preview it, open it, show it in Explorer, rename it, copy it elsewhere or delete it to the Recycle Bin. A job page's **Files** lists that job's documents, and finds a letter that was moved or makes it again.

### Profile

Your **profile** is what every letter and answer is written from: about you (with your links), experience, education, projects, research, skills and any extra sections. Jobs, projects and research carry up to four **tags** across the profile, kinds of job such as "Sales" or "Research": the resume read suggests them for your jobs, and you add or remove them on any entry. **Re-read my resume** reads your resume again and compares it with your profile section by section, so you choose what changes. **Export resume (PDF)** lays out your saved profile as a one-page resume, with no AI and no links, in the save folder's `Resumes`; a profile too long for one page isn't saved, and you're told about how many lines to cut. **Arrange sections**, beside it, puts any section under another one's heading (your research under Education, say) to save space; each choice is saved at once. It's set in Windows' own Times New Roman, or in Tinos, its lookalike, when Windows lacks it. The export becomes your current resume when you have none, or when you tick **Use as my current resume**. Your **Letter style** (a template made from a letter you wrote, or LeGaJ's built-in one, plus how many roles a letter mentions, which to emphasize, up to five key skills that connect them and the narrative style; for your own template, also its mode and note) and the **Answer bank** are here too.

### Settings and Help

**Settings** holds your Gemini key; the **Models** LeGaJ uses (Automatic, or your own order with each model on or off); your save folder; default materials; follow-up timing; **Skip review**; the update check; the browser clipper; and **Run setup again**.

**Help** has a topic each for getting started, what the stages mean, the clipper, your files, fixing problems (and where LeGaJ keeps its data), privacy and AI, and the version, license and credits.

## Architecture

LeGaJ is a single Windows executable built with [Wails](https://wails.io) v2: a Go backend and a Svelte 5 + TypeScript frontend rendered by Microsoft Edge WebView2.

```
frontend/            Svelte 5 + strict TypeScript UI
  src/lib/api.ts       the only door to Go (generated, typed bindings)
  src/lib/stores/      entity stores: load on use, refetch on Go's change events
  src/style.css        the brand theme: colour tokens (Daylight; Night kept for 3.1), Manrope headings
main.go, *_api.go    the bound API objects (one per screen); errors are user-safe
internal/
  core/              boots everything and wires the services
  onboarding/ settings/  the setup steps and when each is done; the settings, validated
  store/             SQLite (pure Go), migrations, daily backups, integrity checks
  pipeline/          applications, the stage state machine, undoable deletes
  profile/ resume/   the profile; resumes kept unchanged and read field by field, a bad field left blank and listed; a resume PDF built from the profile
  letters/ answers/  grounded drafting in your letter style, with validation and one retry
  jobs/              background generation: 2 at a time, rate-limit backoff
  pdf/ documents/    one-page cover-letter PDFs, "<Company> - <Role>.pdf" in Cover Letters; the resume layout
  followups/         templates, due rules (local calendar days), compose links
  interviews/        rounds, .ics export, questions to ask
  ai/gemini/         the Gemini client (structured JSON output, schema-checked)
  ai/catalog/        the models the key can use, listed daily and cached, and which to try first
  ai/ (chain)        the next model when one runs out of quota or is retired
  secrets/ logx/     Credential Manager storage; logs with secrets redacted
  savefolder/        the folder your documents are saved to, and moving it
  files/             list, preview, rename, Recycle Bin delete and copy, only inside the save folder
  opener/ proc/      the only ways to open links/files or start processes
```

Some rules the code keeps:

- **The database is the single source of truth.** Every write runs in a transaction on a single writer connection and is announced after it commits; the UI never keeps its own copy of the data.
- **Rows are addressed by stable IDs**, never by position or by company name, and bulk actions act on exactly the selected IDs.
- **Untrusted text stays data.** Job descriptions and resume text go to Gemini inside marked blocks the text can't forge, and every AI answer is checked against a JSON schema and LeGaJ's own rules before it's used.
- **Nothing runs a shell.** Links and files open through one validated opener (web and mail links only, files only inside your save folder or LeGaJ's data folder, checked after links and junctions are resolved). No file is ever written over: a taken name gets a counter.

Data lives in `%LOCALAPPDATA%\LeGaJ`, your documents in the save folder you choose (`Documents\LeGaJ` by default); the Gemini key lives in Windows Credential Manager. Details are in [PRIVACY.md](PRIVACY.md).

## AI disclaimer

AI and the Internet are inherently dangerous. Any tool that inputs unverified information from the web is vulnerable to prompt injection. Use at your own risk.

Read every letter and answer before you send it. LeGaJ never sends or submits anything for you.

## License and credit

LeGaJ is released under the [MIT License](LICENSE).

It bundles two fonts under the [SIL Open Font License 1.1](https://openfontlicense.org): Manrope for the wordmark and headings, and Tinos for the PDFs of letters and resumes (a resume uses Windows' own Times New Roman when it's installed; LeGaJ doesn't ship it). Their licences sit beside them (`frontend/src/assets/fonts/OFL.txt`, `internal/pdf/fonts/OFL.txt`) and are installed in LeGaJ's `licenses` folder.

Made by Roberto Montero ([LinkedIn](https://linkedin.com/in/alvvays)).
