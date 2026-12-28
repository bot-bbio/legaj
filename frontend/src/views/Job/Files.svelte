<script lang="ts">
  /**
   * The job's files (R55, R58): its posting, the resume it was sent with,
   * and every file in the save folder that belongs to it, each opened
   * through the backend's safe opener (R33) or shown in the Files tab. The
   * newest letter, when it was moved, renamed or deleted outside LeGaJ,
   * reads "File not found" with Locate… (a PDF in the save folder) and
   * Make it again.
   */
  import { api, type ApplicationRow, type LetterFile } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';
  import { filesStore } from '../../lib/stores/files';
  import { openFiles } from '../../lib/stores/filesIntent';

  let { row, onerror }: { row: ApplicationRow; onerror: (message: string) => void } = $props();

  let letter = $state<LetterFile | null>(null);
  let busy = $state(false);
  let notice = $state('');

  // The newest letter's file, asked again whenever its version changes and
  // whenever the window gets focus back: it may have been moved, renamed
  // or deleted outside LeGaJ meanwhile (R55). Only the newest answer counts.
  let asked = 0;
  function askLetter(id: number, version: number): void {
    const call = ++asked;
    if (version <= 0) return;
    api
      .letterFile(id)
      .then((f) => {
        if (call === asked) letter = f;
      })
      .catch((err: unknown) => {
        if (call === asked) onerror(errorMessage(err));
      });
  }
  $effect(() => {
    const id = row.id;
    const version = row.letterVersion;
    letter = null;
    notice = '';
    askLetter(id, version);
    return () => {
      asked++; // a page that changed job, or closed, drops its answer
    };
  });
  function lookAgain(): void {
    askLetter(row.id, row.letterVersion);
    void filesStore.refresh();
  }

  // Windows compares paths without case.
  const same = (a: string, b: string): boolean => a.toLowerCase() === b.toLowerCase();
  const baseName = (p: string): string => p.split(/[\\/]/).pop() ?? p;

  // Only this job's files, in the listing's order. A missing letter can't
  // be in the listing; the check keeps a stale entry from showing twice.
  const mine = $derived(
    ($filesStore.status === 'ready' ? $filesStore.data.files : []).filter(
      (f) => f.appId === row.id && !(letter?.missing === true && same(f.path, letter.path)),
    ),
  );

  async function act(action: () => Promise<void>): Promise<void> {
    busy = true;
    try {
      await action();
    } catch (err) {
      onerror(errorMessage(err));
    } finally {
      busy = false;
    }
  }

  const locate = (): Promise<void> =>
    act(async () => {
      const r = await api.locateLetter(row.id);
      if (r.cancelled) return;
      asked++; // a look begun meanwhile (the dialog's focus) read the old record
      letter = r.file;
      notice = `Found: ${baseName(r.file.path)}.`;
    });

  const remake = (): Promise<void> =>
    act(async () => {
      const f = await api.remakeLetter(row.id);
      asked++; // a look begun meanwhile read the old record
      letter = f;
      notice = `Made again as ${baseName(f.path)}.`;
    });

  const nothing = $derived(!row.url && row.appliedAt === '' && row.letterVersion === 0 && mine.length === 0);
</script>

<svelte:window onfocus={lookAgain} />

<div class="files">
  {#if notice}<p class="notice" role="status">{notice}</p>{/if}

  {#if letter?.missing}
    <div class="missing" role="alert">
      <p><strong>File not found:</strong> {baseName(letter.path)}</p>
      <p class="muted">It was moved, renamed or deleted outside LeGaJ. Point LeGaJ at it, or make the approved letter again.</p>
      <div class="actions">
        <button type="button" disabled={busy} onclick={locate}>Locate…</button>
        <button type="button" class="secondary" disabled={busy} onclick={remake}>Make it again</button>
      </div>
    </div>
  {/if}

  {#if nothing}
    <p class="muted">No files yet.</p>
  {:else}
    {#if mine.length > 0}
      <ul class="list" aria-label="Files for this job">
        {#each mine as f (f.path)}
          <li>
            <span class="name">{f.name}</span>
            <span class="muted">{f.folder || 'Save folder'}</span>
            <span class="actions">
              <button type="button" class="secondary" disabled={busy} onclick={() => act(() => api.openFile(f.path))}>
                Open
              </button>
              <button type="button" class="secondary" disabled={busy} onclick={() => openFiles({ select: f.path })}>
                Show in Files
              </button>
            </span>
          </li>
        {/each}
      </ul>
    {/if}
    <div class="actions">
      {#if row.url}
        <button type="button" class="secondary" disabled={busy} onclick={() => act(() => api.openPosting(row.id))}>
          Open posting
        </button>
      {/if}
      {#if row.appliedAt !== ''}
        <button type="button" class="secondary" disabled={busy} onclick={() => act(() => api.openResume(row.id))}>
          Open resume sent
        </button>
      {/if}
    </div>
  {/if}
</div>

<style>
  .files {
    display: grid;
    gap: 0.75rem;
    max-width: 60rem;
  }
  .list {
    display: grid;
    gap: 0.25rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .list li {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    flex-wrap: wrap;
    padding: 0.35rem 0;
    border-bottom: 1px solid var(--border);
  }
  .name {
    min-width: 0;
    overflow-wrap: anywhere;
    font-weight: 600;
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .list .actions {
    margin-left: auto;
  }
  .missing {
    padding: 0.6rem 0.8rem;
    border: 1px solid var(--danger);
    border-radius: 6px;
  }
  .missing p {
    margin: 0 0 0.35rem;
  }
  .notice {
    padding: 0.4rem 0.6rem;
    border-radius: 6px;
    background: var(--accent-soft);
  }
</style>
