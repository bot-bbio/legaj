<script lang="ts" generics="T extends { id: number }">
  /**
   * A table that renders only the rows in view, plus a small overscan, inside
   * a full-height spacer (R17, C12). 1,000 rows keep about 40 row nodes in
   * the DOM.
   */
  import { untrack, type Snippet } from 'svelte';

  interface Props {
    rows: readonly T[];
    label: string;
    header: Snippet;
    row: Snippet<[T]>;
    rowHeight?: number;
    height?: number;
    overscan?: number;
    /** When set, the table scrolls once so this row is in view, then calls onscrolled. */
    scrollToId?: number | null;
    onscrolled?: () => void;
    /** A click, or Enter, on a row (R47): the handler decides what its target means. */
    onrowclick?: (row: T, target: EventTarget | null) => void;
    /** The row shown as chosen (R58's Files): it has aria-selected, the others say they aren't. */
    selectedId?: number | null;
    /** Where the table opens scrolled to; with onscrolltop, a view that comes back returns there (R50). */
    initialScrollTop?: number;
    onscrolltop?: (top: number) => void;
    /** The order the rows are in: a new one shows the table from the top (R111). */
    order?: string;
  }

  let {
    rows,
    label,
    header,
    row,
    rowHeight = 36,
    height = 560,
    overscan = 8,
    scrollToId = null,
    onscrolled,
    onrowclick,
    selectedId = null,
    initialScrollTop = 0,
    onscrolltop,
    order = '',
  }: Props = $props();

  let scrollTop = $state(0);
  let viewport = $state<HTMLDivElement | null>(null);

  // Runs when scrollToId changes, never on later row changes: a refresh
  // must not yank the user back to a row they already moved away from.
  $effect(() => {
    const id = scrollToId;
    const el = viewport;
    if (id === null || !el) return;
    untrack(() => {
      const index = rows.findIndex((r) => r.id === id);
      if (index < 0) return;
      // Put the row a couple of lines below the top edge.
      const top = Math.max(0, (index - 2) * rowHeight);
      el.scrollTop = top;
      scrollTop = top;
      onscrolled?.();
    });
  });
  // Once, when the viewport first exists: a view coming back opens where it was.
  let restored = false;
  $effect(() => {
    const el = viewport;
    if (!el || restored) return;
    restored = true;
    const top = untrack(() => initialScrollTop);
    if (top > 0) {
      el.scrollTop = top;
      scrollTop = el.scrollTop;
    }
  });

  // Only a new order: opening, or a change to the rows, leaves the scroll be.
  let shownOrder = untrack(() => order);
  $effect(() => {
    if (order === shownOrder) return;
    shownOrder = order;
    untrack(() => {
      if (viewport) viewport.scrollTop = 0;
      scrollTop = 0;
      onscrolltop?.(0);
    });
  });

  const start = $derived(Math.max(0, Math.floor(scrollTop / rowHeight) - overscan));
  const end = $derived(Math.min(rows.length, Math.ceil((scrollTop + height) / rowHeight) + overscan));
  const visible = $derived(rows.slice(start, end));
</script>

<div role="table" aria-label={label} aria-rowcount={rows.length + 1} class="table">
  <div role="rowgroup" class="head">
    <div role="row" aria-rowindex={1} class="grid-row">
      {@render header()}
    </div>
  </div>
  <div
    bind:this={viewport}
    class="viewport"
    data-testid="virtual-viewport"
    style:height="{height}px"
    onscroll={(e) => {
      scrollTop = e.currentTarget.scrollTop;
      onscrolltop?.(scrollTop);
    }}
  >
    <div role="rowgroup" class="spacer" style:height="{rows.length * rowHeight}px">
      {#each visible as item, i (item.id)}
        <div
          role="row"
          aria-rowindex={start + i + 2}
          class="grid-row body-row"
          class:clickable={onrowclick !== undefined}
          aria-selected={selectedId === null ? undefined : item.id === selectedId}
          tabindex={onrowclick ? 0 : undefined}
          style:top="{(start + i) * rowHeight}px"
          style:height="{rowHeight}px"
          onclick={(e) => onrowclick?.(item, e.target)}
          onkeydown={(e) => {
            if (e.key === 'Enter') onrowclick?.(item, e.target);
          }}
        >
          {@render row(item)}
        </div>
      {/each}
    </div>
  </div>
</div>

<style>
  .table {
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--surface);
    overflow: hidden;
  }
  /* The header keeps the same gutter as the rows' scrollbar, so each
     header sits over its column (R46; V2's drifted by the scrollbar). */
  .head {
    overflow-y: hidden;
    scrollbar-gutter: stable;
    border-bottom: 1px solid var(--border);
    font-weight: 600;
    color: var(--muted);
  }
  .viewport {
    overflow-y: auto;
    scrollbar-gutter: stable;
    position: relative;
  }
  .spacer {
    position: relative;
  }
  .body-row {
    position: absolute;
    left: 0;
    right: 0;
    border-bottom: 1px solid var(--border);
  }
  .body-row:hover {
    background: var(--hover);
  }
  .clickable {
    cursor: pointer;
  }
  .clickable:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
</style>
