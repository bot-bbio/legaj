<script lang="ts">
  /** Actions on exactly the selected IDs (R12, R13). */
  import { untrack } from 'svelte';

  import { api, type DeleteResult } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { STAGES } from '../lib/stages';

  interface Props {
    ids: number[];
    ondeleted: (result: DeleteResult) => void;
    /** Queue cover letters for the selected rows (R23). */
    ongenerate?: (ids: number[]) => void;
  }

  let { ids, ondeleted, ongenerate }: Props = $props();

  let target = $state('applied');
  let busy = $state(false);
  let message = $state('');
  // Rows the move skipped (e.g. deleted meanwhile), with the reason.
  let problems = $state<string[]>([]);

  // A result belongs to the selection it was made for: when the selection
  // changes, forget it (R12). Any stage can be picked for any row (R49).
  let shownFor = '';
  $effect(() => {
    const key = [...ids].sort((a, b) => a - b).join(',');
    if (key !== shownFor) {
      shownFor = key;
      untrack(() => {
        problems = [];
        message = '';
      });
    }
  });

  async function move(): Promise<void> {
    busy = true;
    message = '';
    problems = [];
    try {
      const r = await api.setStage([...ids], target);
      message = `${r.changed.length} moved.`;
      problems = r.skipped.map((s) => s.reason);
    } catch (err) {
      message = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function remove(): Promise<void> {
    busy = true;
    message = '';
    problems = [];
    try {
      ondeleted(await api.deleteApplications([...ids]));
    } catch (err) {
      message = errorMessage(err);
    } finally {
      busy = false;
    }
  }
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
  {#if ongenerate}
    <button type="button" class="secondary" disabled={busy} onclick={() => ongenerate([...ids])}>Generate letters</button>
  {/if}
  <button type="button" class="danger" disabled={busy} onclick={remove}>Delete</button>
  {#if message}<span class="muted">{message}</span>{/if}
</div>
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
    gap: 0.75rem;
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
  .problems {
    margin: 0 0 0.5rem;
    color: var(--danger);
  }
  .problems ul {
    margin: 0 0 0.4rem;
  }
</style>
