<script lang="ts">
  /**
   * The job's interviews (R30), its follow-ups (R28, R73, R84) and its
   * questions to ask (R85). A follow-up that's due opens here with its draft
   * showing, in the same composer as the Interviews tab's Follow-ups, so
   * Pipeline's Follow up lands ready to send. Any kind can also be started
   * here, with or without one of the job's rounds; it joins the list until
   * it's logged. Questions to ask show at every stage, with or without
   * rounds. Rounds are added and edited in the Interviews tab.
   */
  import FollowUpComposer from '../../components/FollowUpComposer.svelte';
  import FollowUpStart from '../../components/FollowUpStart.svelte';
  import QuestionsPanel from '../../components/QuestionsPanel.svelte';
  import SendWith from '../../components/SendWith.svelte';
  import type { ApplicationRow, FollowupKind } from '../../lib/api';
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
  const started = $derived(session.shown(due).filter((s) => s.item.appId === row.id));
  const listed = $derived(due.length > 0 || started.length > 0);
  const myZone = userZone();

  function write(kind: FollowupKind, roundId: number): void {
    void session.start({
      kind,
      appId: row.id,
      roundId,
      company: row.company,
      role: row.role,
      interviewer: '',
      dueSince: '',
      daysSince: 0,
    });
  }
</script>

<div class="interviews">
  <section aria-labelledby="job-followups">
    <div class="followups-head">
      <h2 id="job-followups">Follow-ups</h2>
      {#if listed}<SendWith />{/if}
    </div>
    {#if listed}<p class="muted">LeGaJ opens the draft in your mail client; you press Send there.</p>{/if}
    {#each due as d (followupKey(d))}
      <FollowUpComposer {session} due={d} open />
    {/each}
    {#each started as s (s.id)}
      <FollowUpComposer {session} due={s.item} />
    {/each}
    <FollowUpStart {rounds} onwrite={write} />
  </section>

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
