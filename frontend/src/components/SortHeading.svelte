<script lang="ts">
  /**
   * A heading that sorts its column (R111): a click sorts by it, another
   * reverses it. Only the sorted column has a mark, a faint triangle
   * pointing the way it runs, and aria-sort says the same.
   */
  import type { Sort, SortColumn } from '../lib/sortRows';

  interface Props {
    column: SortColumn;
    label: string;
    sort: Sort;
    onsort: (column: SortColumn) => void;
  }

  let { column, label, sort, onsort }: Props = $props();

  const sorted = $derived(sort.column === column);
</script>

<span
  role="columnheader"
  class="col-{column}"
  aria-sort={sorted ? (sort.descending ? 'descending' : 'ascending') : undefined}
>
  <button type="button" onclick={() => onsort(column)}>
    {label}
    {#if sorted}
      <svg viewBox="0 0 10 8" aria-hidden="true" focusable="false">
        <path d={sort.descending ? 'M0 1H10L5 8Z' : 'M0 7H10L5 0Z'} />
      </svg>
    {/if}
  </button>
</span>

<style>
  span {
    min-width: 0;
  }
  button {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    max-width: 100%;
    padding: 0.25rem 0;
    border: 0;
    border-radius: 2px;
    background: none;
    color: inherit;
    font: inherit;
  }
  button:hover {
    color: var(--text);
  }
  button:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  svg {
    flex: none;
    width: 0.6rem;
    height: 0.5rem;
    fill: var(--muted);
    opacity: 0.55;
  }
</style>
