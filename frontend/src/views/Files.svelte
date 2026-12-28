<script lang="ts">
  /**
   * The Files tab (R58): the save folder and its subfolders. Chips filter
   * by folder (All, Cover Letters, Resumes, Old Docs), search matches names,
   * and the list sorts by Newest, Name or Size. A letter's Job opens its job
   * page. The details pane, the one split screen R50 allows, previews PDFs
   * and text files through the backend's /preview/ route, which serves only
   * files inside the save folder, and offers Open, Show in Explorer, Rename,
   * Delete and Copy to…. LeGaJ's own changes show at once (the store follows
   * them); changes made outside show when the window regains focus, or on
   * Refresh. A job page's Show in Files lands here with its file selected.
   * Double-clicking the folder's path opens it in File Explorer, and Change
   * folder… opens the save-folder picker Settings uses (R101).
   */
  import { untrack } from 'svelte';

  import SaveFolderPicker from '../components/SaveFolderPicker.svelte';
  import VirtualTable from '../components/VirtualTable.svelte';
  import { api, type FileEntry } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { filesStore } from '../lib/stores/files';
  import { takeFilesIntent } from '../lib/stores/filesIntent';
  import { openJob } from '../lib/stores/route';

  type Chip = 'all' | 'Cover Letters' | 'Resumes' | 'Old Docs';
  type Sort = 'newest' | 'name' | 'size';
  const CHIPS: readonly { id: Chip; label: string }[] = [
    { id: 'all', label: 'All' },
    { id: 'Cover Letters', label: 'Cover Letters' },
    { id: 'Resumes', label: 'Resumes' },
    { id: 'Old Docs', label: 'Old Docs' },
  ];
  const PREVIEWABLE = /\.(pdf|txt|md)$/i;

  let chip = $state<Chip>('all');
  let query = $state('');
  // Each Change folder… press opens a fresh picker, straight into the dialog.
  let pickRequest = $state(0);
  let folderFailure = $state('');
  let sort = $state<Sort>('newest');
  const intent = takeFilesIntent();
  let selectedPath = $state<string | null>(intent?.select ?? null);
  let jumpTo = $state<number | null>(null);
  // Only Show in Files scrolls: a row the user clicks is already in view.
  let jumped = intent === null;

  const listing = $derived($filesStore.status === 'ready' ? $filesStore.data : null);
  const all = $derived(listing?.files ?? []);

  // Windows compares paths without case.
  const same = (a: string, b: string): boolean => a.toLowerCase() === b.toLowerCase();

  const shown = $derived.by(() => {
    const q = query.trim().toLowerCase();
    const kept = all.filter((f) => (chip === 'all' || f.folder === chip) && (q === '' || f.name.toLowerCase().includes(q)));
    const sorted = [...kept];
    if (sort === 'name') sorted.sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }));
    else if (sort === 'size') sorted.sort((a, b) => b.size - a.size);
    // Newest is the listing's own order.
    return sorted.map((f, i) => ({ ...f, id: i }));
  });

  const selected = $derived(selectedPath ? (shown.find((f) => same(f.path, selectedPath ?? '')) ?? null) : null);

  // Show in Files: scroll to the chosen file once the listing has it.
  $effect(() => {
    if (jumped || !selected) return;
    jumped = true;
    jumpTo = selected.id;
  });

  const refresh = (): void => void filesStore.refresh();

  // --- The details pane ---------------------------------------------------
  let previewUrl = $state('');
  let previewError = $state('');
  let renaming = $state(false);
  let newName = $state('');
  let confirmPermanent = $state(false);
  let busy = $state(false);
  let note = $state('');
  let failure = $state('');

  // A new selection starts clean and asks for its preview. A refreshed
  // listing gives new objects for the same file, so this follows the path.
  const selectedKey = $derived(selected ? selected.path.toLowerCase() : '');
  $effect(() => {
    const key = selectedKey;
    previewUrl = '';
    previewError = '';
    renaming = false;
    confirmPermanent = false;
    failure = '';
    if (key === '') return;
    const f = untrack(() => selected);
    if (!f || !PREVIEWABLE.test(f.name)) return;
    let stale = false;
    api
      .previewFile(f.path)
      .then((url) => {
        if (!stale) previewUrl = url;
      })
      .catch((err: unknown) => {
        if (!stale) previewError = errorMessage(err);
      });
    return () => {
      stale = true;
    };
  });

  async function act(action: () => Promise<void>): Promise<void> {
    busy = true;
    failure = '';
    note = '';
    try {
      await action();
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function showFolder(): Promise<void> {
    folderFailure = '';
    try {
      await api.showSaveFolder();
    } catch (err) {
      folderFailure = errorMessage(err);
    }
  }

  const open = (f: FileEntry): Promise<void> => act(() => api.openFile(f.path));
  const show = (f: FileEntry): Promise<void> => act(() => api.showInExplorer(f.path));

  function startRename(f: FileEntry): void {
    renaming = true;
    newName = f.name;
  }

  const rename = (f: FileEntry): Promise<void> =>
    act(async () => {
      const path = await api.renameFile(f.path, newName.trim());
      renaming = false;
      selectedPath = path;
      note = `Renamed to ${newName.trim()}.`;
      refresh();
    });

  // The backend refuses to delete for good on its own: on a drive without
  // a Recycle Bin it says so, and the user is asked first.
  const NO_RECYCLE_BIN = /no Recycle Bin/i;

  const remove = (f: FileEntry): Promise<void> =>
    act(async () => {
      try {
        await api.deleteFile(f.path);
      } catch (err) {
        if (NO_RECYCLE_BIN.test(errorMessage(err))) {
          confirmPermanent = true;
          return;
        }
        throw err;
      }
      selectedPath = null;
      note = `${f.name} was moved to the Recycle Bin. Restore it from there to undo.`;
      refresh();
    });

  const removeForGood = (f: FileEntry): Promise<void> =>
    act(async () => {
      await api.deleteFilePermanently(f.path);
      confirmPermanent = false;
      selectedPath = null;
      note = `${f.name} was deleted.`;
      refresh();
    });

  const copy = (f: FileEntry): Promise<void> =>
    act(async () => {
      const r = await api.copyFileTo(f.path);
      if (!r.cancelled) note = `Copied to ${r.path}.`;
    });

  const size = (n: number): string =>
    n < 1024 ? `${n} B` : n < 1024 * 1024 ? `${Math.round(n / 1024)} KB` : `${(n / (1024 * 1024)).toFixed(1)} MB`;
  const when = (iso: string): string => new Date(iso).toLocaleDateString(undefined, { dateStyle: 'medium' });
  const jobOf = (f: FileEntry): string => [f.company, f.role].filter((s) => s !== '').join(' · ') || 'Untitled job';
</script>

<svelte:window onfocus={refresh} />

<div class="title">
  <h1>Files</h1>
  <div class="title-actions">
    <button type="button" class="secondary" onclick={() => pickRequest++}>Change folder…</button>
    <button type="button" class="secondary" onclick={refresh}>Refresh</button>
  </div>
</div>
{#if listing?.chosen}
  <p class="muted folder">
    <button
      type="button"
      class="path"
      title="Double-click to open in File Explorer"
      ondblclick={showFolder}
      onkeydown={(e) => {
        if (e.key === 'Enter') void showFolder();
      }}>{listing.folder}</button
    >
  </p>
  {#if folderFailure}<p class="error" role="alert">{folderFailure}</p>{/if}
{/if}
{#if pickRequest > 0}
  {#key pickRequest}
    <section class="change" aria-label="Change the save folder">
      <SaveFolderPicker
        pickOnOpen
        confirmLabel={listing?.chosen ? 'Move LeGaJ’s files here' : 'Use this folder'}
        onchosen={refresh}
      />
    </section>
  {/key}
{/if}

{#if $filesStore.status === 'loading'}
  <p class="muted">Loading…</p>
{:else if $filesStore.status === 'error'}
  <p class="error" role="alert">{$filesStore.message}</p>
{:else if listing && !listing.chosen}
  <p class="muted">Choose a save folder in Settings, and the files LeGaJ makes are listed here.</p>
{:else if listing}
  <div class="bar">
    <div class="chips" role="group" aria-label="Show">
      {#each CHIPS as c (c.id)}
        <button type="button" class="chip" aria-pressed={chip === c.id} onclick={() => (chip = c.id)}>{c.label}</button>
      {/each}
    </div>
    <label class="field search">
      <span>Search by name</span>
      <input type="search" autocomplete="off" bind:value={query} />
    </label>
    <label class="field">
      <span>Sort</span>
      <select bind:value={sort}>
        <option value="newest">Newest</option>
        <option value="name">Name</option>
        <option value="size">Size</option>
      </select>
    </label>
  </div>
  {#if listing.truncated}
    <p class="notice" role="note">Only the first {all.length.toLocaleString()} files are listed: the save folder holds more.</p>
  {/if}

  <div class="split" data-allowed-split>
    <div class="list">
      {#if shown.length === 0}
        <p class="muted">{all.length === 0 ? 'No files in the save folder yet.' : 'No file matches.'}</p>
      {:else}
        <VirtualTable
          rows={shown}
          label="Files"
          selectedId={selected?.id ?? null}
          scrollToId={jumpTo}
          onscrolled={() => (jumpTo = null)}
          onrowclick={(f) => (selectedPath = f.path)}
        >
          {#snippet header()}
            <span role="columnheader">Name</span>
            <span role="columnheader">Job</span>
            <span role="columnheader">Modified</span>
            <span role="columnheader" class="num">Size</span>
          {/snippet}
          {#snippet row(f: FileEntry & { id: number })}
            <span role="cell" class="clip" title={f.name}>{f.name}</span>
            <span role="cell" class="clip">
              {#if f.appId > 0}
                <button
                  type="button"
                  class="link"
                  onclick={(e) => {
                    e.stopPropagation();
                    openJob(f.appId, 'files');
                  }}>{jobOf(f)}</button
                >
              {/if}
            </span>
            <span role="cell" class="muted">{when(f.modified)}</span>
            <span role="cell" class="muted num">{size(f.size)}</span>
          {/snippet}
        </VirtualTable>
      {/if}
    </div>

    <section class="card details" aria-label="File details">
      {#if !selected}
        <p class="muted">Select a file to preview it.</p>
      {:else}
        <h2 class="clip" title={selected.name}>{selected.name}</h2>
        <p class="muted">
          {selected.folder || 'Save folder'} · {size(selected.size)} · modified {when(selected.modified)}
        </p>
        {#if selected.appId > 0}
          <p>Job: <button type="button" class="link" onclick={() => selected && openJob(selected.appId, 'files')}>{jobOf(selected)}</button></p>
        {/if}

        <div class="actions">
          <button type="button" disabled={busy} onclick={() => selected && open(selected)}>Open</button>
          <button type="button" class="secondary" disabled={busy} onclick={() => selected && show(selected)}>Show in Explorer</button>
          <button type="button" class="secondary" disabled={busy} onclick={() => selected && startRename(selected)}>Rename</button>
          <button type="button" class="secondary" disabled={busy} onclick={() => selected && copy(selected)}>Copy to…</button>
          <button type="button" class="danger" disabled={busy} onclick={() => selected && remove(selected)}>Delete</button>
        </div>

        {#if renaming}
          <form
            autocomplete="off"
            class="rename"
            onsubmit={(e) => {
              e.preventDefault();
              if (selected) void rename(selected);
            }}
          >
            <label class="field grow">
              <span>New name</span>
              <input type="text" autocomplete="off" bind:value={newName} />
            </label>
            <button type="submit" disabled={busy || newName.trim() === '' || newName.trim() === selected.name}>Save name</button>
            <button type="button" class="secondary" onclick={() => (renaming = false)}>Cancel</button>
          </form>
        {/if}

        {#if confirmPermanent}
          <div class="card confirm" role="alertdialog" aria-label="Delete for good?">
            <p>This drive has no Recycle Bin, so {selected.name} can’t be brought back. Delete it for good?</p>
            <div class="actions">
              <button type="button" class="danger" disabled={busy} onclick={() => selected && removeForGood(selected)}
                >Delete for good</button
              >
              <button type="button" class="secondary" onclick={() => (confirmPermanent = false)}>Keep it</button>
            </div>
          </div>
        {/if}

        {#if failure}<p class="error" role="alert">{failure}</p>{/if}

        {#if previewUrl}
          <iframe class="preview" title="Preview of {selected.name}" src={previewUrl}></iframe>
        {:else if previewError}
          <p class="muted">{previewError}</p>
        {:else if !PREVIEWABLE.test(selected.name)}
          <p class="muted">No preview for this kind of file. Open it in its app.</p>
        {/if}
      {/if}
      {#if note}<p class="muted" role="status">{note}</p>{/if}
    </section>
  </div>
{/if}

<style>
  .title {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
  }
  .title-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .change {
    margin-bottom: 1rem;
  }
  .folder {
    margin-top: -0.5rem;
    overflow-wrap: anywhere;
  }
  /* The path reads as the text it was; a double-click opens it. */
  .path {
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    overflow-wrap: anywhere;
    cursor: default;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 0.75rem 1rem;
    margin-bottom: 0.75rem;
  }
  .chips {
    display: flex;
    gap: 0.35rem;
  }
  .chip[aria-pressed='false'] {
    background: var(--surface);
    color: var(--text);
    border-color: var(--border);
  }
  .search {
    flex: 1;
    min-width: 12rem;
  }
  /* R58's details pane takes ~45% of the width at every size. */
  .split {
    display: grid;
    grid-template-columns: minmax(0, 55fr) minmax(0, 45fr);
    gap: 1rem;
    align-items: start;
  }
  .list {
    min-width: 0;
  }
  .list :global(.grid-row) {
    display: grid;
    grid-template-columns: minmax(0, 2fr) minmax(0, 1.4fr) 7.5rem 5rem;
    align-items: center;
    gap: 0.75rem;
    padding: 0 0.75rem;
    min-height: 36px;
  }
  .list :global(.grid-row[aria-selected='true']) {
    background: var(--accent-soft);
  }
  .clip {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .num {
    text-align: right;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    text-decoration: underline;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .details {
    display: grid;
    gap: 0.5rem;
    min-width: 0;
  }
  .details h2 {
    margin: 0;
    font-size: 1.1rem;
  }
  .details p {
    margin: 0;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .rename {
    display: flex;
    align-items: flex-end;
    gap: 0.5rem;
  }
  .grow {
    flex: 1;
  }
  .preview {
    width: 100%;
    height: 28rem;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface);
  }
</style>
