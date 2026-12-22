<script lang="ts">
  /**
   * One job, at full width inside the Pipeline tab (R50): Back to Pipeline,
   * company · role, the stage control, and the sections Details, Letter,
   * Answers, Interviews and Files. Later items grow the sections: Answers
   * (31), Files (32) and Interviews with the follow-up composer (33).
   */
  import AnswersPanel from '../../components/AnswersPanel.svelte';
  import StageControl from '../../components/StageControl.svelte';
  import type { ApplicationRow } from '../../lib/api';
  import { JOB_SECTIONS, openJob, type JobRoute, type JobSection } from '../../lib/stores/route';
  import Details from './Details.svelte';
  import Files from './Files.svelte';
  import Interviews from './Interviews.svelte';
  import Letter from './Letter.svelte';

  interface Props {
    route: JobRoute;
    /** The job's live row; undefined while loading, or once it's deleted. */
    row: ApplicationRow | undefined;
    loading: boolean;
    /** Approve & next's target under "Waiting for review" (R52), if any. */
    next?: number | undefined;
    onback: () => void;
  }

  let { route, row, loading, next, onback }: Props = $props();

  let error = $state('');

  function show(section: JobSection): void {
    error = '';
    openJob(route.id, section);
  }

  const title = $derived(row ? `${row.company || 'Needs company'} · ${row.role || 'No role'}` : 'Application');
</script>

<div class="job">
  <button type="button" class="secondary back" onclick={onback}>← Back to Pipeline</button>
  {#if loading}
    <p class="muted">Loading…</p>
  {:else if !row}
    <h1>Application</h1>
    <p class="muted" role="alert">This application no longer exists.</p>
  {:else}
    <header class="head">
      <h1>{title}</h1>
      <StageControl {row} onerror={(m) => (error = m)} />
    </header>
    {#if error}<p class="error" role="alert">{error}</p>{/if}

    <div class="tabs" role="tablist" aria-label="Job sections">
      {#each JOB_SECTIONS as s (s.id)}
        <button
          type="button"
          role="tab"
          id="job-tab-{s.id}"
          aria-selected={route.section === s.id}
          aria-controls="job-panel"
          onclick={() => show(s.id)}>{s.label}</button
        >
      {/each}
    </div>

    <div role="tabpanel" id="job-panel" aria-labelledby="job-tab-{route.section}">
      {#if route.section === 'details'}
        <Details {row} focus={route.focus} onerror={(m) => (error = m)} />
      {:else if route.section === 'letter'}
        <Letter {row} {next} />
      {:else if route.section === 'answers'}
        {#key row.id}
          <AnswersPanel {row} onclose={() => show('details')} />
        {/key}
      {:else if route.section === 'interviews'}
        <Interviews {row} />
      {:else}
        <Files {row} onerror={(m) => (error = m)} />
      {/if}
    </div>
  {/if}
</div>

<style>
  .job {
    min-width: 0;
  }
  .back {
    margin-bottom: 0.75rem;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 1rem;
    flex-wrap: wrap;
  }
  .head h1 {
    margin: 0;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .tabs {
    display: flex;
    gap: 0.25rem;
    margin: 1rem 0 0.75rem;
    border-bottom: 1px solid var(--border);
  }
  .tabs [role='tab'] {
    border: 0;
    border-bottom: 2px solid transparent;
    border-radius: 0;
    background: none;
    color: var(--muted);
    padding: 0.4rem 0.75rem;
  }
  .tabs [role='tab'][aria-selected='true'] {
    border-bottom-color: var(--accent);
    color: inherit;
  }
</style>
