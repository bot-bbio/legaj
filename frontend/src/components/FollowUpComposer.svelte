<script lang="ts">
  /**
   * One follow-up and its draft (R27-R29, R73, R84): Write opens the draft in
   * place, at the full width of the list, never in a side panel or a dialog.
   * The draft opens in the user's mail client, where they press Send; LeGaJ
   * then asks "Sent?" and logs the answer. The job page opens it with the
   * draft already showing (Pipeline's Follow up lands there). A kind picker
   * switches the draft to another kind's template; an edited draft asks
   * "Replace your draft?" first, inline. Guide it has Gemini rewrite the
   * draft from a premade direction or one the user types (R87), and Undo
   * puts back what the last rewrite replaced, once. While it rewrites, and
   * while Undo saves, To, Subject and Message are read-only (not disabled,
   * so focus and selection stay): each result replaces the whole draft, so
   * nothing typed meanwhile is lost to it.
   */
  import { onMount, untrack } from 'svelte';

  import type { DueView, FollowupKind } from '../lib/api';
  import {
    FOLLOWUP_KINDS,
    GUIDE_CHIPS,
    type FollowupSession,
    followupContext,
    followupKey,
    followupLabel,
    followupName,
    isKind,
    kindName,
  } from '../lib/followups.svelte';
  import { gmailAccountStore } from '../lib/stores/gmailAccount';
  import { mailClient, mailClientInfo, openAction } from '../lib/stores/mailClient';

  let { session, due, open = false }: { session: FollowupSession; due: DueView; open?: boolean } = $props();

  const key = $derived(followupKey(due));
  const draft = $derived(session.drafts[key]);
  // Gmail names the account it opens in (R107); none while it loads or if it can't be read.
  const account = $derived($gmailAccountStore.status === 'ready' ? $gmailAccountStore.data : '');
  const action = $derived(openAction(mailClientInfo($mailClient), account));
  const context = $derived(followupContext(due, session.isStarted(due)));
  const id = $props.id();

  // The kind the user picked for an edited draft, until they Replace or Cancel.
  let replacing = $state<FollowupKind | null>(null);
  let kindPicker = $state<HTMLSelectElement>();

  // Guide it (R87): the chips follow the draft's kind; custom starts from a direction.
  const chips = $derived(draft && isKind(draft.kind) ? GUIDE_CHIPS[draft.kind] : []);
  const custom = $derived(draft?.kind === 'custom');
  let direction = $state('');
  let rewriting = $state(false);
  let undoing = $state(false);
  // The fields a rewrite's or an Undo's result replaces.
  const locked = $derived(rewriting || undoing);

  async function rewrite(text: string): Promise<void> {
    if (text === '') return;
    rewriting = true;
    await session.guide(due, text);
    rewriting = false;
  }

  async function undo(): Promise<void> {
    undoing = true;
    await session.undoGuide(due);
    undoing = false;
  }

  function sendDirection(e: SubmitEvent): void {
    e.preventDefault();
    void rewrite(direction.trim());
  }

  onMount(() => {
    if (untrack(() => open)) void session.show(untrack(() => due));
  });

  /** The picker shows the draft's kind again (Cancel, or a switch that failed). */
  function restoreKind(): void {
    if (kindPicker && draft) kindPicker.value = draft.kind;
  }

  async function switchTo(kind: FollowupKind): Promise<void> {
    replacing = null;
    if (!(await session.switchKind(due, kind))) restoreKind();
  }

  async function pick(value: string): Promise<void> {
    if (!draft || !isKind(value)) return;
    if (value === draft.kind) {
      replacing = null;
      return;
    }
    if (session.isEdited(key)) {
      replacing = value;
      return;
    }
    await switchTo(value);
  }

  function keep(): void {
    replacing = null;
    restoreKind();
  }
</script>

<article class="card item" aria-label="{followupLabel(due.kind)}: {followupName(due)}">
  <div class="head">
    <p>
      <strong>{followupLabel(due.kind)}: {followupName(due)}</strong>
      <span class="muted">{due.role}</span>
    </p>
    {#if context}<p class="muted">{context}</p>{/if}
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
      <label class="field kind">
        <span>Kind</span>
        <select
          bind:this={kindPicker}
          value={draft.kind}
          disabled={session.busy}
          onchange={(e) => pick(e.currentTarget.value)}
        >
          {#each FOLLOWUP_KINDS as k (k)}<option value={k}>{kindName(k)}</option>{/each}
        </select>
      </label>
      {#if replacing}
        <div class="replace" role="group" aria-label="Replace your draft?">
          <span>Replace your draft?</span>
          <button type="button" onclick={() => replacing && switchTo(replacing)}>Replace</button>
          <button type="button" class="secondary" onclick={keep}>Cancel</button>
        </div>
      {/if}
      <label class="field">
        <span>To (optional for web mail)</span>
        <input
          type="email"
          autocomplete="off"
          bind:value={draft.to}
          readonly={locked}
          onchange={() => session.save(key)}
        />
      </label>
      <label class="field">
        <span>Subject</span>
        <input
          autocomplete="off"
          type="text"
          bind:value={draft.subject}
          readonly={locked}
          oninput={() => session.dropUndo(key)}
          onchange={() => session.save(key)}
        />
      </label>
      <label class="field">
        <span>Message</span>
        <textarea
          autocomplete="off"
          rows="9"
          bind:value={draft.body}
          readonly={locked}
          oninput={() => session.dropUndo(key)}
          onchange={() => session.save(key)}
        ></textarea>
      </label>
      {#each draft.problems as p, i (i)}<p class="error">{p}</p>{/each}
      {#each draft.warnings as w, i (i)}<p class="warning">{w}</p>{/each}
      <div class="guide" role="group" aria-label="Guide it">
        <span class="title">Guide it</span>
        {#if chips.length > 0}
          <div class="chips">
            {#each chips as c (c)}
              <button type="button" class="secondary" disabled={session.busy} onclick={() => rewrite(c)}>{c}</button>
            {/each}
          </div>
        {/if}
        <form class="direction" autocomplete="off" onsubmit={sendDirection}>
          <label class="field">
            <span>Your direction</span>
            <input
              type="text"
              maxlength="80"
              autocomplete="off"
              bind:value={direction}
              aria-describedby={custom ? `${id}-hint` : undefined}
            />
          </label>
          <button type="submit" disabled={session.busy || direction.trim() === ''}>Rewrite</button>
        </form>
        {#if custom}<p class="muted hint" id="{id}-hint">Say what the email is about.</p>{/if}
        {#if rewriting}<p class="muted" role="status">Rewriting…</p>{/if}
        {#if session.undo[key]}
          <div class="actions">
            <button type="button" class="secondary" disabled={session.busy} onclick={undo}>Undo</button>
          </div>
        {/if}
        {#if draft.model}<p class="muted">Rewritten by {draft.model}.</p>{/if}
      </div>
      <div class="actions">
        <button
          type="button"
          class="open"
          disabled={session.busy || draft.problems.length > 0}
          onclick={() => session.openOne(due)}
        >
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
  .sent,
  .replace {
    display: flex;
    gap: 0.5rem;
    align-items: center;
  }
  .sent,
  .replace {
    padding: 0.4rem 0.6rem;
    border-radius: 6px;
    background: var(--accent-soft);
  }
  .draft {
    display: grid;
    gap: 0.5rem;
  }
  .kind {
    max-width: 16rem;
  }
  /* A long Gmail address wraps inside the button (R107, R70). */
  .open {
    max-width: 100%;
    overflow-wrap: anywhere;
  }
  .guide {
    display: grid;
    gap: 0.4rem;
    padding: 0.5rem 0.6rem;
    border: 1px solid var(--border);
    border-radius: 6px;
  }
  .guide p {
    margin: 0;
  }
  .title {
    font-weight: 600;
  }
  .chips,
  .direction {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .direction {
    align-items: flex-end;
  }
  .direction .field {
    flex: 1 1 16rem;
    min-width: 0;
    max-width: 32rem;
    margin-bottom: 0;
  }
  .warning {
    color: var(--muted);
  }
</style>
