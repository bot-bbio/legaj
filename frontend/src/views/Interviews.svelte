<script lang="ts">
  /**
   * Interviews (R30, R31, R73): Upcoming, Follow-ups and Past. Each round
   * shows its time in its own zone, and in the user's when they differ;
   * Add to calendar exports an .ics file. Follow-ups lists the application
   * nudges and interview thank-yous due, in one list, longest due first
   * (D29). A draft opens in place at full width and goes to the user's mail
   * client; LeGaJ never sends anything itself. Any kind can also be started
   * there for a chosen job, with or without one of its rounds (R84); it's
   * listed after the due ones until it's logged, and Open all due and the
   * tab's count leave it out.
   */
  import { tick } from 'svelte';

  import FollowUpComposer from '../components/FollowUpComposer.svelte';
  import FollowUpStart from '../components/FollowUpStart.svelte';
  import QuestionsPanel from '../components/QuestionsPanel.svelte';
  import RoundEditor from '../components/RoundEditor.svelte';
  import SendWith from '../components/SendWith.svelte';
  import { api, type FollowupKind, type RoundView } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { FollowupSession, followupKey } from '../lib/followups.svelte';
  import { kindLabel, userZone, wallClock, yourTime } from '../lib/interviews';
  import { applicationsStore } from '../lib/stores/applications';
  import { dueStore } from '../lib/stores/due';
  import { INTERVIEWS_TABS, takeInterviewsIntent, type InterviewsTab } from '../lib/stores/interviewsIntent';
  import { gmailAccountStore } from '../lib/stores/gmailAccount';
  import { mailClient, mailClientInfo, openTarget } from '../lib/stores/mailClient';
  import { roundsStore } from '../lib/stores/rounds';

  // Home's "follow-ups due" opens this tab on Follow-ups (R45).
  let tab = $state<InterviewsTab>(takeInterviewsIntent()?.tab ?? 'upcoming');

  let adding = $state(false);
  let editing = $state<number | null>(null);
  let confirmDelete = $state<number | null>(null);
  let failure = $state('');

  const apps = $derived($applicationsStore.status === 'ready' ? $applicationsStore.data : []);
  const lists = $derived($roundsStore.status === 'ready' ? $roundsStore.data : { upcoming: [], past: [] });
  const due = $derived($dueStore.status === 'ready' ? $dueStore.data : []);
  // Gmail names the account the drafts open in (R107); none until it loads.
  const account = $derived($gmailAccountStore.status === 'ready' ? $gmailAccountStore.data : '');
  const myZone = userZone();

  const plural = (n: number, word: string): string => `${n} ${word}${n === 1 ? '' : 's'}`;

  async function saved(): Promise<void> {
    adding = false;
    editing = null;
    await roundsStore.refresh();
  }

  async function run(fn: () => Promise<void>): Promise<void> {
    failure = '';
    try {
      await fn();
    } catch (err) {
      failure = errorMessage(err);
    }
  }

  const remove = (r: RoundView): Promise<void> =>
    run(async () => {
      await api.deleteRound(r.id);
      confirmDelete = null;
      await roundsStore.refresh();
    });

  const session = new FollowupSession();
  let confirming = $state(false);
  let notOpened = $state<string[]>([]);
  let dialog = $state<HTMLElement | null>(null);

  async function askOpenAll(): Promise<void> {
    confirming = true;
    notOpened = [];
    await tick();
    dialog?.focus();
  }

  async function openAll(): Promise<void> {
    confirming = false;
    notOpened = await session.openAll(due);
  }

  // Follow-ups the user started that no due one's composer shows (R84).
  const started = $derived(session.shown(due));

  /** Starts a follow-up for the chosen job, built from its row as the job page does. */
  function write(kind: FollowupKind, roundId: number, appId: number): void {
    const row = apps.find((a) => a.id === appId);
    if (!row) return;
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

<div class="title">
  <h1>Interviews</h1>
  {#if !adding}
    <button type="button" onclick={() => ((adding = true), (editing = null))}>Add round</button>
  {/if}
</div>

{#if adding}
  <RoundEditor {apps} onsaved={saved} oncancel={() => (adding = false)} />
{/if}
{#if failure}<p class="error" role="alert">{failure}</p>{/if}

<div class="tabs" role="tablist" aria-label="Interviews sections">
  {#each INTERVIEWS_TABS as t (t.id)}
    <button
      type="button"
      role="tab"
      id="interviews-tab-{t.id}"
      aria-selected={tab === t.id}
      aria-controls="interviews-panel"
      onclick={() => (tab = t.id)}>{t.label}{t.id === 'followups' && due.length > 0 ? ` (${due.length})` : ''}</button
    >
  {/each}
</div>

{#snippet card(r: RoundView)}
  <article class="card round" aria-label="{r.company || 'Untitled'} {kindLabel(r.kind)} interview">
    {#if editing === r.id}
      <RoundEditor {apps} round={r} onsaved={saved} oncancel={() => (editing = null)} />
    {:else}
      <div class="head">
        <p><strong>{r.company || 'Untitled application'}</strong> <span class="muted">{r.role}</span></p>
        <p class="badge">{kindLabel(r.kind)} · {r.durationMin} min</p>
      </div>
      <p>
        {wallClock(r.local)} <span class="muted">({r.zone})</span>
        {#if r.zone !== myZone}<br /><span class="muted">Your time: {yourTime(r.startsAt)}</span>{/if}
      </p>
      {#if r.location}<p>Location: {r.location}</p>{/if}
      {#if r.interviewers.length > 0}
        <p>With {r.interviewers.map((p) => (p.title ? `${p.name} (${p.title})` : p.name)).join(', ')}</p>
      {/if}
      {#if r.outcome}<p>Outcome: <strong>{r.outcome}</strong></p>{/if}
      {#if r.prepNotes}<p class="notes"><span class="muted">Prep:</span> {r.prepNotes}</p>{/if}
      {#if r.postNotes}<p class="notes"><span class="muted">After:</span> {r.postNotes}</p>{/if}
      <div class="actions">
        {#if r.link}
          <button type="button" class="secondary" onclick={() => run(() => api.openURL(r.link))}>Open meeting link</button>
        {/if}
        <button type="button" class="secondary" onclick={() => run(() => api.addToCalendar(r.id))}>Add to calendar</button>
        <button type="button" class="secondary" onclick={() => ((editing = r.id), (adding = false))}>Edit</button>
        {#if confirmDelete === r.id}
          <span>Delete this round?</span>
          <button type="button" class="danger" onclick={() => remove(r)}>Delete</button>
          <button type="button" class="secondary" onclick={() => (confirmDelete = null)}>Keep</button>
        {:else}
          <button type="button" class="secondary" onclick={() => (confirmDelete = r.id)}>Delete…</button>
        {/if}
      </div>
      <QuestionsPanel appId={r.appId} round={r} />
    {/if}
  </article>
{/snippet}

{#snippet rounds(list: readonly RoundView[], empty: string)}
  {#if $roundsStore.status === 'loading'}
    <p class="muted">Loading…</p>
  {:else if $roundsStore.status === 'error'}
    <p class="error">{$roundsStore.message}</p>
  {:else}
    {#each list as r (r.id)}
      {@render card(r)}
    {:else}
      <p class="muted">{empty}</p>
    {/each}
  {/if}
{/snippet}

<div role="tabpanel" id="interviews-panel" aria-labelledby="interviews-tab-{tab}">
  {#if tab === 'upcoming'}
    {@render rounds(lists.upcoming, 'No upcoming interviews. Add a round when one is scheduled.')}
  {:else if tab === 'past'}
    {@render rounds(lists.past, 'No past interviews yet.')}
  {:else}
    <div class="followups-head">
      <p class="muted">LeGaJ opens a draft in your mail client; you press Send there. It never sends email itself.</p>
      <SendWith />
    </div>
    {#if $dueStore.status === 'loading'}
      <p class="muted">Loading…</p>
    {:else if $dueStore.status === 'error'}
      <p class="error">{$dueStore.message}</p>
    {:else if due.length === 0}
      <p class="muted">Nothing is due. Follow-ups appear here after you apply and after each interview.</p>
    {:else}
      <div class="bar">
        <button type="button" disabled={session.busy || confirming} onclick={askOpenAll}>Open all due ({due.length})</button>
      </div>

      {#if confirming}
        <div
          class="card confirm"
          role="alertdialog"
          aria-labelledby="open-all-title"
          aria-describedby="open-all-text"
          tabindex="-1"
          bind:this={dialog}
        >
          <h2 id="open-all-title">Open all due follow-ups?</h2>
          <p id="open-all-text">
            {plural(due.length, 'compose window')} will open in {openTarget(mailClientInfo($mailClient), account)}. Nothing is sent until
            you press Send there. Drafts that still need fixing are skipped.
          </p>
          <div class="actions">
            <button type="button" onclick={openAll}>Open all</button>
            <button type="button" class="secondary" onclick={() => (confirming = false)}>Cancel</button>
          </div>
        </div>
      {/if}

      {#if notOpened.length > 0}
        <div class="notes-list" role="status">
          <p>Not opened:</p>
          <ul>
            {#each notOpened as n, i (i)}<li>{n}</li>{/each}
          </ul>
        </div>
      {/if}

      {#each due as d (followupKey(d))}
        <FollowUpComposer {session} due={d} />
      {/each}
    {/if}
    {#if $dueStore.status === 'ready'}
      {#each started as s (s.id)}
        <FollowUpComposer {session} due={s.item} />
      {/each}
      {#if apps.length > 0}
        <FollowUpStart jobs={apps} rounds={[...lists.upcoming, ...lists.past]} onwrite={write} />
      {/if}
    {/if}
  {/if}
</div>

<style>
  .title {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
  }
  .round {
    display: grid;
    gap: 0.35rem;
    max-width: 56rem;
    margin-bottom: 0.75rem;
  }
  .round p {
    margin: 0;
  }
  .head {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
  }
  .badge {
    padding: 0.1rem 0.5rem;
    border-radius: 999px;
    background: var(--accent-soft);
    font-size: 0.85em;
  }
  .notes {
    white-space: pre-wrap;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
  }
  .followups-head {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 1rem;
    margin-bottom: 0.75rem;
  }
  .followups-head p {
    margin: 0;
  }
  .bar {
    margin-bottom: 0.75rem;
  }
  .confirm {
    max-width: 40rem;
    margin-bottom: 0.75rem;
    border-color: var(--accent);
  }
  .confirm h2 {
    margin-top: 0;
  }
  .notes-list {
    margin-bottom: 0.75rem;
  }
</style>
