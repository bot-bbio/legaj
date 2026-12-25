<script lang="ts">
  /**
   * The job's interviews (R30), its follow-ups (R28, R73) and its questions
   * to ask (R85). A follow-up that's due opens here with its draft showing,
   * in the same composer as the Interviews tab's Follow-ups, so Pipeline's
   * Follow up lands ready to send. Questions to ask show at every stage,
   * with or without rounds. Rounds are added and edited in the Interviews
   * tab.
   */
  import FollowUpComposer from '../../components/FollowUpComposer.svelte';
  import QuestionsPanel from '../../components/QuestionsPanel.svelte';
  import SendWith from '../../components/SendWith.svelte';
  import type { ApplicationRow } from '../../lib/api';
  import { FollowupSession, followupKey } from '../../lib/followups.svelte';
  import { kindLabel, userZone, wallClock, yourTime } from '../../lib/interviews';
  import { dueStore } from '../../lib/stores/due';
  import { roundsStore } from '../../lib/stores/rounds';
  import { navigate } from '../../lib/stores/route';

  let { row }: { row: ApplicationRow } = $props();

  const lists = $derived($roundsStore.status === 'ready' ? $roundsStore.data : null);
  const upcoming = $derived(lists ? lists.upcoming.filter((r) => r.appId === row.id) : []);
  const past = $derived(lists ? lists.past.filter((r) => r.appId === row.id) : []);
  const rounds = $derived([...upcoming, ...past]);
  const due = $derived($dueStore.status === 'ready' ? $dueStore.data.filter((d) => d.appId === row.id) : []);

  const session = new FollowupSession();
  const myZone = userZone();
</script>

<div class="interviews">
  {#if due.length > 0}
    <section aria-labelledby="job-followups">
      <div class="followups-head">
        <h2 id="job-followups">Follow-ups</h2>
        <SendWith />
      </div>
      <p class="muted">LeGaJ opens the draft in your mail client; you press Send there.</p>
      {#each due as d (followupKey(d))}
        <FollowUpComposer {session} due={d} open />
      {/each}
    </section>
  {/if}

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
          {#each upcoming as r (r.id)}
            <li>
              {kindLabel(r.kind)} · {wallClock(r.local)} <span class="muted">({r.zone})</span>
              {#if r.zone !== myZone}<br /><span class="muted">Your time: {yourTime(r.startsAt)}</span>{/if}
            </li>
          {/each}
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
  <QuestionsPanel appId={row.id} {rounds} />
  <button type="button" class="secondary open" onclick={() => navigate('interviews')}>Open Interviews</button>
</div>

<style>
  h2 {
    font-size: 1rem;
  }
  .open {
    margin-top: 1rem;
  }
  .followups-head {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 1rem;
  }
</style>
