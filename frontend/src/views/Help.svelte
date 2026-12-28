<script lang="ts">
  /**
   * The Help tab (R75, R114): topics along the top, one at a time. The facts
   * it shares with README.md and PRIVACY.md (folders, Gemini's data use, the
   * model listing) are kept in step by TestR75_DocsAgree, which reads this
   * file, so they stay here.
   */
  import { onMount } from 'svelte';

  import SubTabs from '../components/SubTabs.svelte';
  import { api } from '../lib/api';
  import { AI_DISCLAIMER } from '../lib/disclaimer';
  import { GITHUB_URL, LICENSE_URL, LINKEDIN_URL, PRIVACY_URL } from '../lib/links';
  import { STAGE_GUIDE } from '../lib/stageGuide';
  import { stageLabel } from '../lib/stages';
  import { openSettings } from '../lib/stores/settingsIntent';

  const TOPICS = [
    { id: 'start', label: 'Getting started' },
    { id: 'stages', label: 'Stages' },
    { id: 'clipper', label: 'The clipper' },
    { id: 'files', label: 'Your files' },
    { id: 'problems', label: 'Fixing problems' },
    { id: 'privacy', label: 'Privacy and AI' },
    { id: 'about', label: 'About' },
  ] as const;
  type Topic = (typeof TOPICS)[number]['id'];

  let topic = $state<Topic>('start');
  let version = $state('');

  onMount(() => {
    void (async () => {
      try {
        version = await api.version();
      } catch {
        version = '';
      }
    })();
  });

  const open = (url: string): void => void api.openURL(url);

  /** A link to another topic: the link goes away with its own topic, so the focus moves to the tab. */
  function goTo(id: Topic): void {
    topic = id;
    document.getElementById(`help-tab-${id}`)?.focus();
  }
</script>

<h1>Help</h1>

<SubTabs tabs={TOPICS} selected={topic} name="help" label="Help topics" onselect={(id) => (topic = id)} />

<div class="topic" role="tabpanel" id="help-panel" aria-labelledby="help-tab-{topic}">
  {#if topic === 'start'}
    <h2>Your routine</h2>
    <ol>
      <li><strong>Clip</strong> postings as you browse. Each one lands in Pipeline as a Lead.</li>
      <li><strong>Generate</strong> letters for the jobs you select. LeGaJ saves each one as a PDF.</li>
      <li><strong>Apply</strong> on the employer’s site, then mark the job Applied.</li>
      <li><strong>Follow up</strong> when Interviews says one is due.</li>
    </ol>
    <p>
      LeGaJ drafts letters two at a time. With Skip review off, each one waits for you: open the job, change what you want
      in its Letter section, and choose Approve letter.
    </p>

    <h2>Before you start</h2>
    <p>
      You need a Gemini key, a save folder and your resume. Setup asks for each one, and you can run it again from Settings.
    </p>

    <h2>If something goes wrong</h2>
    <p>
      See <button type="button" class="link" onclick={() => goTo('problems')}>Fixing problems</button>. LeGaJ has to be
      running for the clipper to work.
    </p>
  {:else if topic === 'stages'}
    <h2>What each stage means</h2>
    <table>
      <thead>
        <tr>
          <th scope="col">Stage</th>
          <th scope="col">What it means</th>
          <th scope="col">How a job gets here</th>
        </tr>
      </thead>
      <tbody>
        {#each STAGE_GUIDE as row (row.stage)}
          <tr>
            <th scope="row" class="stage-{row.stage}">{stageLabel(row.stage)}</th>
            <td>{row.means}</td>
            <td>
              {#if row.automatic}<span class="automatic">Automatic</span>{/if}
              {row.how}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  {:else if topic === 'clipper'}
    <h2>Saving a job</h2>
    <p>
      The clipper is a bookmark. On a job posting, click it and LeGaJ saves the job, with its description, to your Pipeline.
      LeGaJ has to be running. On a site LeGaJ doesn’t know, select the job description first.
    </p>

    <h2>If it stops working</h2>
    <p>
      Reinstall it from
      <button type="button" class="link" onclick={() => openSettings('clipper')}>Settings › Browser clipper</button>.
    </p>
  {:else if topic === 'files'}
    <h2>What LeGaJ saves</h2>
    <p>
      LeGaJ saves each letter you approve as a PDF in your save folder’s Cover Letters folder, named after the company and
      role, and keeps a copy of your resume in Resumes. When you upload a new resume, the old copy moves to Old Docs with
      the date. LeGaJ never writes over a file there, and your own files there are never touched.
    </p>

    <h2>The Files tab</h2>
    <p>It lists the save folder: preview, open, rename, copy or delete a file, or open its job.</p>
  {:else if topic === 'problems'}
    <h2>What to try</h2>
    <ul>
      <li>Gemini says the key is wrong: replace it in Settings › Logistics › API key.</li>
      <li>A letter’s PDF is missing: the job’s Files section can find it or make it again.</li>
      <li>The clipper does nothing: check LeGaJ is running, then reinstall the bookmark from Settings.</li>
    </ul>

    <h2>Where LeGaJ keeps its data</h2>
    <p>
      LeGaJ keeps its data in <code>%LOCALAPPDATA%\LeGaJ</code>: the database, your resume files, calendar files, daily
      backups and a log with your key, email addresses and phone numbers removed. Your Gemini key is in Windows Credential
      Manager, not in that folder.
    </p>
  {:else if topic === 'privacy'}
    <h2>What stays on your computer</h2>
    <p>
      Everything you put into LeGaJ stays on your computer. There is no LeGaJ server, account or tracking. LeGaJ never
      sends an email or submits an application for you.
    </p>

    <h2>What Gemini gets</h2>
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

    <h2>AI disclaimer</h2>
    {#each AI_DISCLAIMER as line, i (i)}
      <p>{line}</p>
    {/each}
  {:else}
    <h2>Version</h2>
    <p>LeGaJ {version}</p>

    <h2>License</h2>
    <p>
      LeGaJ is free and open source under the MIT License.
      <button type="button" class="link" onclick={() => open(LICENSE_URL)}>Read the license</button>
    </p>

    <h2>Credits</h2>
    <p>
      Made by Roberto Montero ·
      <button type="button" class="link" onclick={() => open(GITHUB_URL)}>GitHub</button> ·
      <button type="button" class="link" onclick={() => open(LINKEDIN_URL)}>LinkedIn</button>
    </p>
  {/if}
</div>

<style>
  h2 {
    margin: 1.5rem 0 0.5rem;
    font-size: 1.25rem;
  }
  p,
  ul,
  ol {
    max-width: 52rem;
    margin: 0.5rem 0 0;
  }
  ul,
  ol {
    padding-left: 1.4rem;
  }
  li {
    margin-bottom: 0.35rem;
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th,
  td {
    padding: 0.5rem 1rem 0.5rem 0;
    border-bottom: 1px solid var(--border);
    text-align: left;
  }
  thead th:first-child {
    width: 16%;
  }
  thead th:nth-child(2) {
    width: 28.5%;
  }
  /* The stage's brand fill (R76), as a dot beside its name. */
  tbody th::before {
    content: '';
    display: inline-block;
    width: 0.75rem;
    height: 0.75rem;
    margin-right: 0.6rem;
    border-radius: 50%;
    background: var(--stage-lead);
  }
  tbody .stage-ready::before {
    background: var(--stage-ready);
  }
  tbody .stage-applied::before {
    background: var(--stage-applied);
  }
  tbody .stage-interviewing::before {
    background: var(--stage-interviewing);
  }
  tbody .stage-offer::before {
    background: var(--stage-offer);
  }
  tbody .stage-rejected::before {
    background: var(--stage-rejected);
  }
  tbody .stage-withdrawn::before {
    background: var(--stage-withdrawn);
  }
  tbody .stage-ghosted::before {
    background: var(--stage-ghosted);
  }
  .automatic {
    padding: 0.1rem 0.45rem;
    border-radius: 4px;
    background: var(--sun);
    color: var(--on-sun);
    font-size: 0.9em;
    font-weight: 600;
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
