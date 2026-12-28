# LeGaJ privacy notice

LeGaJ runs on your computer. There is no LeGaJ server and no account, and LeGaJ collects no analytics or telemetry. This notice lists everything the app stores and every way data leaves your computer.

## What stays on your computer

Everything you put into LeGaJ is stored in your Windows user profile, in `%LOCALAPPDATA%\LeGaJ`:

| Item | Where |
| --- | --- |
| Your profile, applications, job descriptions, letter drafts, form answers, interview rounds, follow-ups and settings | `legaj.db` (a SQLite database) |
| Resume files you upload | `resumes\` |
| Approved cover letters (PDF) | `documents\` |
| Calendar files for interviews | `exports\` |
| Daily database backups (the last 7, plus copies taken before upgrades) | `backups\` |
| A log of errors and events, with your key, email addresses and phone numbers removed | `logs\` |

**Your save folder.** Once you choose a folder for your documents (`Documents\LeGaJ`, or a `LeGaJ` folder in a folder you pick), LeGaJ makes `Cover Letters`, `Resumes` and `Old Docs` in it and puts a copy of your current resume in `Resumes`. Approved letters go to `Cover Letters`, named after the company and role; when you upload a new resume, the old copy moves to `Old Docs` with the date. LeGaJ never writes over a file there: a name already taken gets a counter. Nothing is saved there before you choose. When you do, the letters LeGaJ saved until then (V2's too) move there: each is copied, checked against the original, and only then removed from LeGaJ's data folder; one that's open in another program stays where it is and moves the next time LeGaJ starts. If the folder syncs to OneDrive or Google Drive, LeGaJ tells you before you confirm, because what LeGaJ saves there is then uploaded by that service.

Your **Gemini API key** is not in that folder. It's stored in **Windows Credential Manager** (entry `LeGaJ:gemini-api-key`), encrypted with your Windows login. LeGaJ only ever shows its last four characters.

The app's window is drawn by Microsoft Edge WebView2, which keeps its own small browser profile in `%APPDATA%\legaj.exe` (for example, which mail client you chose for follow-ups). WebView2 also keeps a copy of some text you type into LeGaJ's forms, such as the email and phone number in your profile, in its autofill store in that folder. LeGaJ can't turn that off and never sends it anywhere. Your API key is never kept there.

## What leaves your computer

### Google Gemini (when you use an AI feature, or a clip is missing details)

When you parse a resume, generate a cover letter, regenerate a paragraph, draft or redo a form answer or ask for interview questions, LeGaJ sends a request straight from your computer to Google's Gemini API with your own key. A request contains:

- the job description of **that one application** (never other applications);
- your profile: name, headline, target role, summary, experience, education, projects, research, skills and extra sections. Your **email, phone number, location and links are left out**;
- for a cover letter, the template of your letter style and the letter's focus: the roles, projects or research it features (title and employer, or name), how many roles to mention and your key skills, and the note you set for your own template. The tags that choose them stay on your computer;
- for regenerating a paragraph, the template and the letter as it stands, with the letter's focus and your note, as for a cover letter;
- for a form answer, the question and the job's focus, as for a cover letter; to redo an answer, also the answer as it stands and your instruction, which LeGaJ doesn't save;
- for resume parsing, the resume file you chose.

**Guide it, for a follow-up email.** Follow-up drafts start from LeGaJ's own templates, which need no key and send nothing. When you ask Gemini to rewrite one (a premade direction, or one you type), the request contains only the follow-up's kind, the company and role, the draft's subject and body as they are on screen, and your direction. No profile, job description, notes or contact details go with it beyond what you typed into the draft itself, such as your name under the sign-off. The recipient's address is never sent.

**Your own cover letter, to set your letter style.** When you give LeGaJ a letter you wrote (pasted or uploaded), it is sent to Gemini once, to turn it into a template. The letter itself is never saved, on disk or in the database: only the template you review and save is kept, after LeGaJ has replaced your name, email and phone number in it with placeholders. Choosing LeGaJ's built-in template sends nothing.

**Clipping a job can also reach Gemini, without a further click.** The clipper hands the page only to LeGaJ on your computer. But if you have a key saved and LeGaJ can't find a clip's company or role, it then asks Gemini for them. That request contains the page's title and up to 20 KB of the description LeGaJ saved, with your email and phone number removed. LeGaJ adds nothing from your profile, but on a page it doesn't recognise, the description can be all the text it could read there, which can include your name, if the page shows it, and other people's names. To limit what's saved and sent, select the job description before you click the clipper.

**Once a day, LeGaJ also asks Gemini which models your key can use**, so it can pick one: LeGaJ's default model when your key lists it, otherwise the newest. That request carries your key and nothing else: no profile, resume or job text. LeGaJ keeps the list in its database for a day.

How Google may use that data depends on your Gemini plan:

- **Free tier (unpaid):** Google's terms allow it to use your prompts and responses to improve its products, and human reviewers may read them. Don't put anything in your profile or resume that you wouldn't want reviewed.
- **Paid tier (billing enabled on your Google Cloud project):** Google's terms say prompts and responses aren't used to improve its products. They are kept for a limited time to detect abuse.

These terms are Google's, not LeGaJ's, and they can change. Read the current [Gemini API terms](https://ai.google.dev/gemini-api/terms) before you choose.

### GitHub (the update check)

When the **update check** is on (Settings, on by default), LeGaJ asks GitHub once per launch whether a newer release exists: one request to `api.github.com` for this project's latest release. GitHub sees your IP address and the LeGaJ version, as with any web request. LeGaJ never downloads or installs updates itself; **Download** opens the release page in your browser. Turn the check off in Settings and no request is made.

### Your mail client and calendar

LeGaJ never sends email. For a follow-up it opens a draft in Gmail, Outlook or your mail app, and you press Send there. With Gmail, the link names the account the draft opens in: the **Gmail address** you enter under Send with, or else your profile email when it's a Gmail address. The Gmail address is stored in LeGaJ's database on this computer and goes into the Gmail link you open. **Add to calendar** writes an `.ics` file and opens it in your calendar app. Links you click (job postings, meeting links) open in your browser.

## AI disclaimer

AI and the Internet are inherently dangerous. Any tool that inputs unverified information from the web is vulnerable to prompt injection. Use at your own risk.

Read every letter and answer before you send it. LeGaJ never sends or submits anything for you.

## Removing your data

- Delete an application in Pipeline and, after the 10-second undo window, it is removed with its letters, interview rounds and their calendar files, follow-ups and draft answers. Letter PDFs in your save folder go to the Recycle Bin, so you can restore them; a letter you located yourself, or changed after LeGaJ saved it, is never deleted, and on a drive without a Recycle Bin (a network or USB drive, Google Drive) LeGaJ leaves its letters there. Answers you approved stay in your answer bank until you remove them there.
- **Remove** in Settings deletes the Gemini key from Credential Manager.
- When you uninstall, LeGaJ asks **"Keep your applications and documents?"**. **No** deletes LeGaJ's own files in `%LOCALAPPDATA%\LeGaJ` (a file LeGaJ didn't make stays), the WebView2 profile and the saved key. Your save folder is never deleted.
