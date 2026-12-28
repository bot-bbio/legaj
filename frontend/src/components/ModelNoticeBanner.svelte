<script lang="ts">
  /**
   * Says once that Gemini stopped offering a model LeGaJ used (R68). LeGaJ
   * has already moved on to the next model on its list; OK clears the notice
   * in Go, so it isn't shown again.
   */
  import { api } from '../lib/api';
  import { modelNoticeStore } from '../lib/stores/modelNotice';

  let dismissed = $state(false);

  const gone = $derived($modelNoticeStore.status === 'ready' ? $modelNoticeStore.data : []);

  // A new notice (another model went) shows again after an earlier OK.
  $effect(() => {
    if (gone.length === 0) dismissed = false;
  });

  function names(ids: readonly string[]): string {
    if (ids.length <= 1) return ids.join('');
    return `${ids.slice(0, -1).join(', ')} and ${ids[ids.length - 1]}`;
  }

  async function dismiss(): Promise<void> {
    try {
      await api.dismissModelNotice();
      dismissed = true;
    } catch {
      // Kept on screen: the notice is still stored, and hiding it would lose it.
    }
  }
</script>

{#if gone.length > 0 && !dismissed}
  <div class="banner" role="status">
    <span>Gemini no longer offers {names(gone)}, so LeGaJ moved on to the next model on its list.</span>
    <button type="button" onclick={() => void dismiss()}>OK</button>
  </div>
{/if}

<style>
  .banner {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.5rem 1rem;
    background: var(--accent-soft);
    border-bottom: 1px solid var(--border);
  }
  .banner span {
    margin-right: auto;
  }
</style>
