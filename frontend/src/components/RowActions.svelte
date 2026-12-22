<script lang="ts">
  /**
   * A row's other actions behind one ⋯ button, so the Actions column fits
   * the window (R46, R48). The panel is fixed to the window, so the table's
   * clipping never cuts it off; it closes on Escape, a click elsewhere, a
   * scroll, or once an action runs. The materials choice (R26) sits here
   * until the job page's Details takes it (item 29, D69).
   */
  import type { ApplicationRow } from '../lib/api';
  import type { RowAction } from '../lib/actions';
  import MaterialsChoice from './MaterialsChoice.svelte';

  interface Props {
    row: ApplicationRow;
    actions: readonly RowAction[];
    onerror: (message: string) => void;
  }

  let { row, actions, onerror }: Props = $props();

  let open = $state(false);
  let trigger = $state<HTMLButtonElement | null>(null);
  let panel = $state<HTMLDivElement | null>(null);
  let pos = $state({ top: 0, right: 0 });

  const name = $derived(row.company || row.role || 'row');

  function toggle(): void {
    if (open) {
      open = false;
      return;
    }
    if (trigger) {
      const r = trigger.getBoundingClientRect();
      pos = { top: r.bottom + 4, right: Math.max(8, document.documentElement.clientWidth - r.right) };
    }
    open = true;
  }

  function run(action: RowAction): void {
    open = false;
    action.run();
  }

  $effect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent): void => {
      if (e.key !== 'Escape') return;
      open = false;
      trigger?.focus();
    };
    const onDown = (e: PointerEvent): void => {
      const t = e.target;
      if (t instanceof Node && (panel?.contains(t) || trigger?.contains(t))) return;
      open = false;
    };
    const onMove = (): void => {
      open = false;
    };
    document.addEventListener('keydown', onKey);
    document.addEventListener('pointerdown', onDown, true);
    window.addEventListener('scroll', onMove, true);
    window.addEventListener('resize', onMove);
    return () => {
      document.removeEventListener('keydown', onKey);
      document.removeEventListener('pointerdown', onDown, true);
      window.removeEventListener('scroll', onMove, true);
      window.removeEventListener('resize', onMove);
    };
  });
</script>

<button
  bind:this={trigger}
  type="button"
  class="more"
  aria-label="Actions for {name}"
  aria-expanded={open}
  aria-controls="row-actions-{row.id}"
  onclick={toggle}>⋯</button
>
{#if open}
  <div
    bind:this={panel}
    id="row-actions-{row.id}"
    class="panel"
    role="group"
    aria-label="Actions for {name}"
    style:top="{pos.top}px"
    style:right="{pos.right}px"
  >
    {#each actions as action (action.label)}
      <button type="button" onclick={() => run(action)}>{action.label}</button>
    {/each}
    <label class="materials">
      <span>Materials</span>
      <MaterialsChoice {row} {onerror} />
    </label>
  </div>
{/if}

<style>
  .more {
    padding: 0 0.5rem;
    border: 1px solid transparent;
    border-radius: 6px;
    background: none;
    color: var(--text);
    font: inherit;
    font-weight: 700;
    line-height: 1.6;
    cursor: pointer;
  }
  .more:hover,
  .more[aria-expanded='true'] {
    border-color: var(--border);
    background: var(--hover);
  }
  .panel {
    position: fixed;
    z-index: 20;
    display: flex;
    flex-direction: column;
    min-width: 11rem;
    padding: 0.35rem;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--surface);
    box-shadow: 0 6px 18px rgb(0 0 0 / 0.18);
  }
  .panel button {
    padding: 0.4rem 0.6rem;
    border: 0;
    border-radius: 5px;
    background: none;
    color: var(--text);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .panel button:hover {
    background: var(--hover);
  }
  .materials {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    margin-top: 0.25rem;
    padding: 0.4rem 0.6rem 0.2rem;
    border-top: 1px solid var(--border);
    color: var(--muted);
  }
</style>
