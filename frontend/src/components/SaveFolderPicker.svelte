<script lang="ts">
  /**
   * Choose the save folder (R54): the wizard's Save folder step and
   * Settings. It starts at the current folder, or the default
   * (Documents\LeGaJ) while none is chosen. Change… picks another one,
   * which is checked before anything is created: a folder LeGaJ can't
   * write is refused with the reason, and one that syncs to the cloud says
   * so before the user confirms. Choosing creates the folder and its
   * subfolders, and moves LeGaJ's files from the previous one.
   */
  import { onMount } from 'svelte';

  import { api, type SaveFolder, type SaveFolderCheck } from '../lib/api';
  import { errorMessage } from '../lib/errors';

  let { confirmLabel = 'Use this folder', onchosen }: { confirmLabel?: string; onchosen?: (f: SaveFolder) => void } =
    $props();

  let current = $state<SaveFolder | null>(null);
  let picked = $state<SaveFolderCheck | null>(null);
  let busy = $state(false);
  let failure = $state('');
  let note = $state('');

  onMount(() => {
    api
      .saveFolder()
      .then((f) => {
        current = f;
      })
      .catch((err: unknown) => {
        failure = errorMessage(err);
      });
  });

  // The folder on offer: the one just picked, else the current or default one.
  const path = $derived(picked ? picked.path : (current?.path ?? ''));
  const synced = $derived(picked ? picked.synced : (current?.synced ?? ''));
  const refused = $derived(picked !== null && !picked.ok);
  // Nothing to do when the chosen folder is offered again.
  const unchanged = $derived(picked === null && current !== null && current.chosen);

  async function change(): Promise<void> {
    busy = true;
    failure = '';
    note = '';
    try {
      const r = await api.pickSaveFolder();
      if (!r.cancelled) picked = r.check;
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function choose(): Promise<void> {
    if (path === '') return;
    busy = true;
    failure = '';
    note = '';
    try {
      const f = await api.chooseSaveFolder(path);
      current = f;
      picked = null;
      note = `LeGaJ saves your documents in ${f.path}.`;
      onchosen?.(f);
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<div class="picker">
  {#if current || picked}
    <p class="path"><span class="muted">{unchanged ? 'Save folder' : 'Folder'}:</span> <code>{path}</code></p>
    {#if refused && picked}
      <p class="error" role="alert">{picked.reason}</p>
    {:else if synced !== ''}
      <p class="notice" role="note">
        This folder syncs to {synced}. Your letters and resume copies will be uploaded there too.
      </p>
    {/if}
    <div class="actions">
      {#if !unchanged}
        <button type="button" disabled={busy || refused || path === ''} onclick={choose}>{confirmLabel}</button>
      {/if}
      <button type="button" class="secondary" disabled={busy} onclick={change}>Change…</button>
    </div>
  {:else if !failure}
    <p class="muted">Loading…</p>
  {/if}
  {#if failure}<p class="error" role="alert">{failure}</p>{/if}
  {#if note}<p class="muted" role="status">{note}</p>{/if}
</div>

<style>
  .picker {
    display: grid;
    gap: 0.5rem;
  }
  .picker p {
    margin: 0;
  }
  .path code {
    overflow-wrap: anywhere;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
