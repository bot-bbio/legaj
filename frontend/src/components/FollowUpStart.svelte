<script lang="ts">
  /**
   * Starts a follow-up that isn't due (R84): any kind, about one of the
   * job's rounds or none. An applied nudge is about the application, never
   * a round, so the round picker reads "No round" for it. Write hands the
   * kind, round and job to the screen, which opens the composer. On the job
   * page the form is about that job; Interviews › Follow-ups passes every
   * live job, and the form then asks for one first and offers only its
   * rounds.
   */
  import type { ApplicationRow, FollowupKind, RoundView } from '../lib/api';
  import { FOLLOWUP_KINDS, followupName, kindName } from '../lib/followups.svelte';
  import { kindLabel, wallClock } from '../lib/interviews';

  interface Props {
    /** The jobs to pick from, in this order; without them there's no job picker. */
    jobs?: readonly ApplicationRow[];
    /**
     * The rounds offered beside "No round" (with `jobs`, only the chosen
     * job's); with none there's no round picker.
     */
    rounds?: readonly RoundView[];
    /** `appId` is the chosen job's, or 0 without `jobs`. */
    onwrite: (kind: FollowupKind, roundId: number, appId: number) => void;
  }

  let { jobs, rounds = [], onwrite }: Props = $props();

  // The job picked; 0 is "Choose a job", and a picked job that's gone falls back to it.
  let job = $state(0);
  const appId = $derived(jobs?.some((j) => j.id === job) ? job : 0);
  const offered = $derived(jobs ? rounds.filter((r) => r.appId === appId) : rounds);
  const ready = $derived(!jobs || appId !== 0);

  let kind = $state<FollowupKind>('applied_nudge');
  // The round picked for a kind that can have one; 0 is No round, and a
  // picked round that's gone, or isn't the chosen job's, falls back to it.
  let picked = $state(0);
  const noRound = $derived(kind === 'applied_nudge');
  const roundId = $derived(noRound || !offered.some((r) => r.id === picked) ? 0 : picked);

  const id = $props.id();

  const jobLabel = (j: ApplicationRow): string => (j.company && j.role ? `${j.company} · ${j.role}` : followupName(j));

  function write(e: SubmitEvent): void {
    e.preventDefault();
    onwrite(kind, roundId, appId);
  }
</script>

<form class="start" autocomplete="off" aria-labelledby="{id}-title" onsubmit={write}>
  <span id="{id}-title" class="title">Write a follow-up</span>
  {#if jobs}
    <label class="pick job">
      <span>Job</span>
      <select value={appId} onchange={(e) => (job = Number(e.currentTarget.value))}>
        <option value={0}>Choose a job</option>
        {#each jobs as j (j.id)}<option value={j.id}>{jobLabel(j)}</option>{/each}
      </select>
    </label>
  {/if}
  <label class="pick">
    <span>Kind</span>
    <select bind:value={kind}>
      {#each FOLLOWUP_KINDS as k (k)}<option value={k}>{kindName(k)}</option>{/each}
    </select>
  </label>
  {#if offered.length > 0}
    <label class="pick">
      <span>Round</span>
      <select value={roundId} disabled={noRound} onchange={(e) => (picked = Number(e.currentTarget.value))}>
        <option value={0}>No round</option>
        {#each offered as r (r.id)}
          <option value={r.id}>{kindLabel(r.kind)} · {wallClock(r.local)}</option>
        {/each}
      </select>
    </label>
  {/if}
  <button type="submit" class="secondary" disabled={!ready}>Write</button>
</form>

<style>
  .start {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem 1rem;
    align-items: center;
    margin-bottom: 0.75rem;
  }
  .title {
    font-weight: 600;
  }
  .pick {
    display: flex;
    gap: 0.4rem;
    align-items: center;
  }
  /* A job's name can be longer than the row: its picker narrows to fit. */
  .job {
    min-width: 0;
    max-width: 100%;
  }
  .job select {
    min-width: 0;
  }
</style>
