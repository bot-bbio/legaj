<script lang="ts">
  /**
   * Arrange sections (R121), beside Export resume (PDF): the sections are
   * read from Go only once it's opened.
   */
  import ArrangeSections from './ArrangeSections.svelte';

  let open = $state(false);
</script>

<div class="arrange-toggle">
  <button type="button" class="secondary" aria-expanded={open} onclick={() => (open = !open)}>Arrange sections</button>
</div>
{#if open}<ArrangeSections />{/if}

<style>
  .arrange-toggle {
    margin-bottom: 0.75rem;
  }
</style>
