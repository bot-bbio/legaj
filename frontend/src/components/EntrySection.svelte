<script lang="ts">
  /**
   * One kind of entry on Profile › Experiences (R113): its name, how many
   * there may be, and the button that adds one, over the entries' rows.
   */
  import type { Snippet } from 'svelte';

  interface Props {
    title: string;
    /** The add button's words ("Add a job"). */
    add: string;
    onadd: () => void;
    /** At the limit: nothing more can be added. */
    full?: boolean;
    /** How many of how many, where there's a limit. */
    count?: string;
    children: Snippet;
  }

  let { title, add, onadd, full = false, count = '', children }: Props = $props();
</script>

<section>
  <header>
    <h2>{title}</h2>
    {#if count}<span class="muted">{count}</span>{/if}
    <button type="button" class="secondary" disabled={full} onclick={onadd}>{add}</button>
  </header>
  {@render children()}
</section>

<style>
  section {
    margin-bottom: 2rem;
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding-bottom: 0.5rem;
    border-bottom: 1px solid var(--border);
  }
  h2 {
    margin: 0 auto 0 0;
    font-size: 1.25rem;
  }
</style>
