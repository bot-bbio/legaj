<script lang="ts">
  /** Settings › Logistics (R112): Save folder, API key, Models. */
  import ModelsSetting from '../../components/ModelsSetting.svelte';
  import SaveFolderPicker from '../../components/SaveFolderPicker.svelte';
  import SettingRow from '../../components/SettingRow.svelte';
  import { api, type Settings, type SettingsView } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';

  let {
    view,
    active,
    onmodels,
  }: {
    view: SettingsView;
    /** Whether this tab is the one on screen. */
    active: boolean;
    /** A new model choice was saved. */
    onmodels: (s: Settings) => void;
  } = $props();

  const key = $derived(view.key);

  // The API key never lives in component state longer than one submit (R4),
  // nor past a visit to the other tab.
  let keyInput = $state('');
  let keyBusy = $state(false);
  let keyError = $state('');
  let confirmRemove = $state(false);

  $effect(() => {
    if (active) return;
    keyInput = '';
    confirmRemove = false;
  });

  async function saveKey(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const typed = keyInput;
    keyInput = '';
    keyBusy = true;
    keyError = '';
    try {
      await api.saveApiKey(typed);
    } catch (err) {
      keyError = errorMessage(err);
    } finally {
      keyBusy = false;
    }
  }

  async function removeKey(): Promise<void> {
    confirmRemove = false;
    keyBusy = true;
    keyError = '';
    try {
      await api.removeApiKey();
    } catch (err) {
      keyError = errorMessage(err);
    } finally {
      keyBusy = false;
    }
  }

  // Save folder › Show in Explorer (R80).
  let folderBusy = $state(false);
  let folderError = $state('');

  async function showFolder(): Promise<void> {
    folderBusy = true;
    folderError = '';
    try {
      await api.showSaveFolder();
    } catch (err) {
      folderError = errorMessage(err);
    } finally {
      folderBusy = false;
    }
  }
</script>

<SettingRow
  part="folder"
  title="Save folder"
  line="Where letters and resume copies go. Changing it moves the ones LeGaJ keeps; your own files stay where they are."
>
  <SaveFolderPicker confirmLabel="Move LeGaJ’s files here">
    {#snippet more()}
      <button type="button" class="secondary" disabled={folderBusy} onclick={showFolder}>Show in Explorer</button>
    {/snippet}
  </SaveFolderPicker>
  {#if folderError}<p class="error" role="alert">{folderError}</p>{/if}
</SettingRow>

<SettingRow
  part="key"
  title="API key"
  line={key.saved
    ? 'Your Gemini key, saved in Windows Credential Manager.'
    : 'No key saved. LeGaJ needs a Gemini key to write letters and answers.'}
>
  <form autocomplete="off" class="row" onsubmit={saveKey}>
    <input
      type="password"
      autocomplete="off"
      spellcheck="false"
      aria-label="New API key"
      placeholder={key.saved ? key.masked : 'Paste your key'}
      bind:value={keyInput}
      disabled={keyBusy}
    />
    <button type="submit" disabled={keyBusy || keyInput.trim() === ''}>{key.saved ? 'Replace key' : 'Save key'}</button>
    {#if key.saved && !confirmRemove}
      <button type="button" class="secondary" disabled={keyBusy} onclick={() => (confirmRemove = true)}>Remove key</button>
    {/if}
  </form>
  {#if key.saved && confirmRemove}
    <p class="row">
      Remove the key? LeGaJ can’t generate anything until you add one again.
      <button type="button" class="danger" onclick={removeKey}>Yes, remove</button>
      <button type="button" class="secondary" onclick={() => (confirmRemove = false)}>Cancel</button>
    </p>
  {/if}
  {#if keyError}<p class="error" role="alert">{keyError}</p>{/if}
</SettingRow>

<!-- A new key may list other models: read them again (R67). -->
{#key key.masked}
  <ModelsSetting settings={view.settings} onsaved={onmodels} />
{/key}

<style>
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.75rem;
  }
  input {
    width: 16rem;
  }
</style>
