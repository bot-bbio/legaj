<script lang="ts">
  import About from '../components/About.svelte';
  import ModelsSetting from '../components/ModelsSetting.svelte';
  import SaveFolderPicker from '../components/SaveFolderPicker.svelte';
  import { api, type Settings } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { clipStore } from '../lib/stores/clip';
  import { openWizard } from '../lib/stores/onboarding';
  import { settingsStore } from '../lib/stores/settings';
  import { APPEARANCES, applyAppearance, toAppearance, type Appearance } from '../lib/theme';
  import Bookmarklet from './Onboarding/Bookmarklet.svelte';

  // The form edits a draft. Until the user changes something it follows the
  // store, so a change made elsewhere shows up here at once (R3).
  let draft = $state<Settings | null>(null);
  let dirty = $state(false);
  let saving = $state(false);
  let saveError = $state('');
  let saved = $state(false);

  $effect(() => {
    const s = $settingsStore;
    if (s.status === 'ready' && !dirty) draft = { ...s.data.settings };
  });

  // Appearance shows the moment it's chosen and saves on its own (R76). An
  // unsaved edit under Preferences keeps its value, and takes the new mode
  // along when it's saved.
  let chosen = $state<Appearance | null>(null);
  const appearance = $derived(
    chosen ?? ($settingsStore.status === 'ready' ? toAppearance($settingsStore.data.settings.appearance) : 'system'),
  );
  let appearanceBusy = $state(false);
  let appearanceError = $state('');

  async function chooseAppearance(next: Appearance): Promise<void> {
    if ($settingsStore.status !== 'ready') return;
    const saved = $settingsStore.data.settings;
    chosen = next;
    appearanceBusy = true;
    appearanceError = '';
    applyAppearance(next);
    try {
      await api.saveSettings({ ...saved, appearance: next });
      if (draft) draft = { ...draft, appearance: next };
    } catch (err) {
      appearanceError = errorMessage(err);
      chosen = null;
      applyAppearance(saved.appearance);
    } finally {
      appearanceBusy = false;
    }
  }

  // Opens by itself when the port moved: the banner leads here (R18).
  let reinstalling = $state(false);
  const showInstall = $derived(reinstalling || ($clipStore.status === 'ready' && $clipStore.data.needsReinstall));

  async function saveSettings(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!draft) return;
    saving = true;
    saveError = '';
    saved = false;
    try {
      const view = await api.saveSettings({ ...draft });
      draft = { ...view.settings };
      dirty = false;
      saved = true;
    } catch (err) {
      saveError = errorMessage(err);
    } finally {
      saving = false;
    }
  }

  // The API key never lives in component state longer than one submit (R4).
  let keyInput = $state('');
  let keyBusy = $state(false);
  let keyError = $state('');
  let confirmRemove = $state(false);

  async function saveKey(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const key = keyInput;
    keyInput = '';
    keyBusy = true;
    keyError = '';
    try {
      await api.saveApiKey(key);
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
</script>

<h1>Settings</h1>

{#if $settingsStore.status === 'loading'}
  <p class="muted">Loading…</p>
{:else if $settingsStore.status === 'error'}
  <p class="error">{$settingsStore.message}</p>
{:else}
  {@const key = $settingsStore.data.key}
  <section>
    <h2>Gemini API key</h2>
    <p>
      {#if key.saved}
        Saved in Windows Credential Manager: <span class="mask">{key.masked}</span>
      {:else}
        No key saved. LeGaJ needs one to write letters and answers.
      {/if}
    </p>
    <form autocomplete="off" class="row" onsubmit={saveKey}>
      <label class="grow">
        <span>New API key</span>
        <input type="password" autocomplete="off" spellcheck="false" bind:value={keyInput} disabled={keyBusy} />
      </label>
      <button type="submit" disabled={keyBusy || keyInput.trim() === ''}>{key.saved ? 'Replace key' : 'Save key'}</button>
    </form>
    {#if key.saved}
      {#if confirmRemove}
        <p class="row">
          Remove the key? LeGaJ can’t generate anything until you add one again.
          <button type="button" class="danger" onclick={removeKey}>Yes, remove</button>
          <button type="button" class="secondary" onclick={() => (confirmRemove = false)}>Cancel</button>
        </p>
      {:else}
        <p><button type="button" class="secondary" disabled={keyBusy} onclick={() => (confirmRemove = true)}>Remove key</button></p>
      {/if}
    {/if}
    {#if keyError}<p class="error" role="alert">{keyError}</p>{/if}
  </section>

  <section>
    <h2>Models</h2>
    <!-- A new key may list other models: read them again (R67). -->
    {#key key.masked}
      <ModelsSetting
        settings={$settingsStore.data.settings}
        onsaved={(s) => {
          if (draft) draft = { ...draft, models: s.models };
        }}
      />
    {/key}
  </section>

  <section>
    <h2>Save folder</h2>
    <SaveFolderPicker confirmLabel="Move LeGaJ’s files here" />
    <p class="muted hint">Changing it moves the letters and resume copies LeGaJ keeps; your own files stay where they are.</p>
    <p><button type="button" class="secondary" disabled={folderBusy} onclick={showFolder}>Show in Explorer</button></p>
    {#if folderError}<p class="error" role="alert">{folderError}</p>{/if}
  </section>

  <section>
    <h2>Browser clipper</h2>
    {#if showInstall}
      <Bookmarklet />
    {:else}
      <p>The clipper is a bookmark that saves job postings from your browser to your Pipeline.</p>
      <p><button type="button" class="secondary" onclick={() => (reinstalling = true)}>Reinstall bookmarklet</button></p>
    {/if}
  </section>

  <section>
    <h2>Appearance</h2>
    <fieldset class="modes" disabled={appearanceBusy}>
      <legend>Colours</legend>
      {#each APPEARANCES as a (a.id)}
        <label class="check">
          <input
            type="radio"
            name="appearance"
            value={a.id}
            checked={appearance === a.id}
            onchange={() => void chooseAppearance(a.id)}
          />
          <span>{a.label}</span>
        </label>
      {/each}
    </fieldset>
    <p class="muted hint">System follows Windows' light or dark mode.</p>
    {#if appearanceError}<p class="error" role="alert">{appearanceError}</p>{/if}
  </section>

  {#if draft}
    <section>
      <h2>Preferences</h2>
      <form autocomplete="off" class="grid" onsubmit={saveSettings} oninput={() => ((dirty = true), (saved = false))}>
        <label>
          <span>Default materials for new applications</span>
          <select bind:value={draft.defaultMaterials} onchange={() => (dirty = true)}>
            <option value="letter">Cover letter</option>
            <option value="answers">Form answers</option>
            <option value="both">Both</option>
          </select>
        </label>
        <label>
          <span>Follow up after (days)</span>
          <input autocomplete="off" type="number" min="1" max="60" bind:value={draft.followUpDays} />
        </label>
        <label class="check">
          <input type="checkbox" bind:checked={draft.skipReview} onchange={() => (dirty = true)} />
          <span>Skip review: make PDFs straight away when generating in bulk</span>
        </label>
        <label class="check">
          <input type="checkbox" bind:checked={draft.updateCheck} onchange={() => (dirty = true)} />
          <span>Check GitHub for new versions</span>
        </label>
        <label class="check">
          <input type="checkbox" bind:checked={draft.startWithWindows} onchange={() => (dirty = true)} />
          <span>Start LeGaJ with Windows (so the clipper works right after you sign in)</span>
        </label>
        <p class="row">
          <button type="submit" disabled={!dirty || saving}>Save settings</button>
          {#if saved}<span class="muted">Saved.</span>{/if}
        </p>
        {#if saveError}<p class="error" role="alert">{saveError}</p>{/if}
      </form>
    </section>
  {/if}
{/if}

<section>
  <h2>Setup</h2>
  <p class="muted">Go through the setup steps again: key, save folder, resume, profile, letter style and clipper.</p>
  <p><button type="button" class="secondary" onclick={() => openWizard()}>Run setup again</button></p>
</section>

<About />

<style>
  section {
    max-width: 44rem;
    margin-bottom: 2rem;
    padding: 1.25rem 1.5rem;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 10px;
  }
  h2 {
    margin: 0 0 0.75rem;
    font-size: 1.1rem;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
  }
  label.check {
    flex-direction: row;
    align-items: center;
    gap: 0.5rem;
  }
  .grid {
    display: flex;
    flex-direction: column;
    gap: 0.9rem;
  }
  .row {
    display: flex;
    align-items: flex-end;
    gap: 0.75rem;
    flex-wrap: wrap;
  }
  .grow {
    flex: 1;
  }
  input[type='password'],
  input[type='number'],
  select {
    font: inherit;
    padding: 0.45rem 0.6rem;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--bg);
    color: var(--text);
  }
  input[type='number'] {
    width: 6rem;
  }
  fieldset.modes {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem 1.5rem;
    margin: 0;
    padding: 0;
    border: 0;
  }
  fieldset.modes legend {
    width: 100%;
    margin-bottom: 0.5rem;
    padding: 0;
  }
  .hint {
    margin: 0.6rem 0 0;
  }
  button {
    font: inherit;
    padding: 0.45rem 0.9rem;
    border-radius: 6px;
    border: 1px solid var(--accent);
    background: var(--accent);
    color: var(--on-accent);
    cursor: pointer;
  }
  button.secondary {
    background: transparent;
    color: var(--text);
    border-color: var(--border);
  }
  button.danger {
    background: var(--danger);
    border-color: var(--danger);
    color: var(--on-danger);
  }
  button:disabled {
    opacity: 0.55;
    cursor: default;
  }
  .mask {
    font-family: Consolas, monospace;
  }
  .muted {
    color: var(--muted);
  }
  .error {
    color: var(--danger);
  }
</style>
