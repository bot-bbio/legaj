<script lang="ts">
  import { settingsStore } from '../lib/stores/settings';
  import { applyAppearance } from '../lib/theme';

  // Settings › Appearance picks the brand's mode (R76). This renders once
  // the database is ready; until then main.ts paints in last time's choice.
  $effect(() => {
    if ($settingsStore.status === 'ready') applyAppearance($settingsStore.data.settings.appearance);
  });
</script>
