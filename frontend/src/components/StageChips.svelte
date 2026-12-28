<script lang="ts">
  /**
   * The Pipeline's filter chips (R47): All, one per stage with its count,
   * and "Waiting for review". One chip is on at a time; All by default.
   */
  import { STAGES } from '../lib/stages';
  import type { RowFilter } from '../lib/selection';

  interface Props {
    /** Live rows per stage id. */
    counts: Readonly<Record<string, number>>;
    total: number;
    /** Rows with a letter waiting for review. */
    waiting: number;
    filter: RowFilter;
    onchange: (next: Pick<RowFilter, 'stage' | 'waiting'>) => void;
  }

  let { counts, total, waiting, filter, onchange }: Props = $props();

  const isAll = $derived(filter.stage === 'all' && !filter.waiting);
</script>

<div class="chips" role="group" aria-label="Show">
  <button type="button" class="chip" aria-pressed={isAll} onclick={() => onchange({ stage: 'all', waiting: false })}>
    All <span class="n">{total}</span>
  </button>
  {#each STAGES as s (s.id)}
    <button
      type="button"
      class="chip stage-{s.id}"
      aria-pressed={!filter.waiting && filter.stage === s.id}
      onclick={() => onchange({ stage: s.id, waiting: false })}
    >
      {s.label} <span class="n">{counts[s.id] ?? 0}</span>
    </button>
  {/each}
  <button
    type="button"
    class="chip waiting"
    aria-pressed={filter.waiting}
    onclick={() => onchange({ stage: 'all', waiting: true })}
  >
    Waiting for review <span class="n">{waiting}</span>
  </button>
</div>

<style>
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
    margin-bottom: 0.75rem;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.25rem 0.7rem;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--surface);
    color: var(--text);
    font: inherit;
    font-size: 0.9em;
    cursor: pointer;
  }
  .chip:hover {
    background: var(--hover);
  }
  .chip[aria-pressed='true'] {
    border-color: var(--accent);
    background: var(--accent);
    color: var(--on-accent);
  }
  .chip[aria-pressed='true'] .n {
    color: inherit;
  }
  .n {
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .waiting {
    margin-left: 0.6rem;
  }
</style>
