<script lang="ts">
  /**
   * The Help tab (R75): a short guide in sections that open and close. The
   * facts it shares with README.md and PRIVACY.md (folders, Gemini's data
   * use, the model listing) are kept in step by TestR75_DocsAgree.
   */
  import { api } from '../lib/api';
  import { AI_DISCLAIMER } from '../lib/disclaimer';
  import { openSettings } from '../lib/stores/settingsIntent';

  const REPO = 'https://github.com/bot-bbio/legaj';
  const LICENSE_URL = `${REPO}/blob/master/LICENSE`;
  const PRIVACY_URL = `${REPO}/blob/master/PRIVACY.md`;
  const GITHUB_URL = 'https://github.com/bot-bbio';
  const LINKEDIN_URL = 'https://linkedin.com/in/alvvays';

  const open = (url: string): void => void api.openURL(url);
</script>

<h1>Help</h1>

<div class="guide">
  <details open>
    <summary>Getting started</summary>
    <p>Run setup once (Home › Run setup again brings it back): your Gemini key, a save folder, your resume, your profile, your letter style and the clipper.</p>
    <p>Then apply in batches:</p>
    <ol>
      <li>Clip the postings you like as you browse. Each lands in Pipeline as a Lead.</li>
      <li>In Pipeline, select the jobs to apply to and choose Generate letters: LeGaJ drafts a letter for each, two at a time.</li>
      <li>Open each job. Read its letter on the Letter section, change what you want, and choose Approve letter: LeGaJ saves the PDF.</li>
      <li>Apply on the employer’s site with that PDF and your resume, then mark the job Applied.</li>
      <li>Interviews › Follow-ups tells you when to follow up; add each interview round as it’s booked.</li>
    </ol>
  </details>

  <details>
    <summary>The clipper</summary>
    <p>
      The clipper is a bookmark. On a job posting, click it and LeGaJ saves the job, with its description, to your Pipeline.
      LeGaJ has to be running. On a site LeGaJ doesn’t know, select the job description first.
    </p>
    <p>
      If it stops working, reinstall it from
      <button type="button" class="link" onclick={() => openSettings('clipper')}>Settings › Browser clipper</button>.
    </p>
  </details>

  <details>
    <summary>Your files</summary>
    <p>
      LeGaJ saves each letter you approve as a PDF in your save folder’s Cover Letters folder, named after the company and
      role, and keeps a copy of your resume in Resumes. When you upload a new resume, the old copy moves to Old Docs with
      the date. LeGaJ never writes over a file there, and your own files there are never touched.
    </p>
    <p>The Files tab lists the save folder: preview, open, rename, copy or delete a file, or open its job.</p>
  </details>

  <details>
    <summary>Troubleshooting and file locations</summary>
    <ul>
      <li>LeGaJ keeps its data in <code>%LOCALAPPDATA%\LeGaJ</code>: the database, your resume files, calendar files, daily backups and a log with your key, email addresses and phone numbers removed.</li>
      <li>Your Gemini key is in Windows Credential Manager, not in that folder.</li>
      <li>Gemini says the key is wrong: replace it in Settings › Logistics › API key.</li>
      <li>A letter’s PDF is missing: the job’s Files section can find it or make it again.</li>
      <li>The clipper does nothing: check LeGaJ is running, then reinstall the bookmark from Settings.</li>
    </ul>
  </details>

  <details>
    <summary>Privacy and security</summary>
    <p>
      Everything you put into LeGaJ stays on your computer. There is no LeGaJ server, account or tracking. LeGaJ never
      sends an email or submits an application for you.
    </p>
    <p>
      When you use an AI feature, LeGaJ sends that one job’s description and your profile, without your email, phone,
      location or links, to Google’s Gemini with your own key. Once a day it also asks Gemini which models your key can
      use; that request carries only the key.
    </p>
    <ul>
      <li>Free tier: Google may use what you send to improve its products, and human reviewers may read it.</li>
      <li>Paid tier: Google says it doesn’t use it to improve its products.</li>
    </ul>
    <p><button type="button" class="link" onclick={() => open(PRIVACY_URL)}>Read the full privacy notice</button></p>
  </details>

  <details>
    <summary>AI disclaimer</summary>
    {#each AI_DISCLAIMER as line, i (i)}
      <p>{line}</p>
    {/each}
  </details>

  <details>
    <summary>License</summary>
    <p>
      LeGaJ is free and open source under the MIT License.
      <button type="button" class="link" onclick={() => open(LICENSE_URL)}>Read the license</button>
    </p>
  </details>

  <details>
    <summary>Credits</summary>
    <p>
      Made by <button type="button" class="link" onclick={() => open(LINKEDIN_URL)}>Roberto Montero</button>, on GitHub as
      <button type="button" class="link" onclick={() => open(GITHUB_URL)}>bot-bbio</button>.
    </p>
  </details>
</div>

<style>
  .guide {
    display: grid;
    gap: 0.5rem;
    max-width: 52rem;
  }
  details {
    padding: 0.6rem 1rem;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
  }
  summary {
    font-weight: 600;
    cursor: pointer;
  }
  details p,
  details ul,
  details ol {
    margin: 0.5rem 0 0;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    text-decoration: underline;
    cursor: pointer;
    font: inherit;
  }
</style>
