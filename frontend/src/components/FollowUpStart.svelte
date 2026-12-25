<script lang="ts">
  /**
   * Starts a follow-up that isn't due (R84): any kind, about one of the
   * job's rounds or none. An applied nudge is about the application, never
   * a round, so the round picker reads "No round" for it. Write hands the
   * kind and round to the screen, which opens the composer. The job page
   * uses it; Interviews › Follow-ups adds an application picker (item 55).
   */
  import type { FollowupKind, RoundView } from '../lib/api';
  import { FOLLOWUP_KINDS, kindName } from '../lib/followups.svelte';
  import { kindLabel, wallClock } from '../lib/interviews';

  interface Props {
    /** The job's rounds, offered beside "No round"; with none there's no round picker. */
    rounds?: readonly RoundView[];
    onwrite: (kind: FollowupKind, roundId: number) => void;
  }

  let { rounds = [], onwrite }: Props = $props();

  let kind = $state<FollowupKind>('applied_nudge');
  // The round picked for a kind that can have one; 0 is No round, and a
  // picked round that's gone falls back to it.
  let picked = $state(0);
  const noRound = $derived(kind === 'applied_nudge');
  const roundId = $derived(noRound || !rounds.some((r) => r.id === picked) ? 0 : picked);

  const id = $props.id();

  function write(e: SubmitEvent): void {
    e.preventDefault();
    onwrite(kind, roundId);
  }
</script>

<form class="start" autocomplete="off" aria-labelledby="{id}-title" onsubmit={write}>
  <span id="{id}-title" class="title">Write a follow-up</span>
  <label class="pick">
    <span>Kind</span>
    <select bind:value={kind}>
      {#each FOLLOWUP_KINDS as k (k)}<option value={k}>{kindName(k)}</option>{/each}
    </select>
  </label>
  {#if rounds.length > 0}
    <label class="pick">
      <span>Round</span>
      <select value={roundId} disabled={noRound} onchange={(e) => (picked = Number(e.currentTarget.value))}>
        <option value={0}>No round</option>
        {#each rounds as r (r.id)}
          <option value={r.id}>{kindLabel(r.kind)} · {wallClock(r.local)}</option>
        {/each}
      </select>
    </label>
  {/if}
  <button type="submit" class="secondary">Write</button>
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
</style>
