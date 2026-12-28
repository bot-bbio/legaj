<script lang="ts">
  /**
   * Settings, in two tabs (R80, R112). Both stay mounted and one is hidden,
   * so an unsaved preference survives a look at the other tab.
   */
  import { onDestroy, tick } from 'svelte';

  import About from '../components/About.svelte';
  import SubTabs from '../components/SubTabs.svelte';
  import type { Settings } from '../lib/api';
  import { settingsStore } from '../lib/stores/settings';
  import {
    clearSettingsIntent,
    SETTINGS_PARTS,
    SETTINGS_TABS,
    settingsIntent,
    type SettingsPart,
    type SettingsTab,
  } from '../lib/stores/settingsIntent';
  import Basic from './Settings/Basic.svelte';
  import Logistics from './Settings/Logistics.svelte';

  let tab = $state<SettingsTab>('basic');

  // The preferences are edited as a draft. Until the user changes something
  // it follows the store, so a change made elsewhere shows here at once (R3).
  let draft = $state<Settings | null>(null);
  let dirty = $state(false);

  $effect(() => {
    const s = $settingsStore;
    if (s.status === 'ready' && !dirty) draft = { ...s.data.settings };
  });

  // A link from elsewhere names a part: its tab opens, and once the settings
  // are on screen the page scrolls to it.
  $effect(() => {
    const part = $settingsIntent;
    if (part === null) return;
    tab = SETTINGS_PARTS[part];
    if ($settingsStore.status !== 'loading') void show(part);
  });
  onDestroy(clearSettingsIntent);

  async function show(part: SettingsPart): Promise<void> {
    clearSettingsIntent();
    await tick();
    document.getElementById(`settings-${part}`)?.scrollIntoView({ block: 'start' });
    document.getElementById(`settings-${part}-title`)?.focus({ preventScroll: true });
  }
</script>

<h1>Settings</h1>

<SubTabs tabs={SETTINGS_TABS} selected={tab} name="settings" label="Settings" onselect={(id) => (tab = id)} />

<div role="tabpanel" id="settings-panel" aria-labelledby="settings-tab-{tab}">
  {#if $settingsStore.status === 'loading'}
    <p class="muted">Loading…</p>
  {:else if $settingsStore.status === 'error'}
    <p class="error">{$settingsStore.message}</p>
  {/if}

  <div hidden={tab !== 'basic'}>
    <Basic bind:draft bind:dirty ready={$settingsStore.status === 'ready'} />
  </div>
  {#if $settingsStore.status === 'ready'}
    <div hidden={tab !== 'logistics'}>
      <Logistics
        view={$settingsStore.data}
        active={tab === 'logistics'}
        onmodels={(s) => {
          if (draft) draft = { ...draft, models: s.models };
        }}
      />
    </div>
  {/if}
</div>

<About />
