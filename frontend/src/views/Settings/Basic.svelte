<script lang="ts">
  /** Settings › Basic (R112): Preferences, Browser clipper, Setup. */
  import SettingRow from '../../components/SettingRow.svelte';
  import { api, type Settings } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';
  import { clipStore } from '../../lib/stores/clip';
  import { openWizard } from '../../lib/stores/onboarding';
  import Bookmarklet from '../Onboarding/Bookmarklet.svelte';

  let {
    draft = $bindable(),
    dirty = $bindable(),
    ready,
  }: {
    /** The preferences being edited. */
    draft: Settings | null;
    /** Whether they differ from what's saved. */
    dirty: boolean;
    /** Whether the settings have loaded. */
    ready: boolean;
  } = $props();

  let saving = $state(false);
  let saveError = $state('');
  let saved = $state(false);

  // Opens by itself when the port moved: the banner leads here (R18).
  let reinstalling = $state(false);
  const showInstall = $derived(reinstalling || ($clipStore.status === 'ready' && $clipStore.data.needsReinstall));

  async function save(e: SubmitEvent): Promise<void> {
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
</script>

{#if ready && draft}
  <SettingRow part="preferences" title="Preferences" line="Defaults for new applications.">
    <form autocomplete="off" onsubmit={save} oninput={() => ((dirty = true), (saved = false))}>
      <div class="row">
        <label class="field">
          <span>Default materials</span>
          <select bind:value={draft.defaultMaterials} onchange={() => (dirty = true)}>
            <option value="letter">Cover letter</option>
            <option value="answers">Form answers</option>
            <option value="both">Both</option>
          </select>
        </label>
        <label class="field">
          <span>Follow up after (days)</span>
          <input autocomplete="off" type="number" min="1" max="60" bind:value={draft.followUpDays} />
        </label>
      </div>
      <label class="check">
        <input type="checkbox" bind:checked={draft.skipReview} onchange={() => (dirty = true)} />
        <span>Skip review: make PDFs straight away</span>
      </label>
      <label class="check">
        <input type="checkbox" bind:checked={draft.updateCheck} onchange={() => (dirty = true)} />
        <span>Check GitHub for new versions</span>
      </label>
      <label class="check">
        <input type="checkbox" bind:checked={draft.startWithWindows} onchange={() => (dirty = true)} />
        <span>Start LeGaJ with Windows (so the clipper works right after you sign in)</span>
      </label>
      <p class="save">
        <button type="submit" disabled={!dirty || saving}>Save settings</button>
        {#if saved}<span class="muted">Saved.</span>{/if}
      </p>
      {#if saveError}<p class="error" role="alert">{saveError}</p>{/if}
    </form>
  </SettingRow>
{/if}

{#if ready}
  <SettingRow part="clipper" title="Browser clipper" line="Saves job postings from your browser. LeGaJ has to be running.">
    {#if showInstall}
      <Bookmarklet />
    {:else}
      <button type="button" class="secondary" onclick={() => (reinstalling = true)}>Reinstall bookmarklet</button>
    {/if}
  </SettingRow>
{/if}

<SettingRow part="setup" title="Setup" line="Go through the setup steps again.">
  <button type="button" class="secondary" onclick={() => openWizard()}>Run setup again</button>
</SettingRow>

<style>
  form {
    display: grid;
    gap: 0.75rem;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.75rem;
  }
  .field {
    margin: 0;
  }
  select {
    min-width: 15rem;
  }
  input[type='number'] {
    width: 6rem;
  }
  .save {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    margin: 0.25rem 0 0;
  }
</style>
