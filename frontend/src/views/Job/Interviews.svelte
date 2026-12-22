<script lang="ts">
  /**
   * The job's interviews (R30) and any follow-up due (R28). Item 33 brings
   * the round editor and the follow-up composer here; until then, both live
   * in the Interviews tab.
   */
  import type { ApplicationRow } from '../../lib/api';
  import { kindLabel, wallClock } from '../../lib/interviews';
  import { dueStore } from '../../lib/stores/due';
  import { roundsStore } from '../../lib/stores/rounds';
  import { navigate } from '../../lib/stores/route';

  let { row }: { row: ApplicationRow } = $props();

  const lists = $derived($roundsStore.status === 'ready' ? $roundsStore.data : null);
  const upcoming = $derived(lists ? lists.upcoming.filter((r) => r.appId === row.id) : []);
  const past = $derived(lists ? lists.past.filter((r) => r.appId === row.id) : []);
  const due = $derived($dueStore.status === 'ready' ? $dueStore.data.filter((d) => d.appId === row.id) : []);
</script>

<div class="interviews">
  {#each due as d (`${d.kind}-${d.roundId}`)}
    <p class="notice">{d.kind === 'thank_you' ? 'A thank-you is due.' : 'A follow-up is due.'}</p>
  {/each}

  {#if $roundsStore.status === 'loading'}
    <p class="muted">Loading…</p>
  {:else if $roundsStore.status === 'error'}
    <p class="error" role="alert">{$roundsStore.message}</p>
  {:else}
    <section aria-labelledby="job-upcoming">
      <h2 id="job-upcoming">Upcoming</h2>
      {#if upcoming.length === 0}
        <p class="muted">None scheduled.</p>
      {:else}
        <ul>
          {#each upcoming as r (r.id)}<li>{kindLabel(r.kind)} · {wallClock(r.local)} <span class="muted">({r.zone})</span></li>{/each}
        </ul>
      {/if}
    </section>
    {#if past.length > 0}
      <section aria-labelledby="job-past">
        <h2 id="job-past">Past</h2>
        <ul>
          {#each past as r (r.id)}<li>{kindLabel(r.kind)} · {wallClock(r.local)} <span class="muted">({r.zone})</span></li>{/each}
        </ul>
      </section>
    {/if}
  {/if}
  <button type="button" class="secondary" onclick={() => navigate('interviews')}>Open Interviews</button>
</div>

<style>
  .interviews {
    max-width: 60rem;
  }
  h2 {
    font-size: 1rem;
  }
</style>
