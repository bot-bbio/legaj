<script lang="ts">
  /**
   * Choose the save folder (R54, R101): the wizard's Save folder step and
   * Settings. It starts at the current folder, or the default
   * (Documents\LeGaJ) while none is chosen. Change… picks another one; the
   * folder it saves to (a LeGaJ folder inside it, unless it is or holds one,
   * or already holds the three subfolders) shows as "Saves to:" and is
   * checked before anything is created: a folder LeGaJ can't write is
   * refused with the reason, and one that syncs to the cloud says so before
   * the user confirms. A pick that is the save folder, or inside it, changes
   * nothing. With pickOnOpen, the dialog opens as the picker does (Files'
   * Change folder…). Choosing creates the folder and its
   * subfolders, and moves LeGaJ's files from the previous one. Letters
   * that couldn't move out of the data folder are listed, with why (R56).
   */
  import { onMount, type Snippet } from 'svelte';

  import { api, type LetterMove, type SaveFolder, type SaveFolderCheck } from '../lib/api';
  import { errorMessage } from '../lib/errors';

  interface Props {
    confirmLabel?: string;
    /** Open the folder picker as soon as the folder is read. */
    pickOnOpen?: boolean;
    onchosen?: (f: SaveFolder) => void;
    /** A button of the caller's beside Change… */
    more?: Snippet;
  }

  let { confirmLabel = 'Use this folder', pickOnOpen = false, onchosen, more }: Props = $props();

  let current = $state<SaveFolder | null>(null);
  let picked = $state<SaveFolderCheck | null>(null);
  let busy = $state(false);
  let failure = $state('');
  let note = $state('');
  let unmoved = $state<LetterMove['failed']>([]);

  // The latest move of the data folder's letters: at start, and after a choose.
  async function loadMove(): Promise<void> {
    try {
      unmoved = (await api.letterMove()).failed;
    } catch (err) {
      failure = errorMessage(err);
    }
  }

  onMount(() => {
    void loadMove();
    if (pickOnOpen) void change();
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
      if (r.cancelled) return;
      if (r.current) {
        picked = null;
        note = 'That’s already your save folder, so nothing changes.';
      } else {
        picked = r.check;
      }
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
      await loadMove();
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
    <p class="path"><span class="muted">{unchanged ? 'Save folder' : 'Saves to'}:</span> <code>{path}</code></p>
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
      {@render more?.()}
    </div>
  {:else if !failure}
    <p class="muted">Loading…</p>
  {/if}
  {#if unmoved.length > 0}
    <div class="notice" role="note">
      <p>These letters stayed in LeGaJ’s data folder:</p>
      <ul aria-label="Letters still in LeGaJ’s data folder">
        {#each unmoved as u (`${u.appId}-${u.version}`)}
          <li>{u.company}, {u.role}, version {u.version}: {u.reason}</li>
        {/each}
      </ul>
    </div>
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
