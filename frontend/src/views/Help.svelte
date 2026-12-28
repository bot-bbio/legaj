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
      Want to read each letter before it’s saved? Turn off Skip review in Settings. Each letter then waits for you: open
      the job, change what you want under Letter, and choose Approve letter.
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
      The clipper is a bookmark in your browser. Click it on a job posting: a small window opens, saves the job and closes
      itself. The job is then in Pipeline, with its description.
    </p>
    <p>LeGaJ has to be running. On an unfamiliar site, select the job description before you click.</p>

    <h2>If a page won’t clip</h2>
    <p>
      Use Paste job in Pipeline: paste the link and the description. LeGaJ won’t add the same posting twice, whichever way
      it comes in.
    </p>

    <h2>If it stops working</h2>
    <p>
      Reinstall it from
      <button type="button" class="link" onclick={() => openSettings('clipper')}>Settings › Browser clipper</button>.
    </p>
  {:else if topic === 'files'}
    <h2>Your save folder</h2>
    <ul>
      <li><strong>Cover Letters</strong> holds each letter as a PDF, named after the company and role.</li>
      <li><strong>Resumes</strong> holds a copy of your current resume.</li>
      <li><strong>Old Docs</strong> holds earlier resumes, each with the date it was replaced.</li>
    </ul>
    <p>LeGaJ never writes over a file there, and it leaves your own files alone.</p>

    <h2>The Files tab</h2>
    <p>
      Files shows what’s in the save folder. You can preview, open, rename, copy or delete a file, or go to its job.
    </p>
  {:else if topic === 'problems'}
    <h2>What to try</h2>
    <ul>
      <li>
        <strong>The clipper does nothing.</strong> Check that LeGaJ is running, then reinstall the clipper from
        <button type="button" class="link" onclick={() => openSettings('clipper')}>Settings › Browser clipper</button>.
      </li>
      <li>
        <strong>Gemini says the key is wrong.</strong> Replace it in
        <button type="button" class="link" onclick={() => openSettings('key')}>Settings › API key</button>.
      </li>
      <li>
        <strong>A letter wasn’t made.</strong> In Pipeline, choose Waiting for review. The job says what went wrong and offers
        Generate again.
      </li>
      <li>
        <strong>A letter’s PDF is missing.</strong> Open the job and go to Files. You can point LeGaJ to the PDF or make it
        again.
      </li>
    </ul>

    <h2>Where LeGaJ keeps its data</h2>
    <p>
      LeGaJ keeps its data in <code>%LOCALAPPDATA%\LeGaJ</code>: the database, your uploaded resumes, calendar files, daily
      backups and a log. The log leaves out your key, email addresses and phone numbers.
    </p>
    <p>Your Gemini key isn’t in that folder. Windows Credential Manager keeps it.</p>
  {:else if topic === 'privacy'}
    <h2>What stays on your computer</h2>
    <p>
      LeGaJ stores everything you put into it on your computer. There is no LeGaJ server, account or tracking. LeGaJ never
      sends an email or submits an application for you.
    </p>

    <h2>What Gemini gets</h2>
    <p>
      LeGaJ uses Google’s Gemini with your own key. For each letter, answer or set of interview questions, Gemini gets that
      one job’s description and your profile, without your email, phone, location or links.
    </p>
    <p>It also gets:</p>
    <ul>
      <li>your resume, when you ask LeGaJ to read it</li>
      <li>a letter you wrote, when you use it to set your letter style</li>
      <li>a follow-up draft, when you ask Gemini to rewrite it</li>
      <li>
        a clipped page’s title and description, with your email and phone number removed, when LeGaJ can’t find the
        company or role
      </li>
      <li>your key alone, once a day, to ask which models your key can use</li>
    </ul>
    <p>What Google does with it depends on your Gemini plan:</p>
    <ul>
      <li><strong>Free tier:</strong> Google may use it to improve its products, and human reviewers may read it.</li>
      <li><strong>Paid tier:</strong> Google says it doesn’t use it to improve its products.</li>
    </ul>

    <h2>Checking for updates</h2>
    <p>
      When LeGaJ starts, it asks GitHub whether there is a newer version. You can turn this off in Settings.
    </p>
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
