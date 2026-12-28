<script lang="ts">
  /**
   * Actions on exactly the selected rows (R12, R53): Move to any stage
   * (R49), Generate letters, Approve all, Open postings and Delete with
   * Undo (R13). Each acts on the rows it applies to and says what it did.
   * Beside Generate letters, the Skip review switch (R99), the same setting
   * as Settings'.
   */
  import { untrack } from 'svelte';

  import { api, type ApplicationRow, type DeleteResult } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { STAGES } from '../lib/stages';

  interface Props {
    /** The selected rows, in table order (R12). */
    rows: readonly ApplicationRow[];
    ondeleted: (result: DeleteResult) => void;
    /** Queue cover letters for these rows (R23). */
    ongenerate: (ids: number[]) => void;
    /** The Skip review setting (R99); undefined until it's known, and no switch shows. */
    skipReview?: boolean | undefined;
    /** Saves Skip review on or off. */
    onskipreview?: (on: boolean) => Promise<void> | void;
  }

  let { rows, ondeleted, ongenerate, skipReview, onskipreview }: Props = $props();

  const ids = $derived(rows.map((r) => r.id));
  // Drafts waiting among the selection: what Approve all approves.
  const drafts = $derived(rows.filter((r) => r.draftWaiting));
  // Only web links are opened (R33); the backend checks again.
  const isWebLink = (url: string): boolean => /^https?:\/\//i.test(url.trim());
  const postings = $derived(rows.filter((r) => isWebLink(r.url)));

  let target = $state('applied');
  let busy = $state(false);
  let message = $state('');
  // Rows an action skipped or failed on, with the reason.
  let problems = $state<string[]>([]);
  // Open postings asks first (R53).
  let asking = $state(false);

  // A result belongs to the selection it was made for: when the selection
  // changes, forget it (R12).
  let shownFor = '';
  $effect(() => {
    const key = [...ids].sort((a, b) => a - b).join(',');
    if (key !== shownFor) {
      shownFor = key;
      untrack(() => {
        problems = [];
        message = '';
        asking = false;
      });
    }
  });

  const plural = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`;
  const nameOf = (id: number): string => {
    const r = rows.find((x) => x.id === id);
    return r ? r.company || r.role || 'Untitled' : 'Untitled';
  };

  /** Runs one action with the bar busy, its result replacing the last. */
  async function act(action: () => Promise<void>): Promise<void> {
    busy = true;
    asking = false;
    message = '';
    problems = [];
    try {
      await action();
    } catch (err) {
      message = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  const move = (): Promise<void> =>
    act(async () => {
      const r = await api.setStage([...ids], target);
      message = `${r.changed.length} moved.`;
      problems = r.skipped.map((s) => s.reason);
    });

  const approve = (): Promise<void> =>
    act(async () => {
      const r = await api.approveAll(drafts.map((d) => d.id));
      message = `Approved ${plural(r.approved.length, 'letter', 'letters')}.`;
      problems = r.failed.map((f) => `${nameOf(f.appId)}: ${f.reason}`);
    });

  const openPostings = (): Promise<void> =>
    act(async () => {
      const skipped = rows.length - postings.length;
      let opened = 0;
      const failed: string[] = [];
      // One at a time, in table order, so the browser opens them in order.
      for (const r of postings) {
        try {
          await api.openPosting(r.id);
          opened++;
        } catch (err) {
          failed.push(`${nameOf(r.id)}: ${errorMessage(err)}`);
        }
      }
      message = `Opened ${plural(opened, 'posting', 'postings')}.`;
      if (skipped > 0) message += ` ${plural(skipped, 'row has', 'rows have')} no web link.`;
      problems = failed;
    });

  const remove = (): Promise<void> =>
    act(async () => {
      ondeleted(await api.deleteApplications([...ids]));
    });
</script>

<div class="bulk" role="toolbar" aria-label="Selected applications">
  <b>{ids.length} selected</b>
  <label class="inline">
    <span>Move selected to</span>
    <select bind:value={target}>
      {#each STAGES as s (s.id)}
        <option value={s.id}>{s.label}</option>
      {/each}
    </select>
  </label>
  <button type="button" disabled={busy} onclick={move}>Move</button>
  <button type="button" class="secondary" disabled={busy} onclick={() => ongenerate([...ids])}>Generate letters</button>
  {#if skipReview !== undefined}
    <label class="inline switch">
      <input type="checkbox" role="switch" checked={skipReview} onchange={(e) => onskipreview?.(e.currentTarget.checked)} />
      <span>Skip review</span>
    </label>
  {/if}
  {#if drafts.length > 0}
    <button type="button" class="secondary" disabled={busy} onclick={approve}>Approve all ({drafts.length})</button>
  {/if}
  {#if postings.length > 0}
    <button type="button" class="secondary" disabled={busy} aria-expanded={asking} onclick={() => (asking = !asking)}>
      Open postings
    </button>
  {/if}
  <button type="button" class="danger delete" disabled={busy} onclick={remove}>Delete</button>
</div>
{#if asking}
  <div class="confirm" role="group" aria-label="Open postings">
    <span>Open {plural(postings.length, 'posting', 'postings')} in your browser?</span>
    <button type="button" onclick={openPostings}>Open</button>
    <button type="button" class="secondary" onclick={() => (asking = false)}>Cancel</button>
  </div>
{/if}
{#if message}<p class="muted message" role="status">{message}</p>{/if}
{#if problems.length > 0}
  <div class="problems">
    <ul>
      {#each problems as p, i (i)}<li>{p}</li>{/each}
    </ul>
  </div>
{/if}

<style>
  .bulk {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    flex-wrap: wrap;
    padding: 0.5rem 0.75rem;
    margin-bottom: 0.5rem;
    border-radius: 8px;
    background: var(--accent-soft);
  }
  .inline {
    display: flex;
    align-items: center;
    gap: 0.4rem;
  }
  .delete {
    margin-left: auto;
  }
  .confirm {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    flex-wrap: wrap;
    margin: 0 0 0.5rem;
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--border);
    border-radius: 8px;
  }
  .message {
    margin: 0 0 0.5rem;
  }
  .problems {
    margin: 0 0 0.5rem;
    color: var(--danger);
  }
  .problems ul {
    margin: 0 0 0.4rem;
  }
</style>
