<script lang="ts">
  import { settingsStore } from '../lib/stores/settings';
  import { applyAppearance } from '../lib/theme';

  // The stored Appearance goes to theme.ts, which shows Daylight whatever it
  // says until night mode is on (R108). This renders once the database is
  // ready; main.ts paints first.
  $effect(() => {
    if ($settingsStore.status === 'ready') applyAppearance($settingsStore.data.settings.appearance);
  });
</script>
