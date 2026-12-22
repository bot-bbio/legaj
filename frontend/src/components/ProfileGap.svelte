<script lang="ts">
  /**
   * Go to Profile beside a letter or answers failure (R66): shown when the
   * saved profile is still too empty to write from, as Go checks it before
   * any request. `when` is the failure on screen; none, no check.
   */
  import { api } from '../lib/api';
  import { navigate } from '../lib/stores/route';

  let { when }: { when: string } = $props();

  let thin = $state(false);

  $effect(() => {
    const shown = when;
    let stale = false;
    thin = false;
    if (shown !== '') {
      void (async () => {
        try {
          const r = await api.writingReady();
          if (!stale) thin = !r.ready;
        } catch {
          // The link is a shortcut: the failure itself is already on screen.
        }
      })();
    }
    return () => {
      stale = true;
    };
  });
</script>

{#if thin}
  <p><button type="button" class="secondary" onclick={() => navigate('profile')}>Go to Profile</button></p>
{/if}
