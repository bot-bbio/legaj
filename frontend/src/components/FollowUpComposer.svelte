<script lang="ts">
  /**
   * One due follow-up and its draft (R27-R29, R73): Write opens the draft in
   * place, at the full width of the list, never in a side panel or a dialog.
   * The draft opens in the user's mail client, where they press Send; LeGaJ
   * then asks "Sent?" and logs the answer. The job page opens it with the
   * draft already showing (Pipeline's Follow up lands there).
   */
  import { onMount, untrack } from 'svelte';

  import type { DueView } from '../lib/api';
  import { type FollowupSession, followupKey, followupLabel, followupName } from '../lib/followups.svelte';
  import { mailClient, mailClientInfo } from '../lib/stores/mailClient';

  let { session, due, open = false }: { session: FollowupSession; due: DueView; open?: boolean } = $props();

  const key = $derived(followupKey(due));
  const draft = $derived(session.drafts[key]);
  const action = $derived(mailClientInfo($mailClient).action);

  onMount(() => {
    if (untrack(() => open)) void session.show(untrack(() => due));
  });

  const when = (iso: string): string =>
    new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
  const plural = (n: number, word: string): string => `${n} ${word}${n === 1 ? '' : 's'}`;
</script>

<article class="card item" aria-label="{followupLabel(due.kind)}: {followupName(due)}">
  <div class="head">
    <p>
      <strong>{followupLabel(due.kind)}: {followupName(due)}</strong>
      <span class="muted">{due.role}</span>
    </p>
    <p class="muted">
      {#if due.kind === 'thank_you'}
        Interview ended {when(due.dueSince)}{due.interviewer ? ` · ${due.interviewer}` : ''}
      {:else}
        Applied {plural(due.daysSince, 'day')} ago
      {/if}
    </p>
  </div>

  {#if session.opened[key]}
    <div class="sent" role="group" aria-label="Sent?">
      <span>Sent?</span>
      <button type="button" disabled={session.busy} onclick={() => session.log(due, 'sent')}>Sent</button>
      <button type="button" class="secondary" disabled={session.busy} onclick={() => session.notYet(due)}>Not yet</button>
      <button type="button" class="secondary" disabled={session.busy} onclick={() => session.log(due, 'skipped')}
        >Skip it</button
      >
    </div>
  {/if}

  <div class="actions">
    <button type="button" class="secondary" aria-expanded={!!session.editing[key]} onclick={() => session.toggle(due)}>
      {session.editing[key] ? 'Hide draft' : 'Write'}
    </button>
    {#if !session.opened[key]}
      <button type="button" class="secondary" disabled={session.busy} onclick={() => session.log(due, 'skipped')}
        >Skip</button
      >
    {/if}
  </div>

  {#if session.editing[key] && draft}
    <div class="draft">
      <label class="field">
        <span>To (optional for web mail)</span>
        <input type="email" autocomplete="off" bind:value={draft.to} onchange={() => session.save(key)} />
      </label>
      <label class="field">
        <span>Subject</span>
        <input autocomplete="off" type="text" bind:value={draft.subject} onchange={() => session.save(key)} />
      </label>
      <label class="field">
        <span>Message</span>
        <textarea autocomplete="off" rows="9" bind:value={draft.body} onchange={() => session.save(key)}></textarea>
      </label>
      {#each draft.problems as p, i (i)}<p class="error">{p}</p>{/each}
      {#each draft.warnings as w, i (i)}<p class="warning">{w}</p>{/each}
      <div class="actions">
        <button type="button" disabled={session.busy || draft.problems.length > 0} onclick={() => session.openOne(due)}>
          {action}
        </button>
      </div>
    </div>
  {/if}

  {#if session.errors[key]}<p class="error" role="alert">{session.errors[key]}</p>{/if}
</article>

<style>
  .item {
    display: grid;
    gap: 0.5rem;
    margin-bottom: 0.75rem;
  }
  .head p {
    margin: 0;
  }
  .actions,
  .sent {
    display: flex;
    gap: 0.5rem;
    align-items: center;
  }
  .sent {
    padding: 0.4rem 0.6rem;
    border-radius: 6px;
    background: var(--accent-soft);
  }
  .draft {
    display: grid;
    gap: 0.5rem;
  }
  .warning {
    color: var(--muted);
  }
</style>
