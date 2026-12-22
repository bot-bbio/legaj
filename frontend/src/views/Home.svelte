<script lang="ts">
  /**
   * Home (R45, D47): where the search stands and what needs doing today.
   * The setup checklist sits above every tab, Home included (R7).
   */
  import type { Stage } from '../lib/api';
  import { stageLabel } from '../lib/stages';
  import { dueStore } from '../lib/stores/due';
  import { openInterviews } from '../lib/stores/interviewsIntent';
  import { openWizard } from '../lib/stores/onboarding';
  import { openPipeline } from '../lib/stores/pipelineIntent';
  import { statsStore } from '../lib/stores/stats';

  // Open stages get a bar each; closed ones share a line (D47).
  const OPEN: readonly Stage[] = ['lead', 'ready', 'applied', 'interviewing', 'offer'];
  const CLOSED: readonly Stage[] = ['rejected', 'withdrawn', 'ghosted'];

  const due = $derived($dueStore.status === 'ready' ? $dueStore.data.length : 0);

  const count = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`;

  const when = (iso: string): string =>
    new Date(iso).toLocaleString(undefined, { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
</script>

<h1>Let's get a job!</h1>

{#if $statsStore.status === 'error'}
  <p role="alert">{$statsStore.message}</p>
{:else if $statsStore.status === 'ready'}
  {@const st = $statsStore.data}
  {#if st.total === 0}
    <section class="card empty" aria-labelledby="empty-h">
      <h2 id="empty-h">No jobs yet</h2>
      <p>Install the clipper, then click it on any job posting to save the job here.</p>
      <button type="button" onclick={() => openWizard('clipper')}>Install the clipper</button>
    </section>
  {:else}
    {@const top = Math.max(1, ...OPEN.map((s) => st.counts[s] ?? 0))}
    <section class="card" aria-labelledby="stages-h">
      <h2 id="stages-h">Your pipeline</h2>
      <ul class="bars">
        {#each OPEN as s (s)}
          {@const n = st.counts[s] ?? 0}
          <li>
            <button
              type="button"
              class="bar"
              aria-label="{stageLabel(s)} {n}"
              title="Show {stageLabel(s)} in Pipeline"
              onclick={() => openPipeline({ stage: s })}
            >
              <span class="name">{stageLabel(s)}</span>
              <span class="track" aria-hidden="true"><span class="fill fill-{s}" style:width="{(n / top) * 100}%"></span></span>
              <span class="n">{n}</span>
            </button>
          </li>
        {/each}
      </ul>
      <p class="closed muted">
        {#each CLOSED as s, i (s)}{i > 0 ? ' · ' : ''}{stageLabel(s)} {st.counts[s] ?? 0}{/each}
      </p>
    </section>

    <div class="cols">
      <section class="card" aria-labelledby="today-h">
        <h2 id="today-h">Needs you today</h2>
        <ul class="today">
          <li>
            <span>{count(st.draftsWaiting, 'letter', 'letters')} waiting for review</span>
            {#if st.draftsWaiting > 0}
              <button type="button" onclick={() => openPipeline({ waiting: true })}>Review</button>
            {/if}
          </li>
          <li>
            <span>{count(due, 'follow-up', 'follow-ups')} due</span>
            {#if due > 0}
              <button type="button" onclick={() => openInterviews({ tab: 'followups' })}>Open</button>
            {/if}
          </li>
          <li>
            {#if st.nextInterview}
              <span>Next interview: <b>{st.nextInterview.company}</b>, {st.nextInterview.role}, {when(st.nextInterview.startsAt)}</span>
            {:else}
              <span class="muted">No interviews scheduled.</span>
            {/if}
          </li>
        </ul>
      </section>

      <section class="card" aria-labelledby="recent-h">
        <h2 id="recent-h">Recently added</h2>
        <ul class="recent" aria-labelledby="recent-h">
          {#each st.recent as r (r.id)}
            <li>{r.company || 'Needs company'}<span class="muted"> · {r.role} · {stageLabel(r.stage)}</span></li>
          {/each}
        </ul>
      </section>
    </div>
  {/if}
{/if}

<p class="again"><button type="button" class="secondary" onclick={() => openWizard('key')}>Run setup again</button></p>

<style>
  .card {
    margin-bottom: 1rem;
    padding: 0.9rem 1.1rem;
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--surface);
  }
  h2 {
    margin: 0 0 0.6rem;
    font-size: 1rem;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .bars {
    display: grid;
    gap: 0.35rem;
  }
  .bar {
    display: grid;
    grid-template-columns: 7.5rem minmax(0, 1fr) 3rem;
    align-items: center;
    gap: 0.75rem;
    width: 100%;
    padding: 0.3rem 0.4rem;
    border: 0;
    border-radius: 6px;
    background: none;
    color: var(--text);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .bar:hover {
    background: var(--hover);
  }
  .track {
    height: 0.8rem;
    border-radius: 4px;
    background: var(--hover);
    overflow: hidden;
  }
  .fill {
    display: block;
    height: 100%;
    min-width: 2px;
    border-radius: 4px;
    background: var(--stage-lead);
  }
  .fill-ready {
    background: var(--stage-ready);
  }
  .fill-applied {
    background: var(--stage-applied);
  }
  .fill-interviewing {
    background: var(--stage-interviewing);
  }
  .fill-offer {
    background: var(--stage-offer);
  }
  .n {
    font-weight: 600;
    text-align: right;
  }
  .closed {
    margin: 0.6rem 0 0 0.4rem;
  }
  .cols {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 1rem;
  }
  .today li,
  .recent li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.25rem 0.75rem;
    padding: 0.3rem 0;
    overflow-wrap: anywhere;
  }
  .empty p {
    margin: 0 0 0.75rem;
  }
  .again {
    margin: 0.5rem 0 0;
  }
</style>
