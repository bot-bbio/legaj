<script lang="ts">
  import { onMount } from 'svelte';
  import { SvelteMap } from 'svelte/reactivity';

  import BulkBar from '../components/BulkBar.svelte';
  import PasteJob from '../components/PasteJob.svelte';
  import RowActions from '../components/RowActions.svelte';
  import SortHeading from '../components/SortHeading.svelte';
  import StageChips from '../components/StageChips.svelte';
  import StageControl from '../components/StageControl.svelte';
  import UndoToast from '../components/UndoToast.svelte';
  import VirtualTable from '../components/VirtualTable.svelte';
  import {
    MENU_LABELS,
    PRIMARY_LABELS,
    letterJobOf,
    menuItems,
    primaryAction,
    type MenuKind,
    type PrimaryKind,
    type RowAction,
  } from '../lib/actions';
  import type { ApplicationRow, DeleteResult } from '../lib/api';
  import { filterRows, prune, toggle, waitsForReview, type RowFilter } from '../lib/selection';
  import { api } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { loadSort, nextSort, saveSort, sortRows, type SortColumn } from '../lib/sortRows';
  import { applicationsStore } from '../lib/stores/applications';
  import { dueStore } from '../lib/stores/due';
  import { openFiles } from '../lib/stores/filesIntent';
  import { takePipelineIntent } from '../lib/stores/pipelineIntent';
  import { reviewStore } from '../lib/stores/review';
  import { settingsStore } from '../lib/stores/settings';
  import { closeJob, isDetailsField, jobRoute, openJob } from '../lib/stores/route';
  import JobPage from './Job/JobPage.svelte';

  // Home's stage bars open Pipeline on a stage, its Review on the drafts
  // waiting (R45), and its Paste a job on the paste form (R110).
  const intent = takePipelineIntent();
  let filter = $state<RowFilter>({ stage: intent?.stage ?? 'all', query: '', waiting: intent?.waiting ?? false });
  let selected = $state<Set<number>>(new Set());
  // Every delete still inside its undo window keeps its own toast (gate C8).
  let deletes = $state<DeleteResult[]>([]);

  function deleted(result: DeleteResult): void {
    selected = new Set();
    deletes = [...deletes, result];
  }

  function closeToast(undoId: string): void {
    deletes = deletes.filter((d) => d.undoId !== undoId);
  }

  let focusId = $state<number | null>(null);

  let pasting = $state(intent?.paste ?? false);
  let openError = $state('');

  // Skip review (R23, R99): on, Generate makes the PDF straight away, so a
  // row's Generate stays on Pipeline. Not loaded yet counts as off: the job
  // page then shows the letter's progress, as R52 always did.
  const skipReview = $derived($settingsStore.status === 'ready' ? $settingsStore.data.settings.skipReview : undefined);
  // The page keeps the setting loaded from the start, so a row's first
  // Generate already knows it ($settingsStore alone subscribes on first read).
  onMount(() => settingsStore.subscribe(() => undefined));

  // Rows whose single Generate ran with Skip review on, with the letter
  // version they had then: a newer one is "Letter saved · Open" until opened.
  const saving = new SvelteMap<number, number>();

  const SKIP_NOTE_KEY = 'legaj.skipReviewNoted';
  const SKIP_NOTE = 'Letters go straight to PDF. Look over the first few on their job pages to make sure you like them.';
  let skipNote = $state('');

  /** The first letter made with Skip review on says so, once per device (R99). */
  function noteSkipReview(): void {
    if (skipReview !== true || localStorage.getItem(SKIP_NOTE_KEY) !== null) return;
    localStorage.setItem(SKIP_NOTE_KEY, '1');
    skipNote = SKIP_NOTE;
  }

  /** The bulk bar's Skip review switch: the same setting as Settings (R99). */
  async function setSkipReview(on: boolean): Promise<void> {
    if ($settingsStore.status !== 'ready') return;
    openError = '';
    try {
      // The settings change event reloads the store, here and in Settings.
      await api.saveSettings({ ...$settingsStore.data.settings, skipReview: on });
    } catch (err) {
      openError = errorMessage(err);
    }
  }

  /**
   * The bulk bar's Generate letters: queue them, and say where they show.
   * Each row follows its own letter, Drafting… then Review (R23, R48, R52).
   */
  let generateNote = $state('');

  async function generate(ids: number[]): Promise<void> {
    openError = '';
    generateNote = '';
    try {
      const r = await api.generateLetters(ids);
      const n = r.queued.length;
      const letters = n === 1 ? 'letter' : 'letters';
      // R99: with Skip review on the letters go straight to PDF; only one
      // that needs a look (an overflow or a failure) waits for review.
      const drafting =
        n === 0
          ? ''
          : skipReview === true
            ? `Making ${n} ${letters} straight to PDF. Any that need a look wait under "Waiting for review".`
            : `Drafting ${n} ${letters}: each row shows Review when its draft is ready.`;
      const reasons = [...new Set(r.skipped.map((s) => s.reason))].join(' ');
      const skipped = r.skipped.length > 0 ? `${r.skipped.length} skipped: ${reasons}` : '';
      generateNote = [drafting, skipped].filter((s) => s !== '').join(' ');
      if (n > 0) noteSkipReview();
    } catch (err) {
      openError = errorMessage(err);
    }
  }

  /**
   * A row's Generate letter: queue it. With Skip review on it stays on
   * Pipeline, the row showing Drafting…, then Letter saved · Open (R99);
   * off, it opens the job page on the letter (R52).
   */
  async function generateOne(id: number): Promise<void> {
    openError = '';
    try {
      const r = await api.generateLetters([id]);
      const skip = r.skipped[0];
      if (skip) {
        openError = skip.reason;
        return;
      }
      if (skipReview === true) {
        saving.set(id, rows.find((x) => x.id === id)?.letterVersion ?? 0);
        noteSkipReview();
        return;
      }
      openJob(id, 'letter');
    } catch (err) {
      openError = errorMessage(err);
    }
  }

  /** Links and files open only through the backend's safe opener (R33). */
  async function open(action: () => Promise<void>): Promise<void> {
    openError = '';
    try {
      await action();
    } catch (err) {
      openError = errorMessage(err);
    }
  }

  /** Shows an existing row: clears the filters, selects only that row and scrolls to it. */
  function show(id: number): void {
    pasting = false;
    filter = { stage: 'all', query: '', waiting: false };
    selected = new Set([id]);
    focusId = id;
  }

  const rows = $derived($applicationsStore.status === 'ready' ? $applicationsStore.data : []);
  // A refresh that fails keeps the last rows for an open job page, so it
  // stays open with its edits; the next change refreshes again (R51).
  let lastRows = $state<ApplicationRow[]>([]);
  $effect(() => {
    if ($applicationsStore.status === 'ready') lastRows = $applicationsStore.data;
  });
  const jobRows = $derived($applicationsStore.status === 'error' ? lastRows : rows);
  // Each application's letter job while it's queued, drafting or failed
  // (R23): the row's primary action follows it (R48).
  const letterJobs = $derived(
    new Map(
      ($reviewStore.status === 'ready' ? $reviewStore.data : []).map(
        (i): [number, ReturnType<typeof letterJobOf>] => [i.appId, letterJobOf(i.status)],
      ),
    ),
  );
  /** The rows whose letter job is queued or running: a failure of theirs is being retried (G-LCR5). */
  const drafting = $derived(
    new Set([...letterJobs].filter(([, j]) => j === 'queued' || j === 'running').map(([id]) => id)),
  );
  // The order the user picked, kept between visits (R111).
  let sort = $state.raw(loadSort());
  const sorted = $derived(sortRows(rows, sort));

  function sortBy(column: SortColumn): void {
    sort = nextSort(sort, column);
    saveSort(sort);
  }

  // The letter jobs matter only under "Waiting for review" (G-LCR5); read
  // elsewhere they'd keep the review queue loaded behind the job page.
  const visible = $derived(filterRows(sorted, filter, filter.waiting === true ? drafting : undefined));
  const counts = $derived(
    rows.reduce<Record<string, number>>((acc, r) => ((acc[r.stage] = (acc[r.stage] ?? 0) + 1), acc), {}),
  );
  // Drafts waiting and letters that failed and aren't being drafted again (R99: both wait for review).
  const waitingCount = $derived(rows.filter((r) => waitsForReview(r, drafting)).length);
  // The bulk bar's rows, in table order (R12).
  const selectedRows = $derived(sorted.filter((r) => selected.has(r.id)));

  // Applications with a follow-up due now (R28): Follow up is their primary action.
  const followUpDue = $derived(
    new Set(
      ($dueStore.status === 'ready' ? $dueStore.data : [])
        .filter((d) => d.kind === 'applied_nudge')
        .map((d) => d.appId),
    ),
  );

  /** Saved: a single Generate's PDF is made: a newer version than at the click (R99). */
  function isSaved(r: ApplicationRow): boolean {
    const before = saving.get(r.id);
    return before !== undefined && r.letterVersion > before;
  }

  const primaryFor = (r: ApplicationRow): PrimaryKind | null =>
    primaryAction(r, { followUpDue: followUpDue.has(r.id), letterJob: letterJobs.get(r.id), saved: isSaved(r) });

  /**
   * Approve & next's target (R52): under "Waiting for review", the next row
   * with a draft after this one in table order, carrying on from the top.
   * None without the filter, or once this is the last draft.
   */
  function nextDraft(id: number): number | undefined {
    if (!filter.waiting) return undefined;
    const ids = visible.filter((r) => r.draftWaiting).map((r) => r.id);
    const i = ids.indexOf(id);
    const order = i < 0 ? ids : [...ids.slice(i + 1), ...ids.slice(0, i)];
    return order[0];
  }

  /**
   * A row's one primary action (R48). All but Open posting open the job
   * page, on the section the label names (R47).
   */
  function runPrimary(kind: PrimaryKind, r: ApplicationRow): void {
    switch (kind) {
      case 'saved':
        saving.delete(r.id);
        openJob(r.id, 'letter');
        return;
      case 'drafting':
      case 'failed':
        openJob(r.id, 'letter');
        return;
      case 'review':
        openJob(r.id, 'letter');
        return;
      case 'generate':
        void generateOne(r.id);
        return;
      case 'answers':
        openJob(r.id, 'answers');
        return;
      case 'posting':
        void open(() => api.openPosting(r.id));
        return;
      case 'followup':
      case 'prepare':
        openJob(r.id, 'interviews');
        return;
    }
  }

  /** One row's Delete, with the same undo toast as the bulk bar's (R13). */
  async function remove(id: number): Promise<void> {
    openError = '';
    try {
      const result = await api.deleteApplications([id]);
      deletes = [...deletes, result];
    } catch (err) {
      openError = errorMessage(err);
    }
  }

  const MISSING_LETTER = 'The letter’s file isn’t in your save folder any more. Its job page can locate it.';

  const DATA_LETTER = 'That letter is still in LeGaJ’s data folder, so Files doesn’t list it. Open letter opens it.';

  // Whether path lies inside dir; Windows compares paths without case.
  const inside = (path: string, dir: string): boolean =>
    path.toLowerCase().startsWith(`${dir.replace(/[\\/]+$/, '').toLowerCase()}\\`);

  /**
   * Show in Files (R48): the Files tab, with the newest letter selected.
   * Files lists the save folder only, so a letter still in the data folder
   * (R56) is explained instead.
   */
  async function showInFiles(id: number): Promise<void> {
    const [f, folder] = await Promise.all([api.letterFile(id), api.saveFolder()]);
    if (f.missing) throw new Error(MISSING_LETTER);
    if (!folder.chosen || !inside(f.path, folder.path)) throw new Error(DATA_LETTER);
    openFiles({ select: f.path });
  }

  function menuAction(kind: MenuKind, r: ApplicationRow): RowAction {
    const label = MENU_LABELS[kind];
    switch (kind) {
      case 'posting':
        return { label, run: () => void open(() => api.openPosting(r.id)) };
      case 'letter':
        return { label, run: () => void open(() => api.openLetter(r.id)) };
      case 'resume':
        return { label, run: () => void open(() => api.openResume(r.id)) };
      case 'answers':
        return { label, run: () => openJob(r.id, 'answers') };
      case 'files':
        return { label, run: () => void open(() => showInFiles(r.id)) };
      case 'delete':
        return { label, run: () => void remove(r.id) };
    }
  }

  /** What a row's ⋯ button offers, each only when it applies (R48). */
  const actionsFor = (r: ApplicationRow, primary: PrimaryKind | null): RowAction[] =>
    menuItems(r, primary).map((k) => menuAction(k, r));

  // A bulk action must never act on a row the user can't see: whenever the
  // filter or the data changes, hidden or deleted rows leave the selection.
  $effect(() => {
    const pruned = prune(selected, visible.map((r) => r.id));
    if (pruned.size !== selected.size) selected = pruned;
  });

  const allShownSelected = $derived(visible.length > 0 && visible.every((r) => selected.has(r.id)));
  const someShownSelected = $derived(!allShownSelected && visible.some((r) => selected.has(r.id)));

  function toggleAllShown(): void {
    // Exactly the visible IDs (R12, U2).
    selected = allShownSelected ? new Set() : new Set(visible.map((r) => r.id));
  }

  // A click on a row opens its job page; on Company, Role, Location or
  // Notes it lands in that Details field (R47, D63). The checkbox, the
  // stage control and the actions never navigate.
  function rowClick(r: ApplicationRow, target: EventTarget | null): void {
    if (!(target instanceof Element)) return;
    if (target.closest('button, input, select, textarea, a, label, [role="group"], [data-nonav]')) return;
    const field = target.closest('[data-field]')?.getAttribute('data-field');
    openJob(r.id, 'details', isDetailsField(field) ? field : undefined);
  }

  // Where the table was scrolled, so Back from a job page returns there (R50).
  let tableScroll = $state(0);

  const added = (iso: string): string => new Date(iso).toLocaleDateString(undefined, { dateStyle: 'medium' });
  const rowLabel = (r: ApplicationRow): string => `Select ${r.company || 'row'}, ${r.role || 'no role'}`;
  const rowName = (r: ApplicationRow): string => r.company || r.role || 'row';
</script>

{#if $jobRoute}
  {@const job = $jobRoute}
  <JobPage
    route={job}
    row={jobRows.find((r) => r.id === job.id)}
    loading={$applicationsStore.status === 'loading'}
    next={nextDraft(job.id)}
    onback={closeJob}
  />
{:else}
<div class="title">
  <h1>Pipeline</h1>
  <div class="title-actions">
    {#if !pasting}
      <button type="button" onclick={() => (pasting = true)}>Paste job</button>
    {/if}
  </div>
</div>

{#if pasting}
  <PasteJob onclose={() => (pasting = false)} onshow={show} />
{/if}


<div class="layout">
  <div class="main">
{#if $applicationsStore.status === 'loading'}
  <p class="muted">Loading…</p>
{:else if $applicationsStore.status === 'error'}
  <p class="error">{$applicationsStore.message}</p>
{:else}
  <div class="toolbar">
    <label class="field">
      <span>Search</span>
      <input autocomplete="off" type="search" placeholder="Company or role" bind:value={filter.query} />
    </label>
    <p class="muted summary">
      {visible.length} of {rows.length} shown
    </p>
  </div>
  <StageChips
    {counts}
    total={rows.length}
    waiting={waitingCount}
    {filter}
    onchange={(next) => (filter = { ...filter, ...next })}
  />

  {#if selected.size > 0}
    <BulkBar rows={selectedRows} ondeleted={deleted} ongenerate={generate} {skipReview} onskipreview={setSkipReview} />
  {/if}
  {#if openError}<p class="error" role="alert">{openError}</p>{/if}
  {#if generateNote}<p class="muted" role="status">{generateNote}</p>{/if}
  {#if skipNote}<p class="notice" role="status">{skipNote}</p>{/if}

  {#if rows.length === 0}
    <p class="muted">No applications yet. Clip a job from your browser, or use Paste job.</p>
  {:else}
    <div class="apps">
    <VirtualTable
      rows={visible}
      label="Applications"
      scrollToId={focusId}
      onscrolled={() => (focusId = null)}
      onrowclick={rowClick}
      initialScrollTop={tableScroll}
      onscrolltop={(t) => (tableScroll = t)}
      order="{sort.column} {sort.descending ? 'down' : 'up'}"
    >
      {#snippet header()}
        <span role="columnheader">
          <input
            type="checkbox"
            aria-label="Select all shown"
            checked={allShownSelected}
            indeterminate={someShownSelected}
            onchange={toggleAllShown}
          />
        </span>
        <SortHeading column="company" label="Company" {sort} onsort={sortBy} />
        <SortHeading column="role" label="Role" {sort} onsort={sortBy} />
        <SortHeading column="location" label="Location" {sort} onsort={sortBy} />
        <SortHeading column="stage" label="Stage" {sort} onsort={sortBy} />
        <SortHeading column="added" label="Added" {sort} onsort={sortBy} />
        <span role="columnheader" class="col-notes">Notes</span>
        <span role="columnheader" class="actions">Actions</span>
      {/snippet}
      {#snippet row(r: ApplicationRow)}
        {@const primary = primaryFor(r)}
        <span role="cell" data-nonav>
          <input
            type="checkbox"
            aria-label={rowLabel(r)}
            data-id={r.id}
            checked={selected.has(r.id)}
            onchange={() => (selected = toggle(selected, r.id))}
          />
        </span>
        <span role="cell" class="clip" data-field="company">
          {#if r.company}{r.company}{:else}<span class="badge">Needs company</span>{/if}
        </span>
        <span role="cell" class="clip" data-field="role">{r.role}</span>
        <span role="cell" class="clip muted col-location" data-field="location">{r.location}</span>
        <span role="cell" data-nonav><StageControl row={r} onerror={(m) => (openError = m)} /></span>
        <span role="cell" class="muted">{added(r.createdAt)}</span>
        <span role="cell" class="clip muted col-notes" data-field="notes" title={r.notes || undefined}>{r.notes}</span>
        <span role="cell" class="actions">
          {#if primary}
            <button
              type="button"
              class="secondary primary-action"
              aria-label="{PRIMARY_LABELS[primary]} for {rowName(r)}"
              onclick={() => runPrimary(primary, r)}>{PRIMARY_LABELS[primary]}</button
            >
          {/if}
          <RowActions row={r} actions={actionsFor(r, primary)} />
        </span>
      {/snippet}
    </VirtualTable>
    </div>
  {/if}
{/if}
  </div>
</div>

{/if}

{#if deletes.length > 0}
  <div class="toasts">
    {#each deletes as d (d.undoId)}
      <UndoToast result={d} onclose={() => closeToast(d.undoId)} />
    {/each}
  </div>
{/if}

<style>
  .notice {
    padding: 0.5rem 0.75rem;
    border-radius: 6px;
    background: var(--accent-soft);
  }
  .toasts {
    position: fixed;
    left: 50%;
    bottom: 1.5rem;
    transform: translateX(-50%);
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    align-items: center;
  }
  .title {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
  }
  .title-actions {
    display: flex;
    gap: 0.5rem;
  }
  .main {
    min-width: 0;
  }
  .toolbar {
    display: flex;
    align-items: flex-end;
    gap: 1rem;
    flex-wrap: wrap;
    margin-bottom: 0.75rem;
  }
  .summary {
    margin: 0 0 0.6rem auto;
  }
  /* R46's columns: select, Company, Role, Location, Stage, Added, Notes,
     Actions. The text columns share what's left and cut with an ellipsis,
     so nothing scrolls sideways; below 1280 px Notes goes, below 1024 px
     Location too. */
  .apps :global(.grid-row) {
    display: grid;
    grid-template-columns: 2.25rem minmax(0, 1.2fr) minmax(0, 1.6fr) minmax(0, 1fr) 9rem 6.5rem minmax(0, 1.3fr) 10.5rem;
    align-items: center;
    gap: 0.75rem;
    padding: 0 0.75rem;
    min-height: 36px;
  }
  @media (max-width: 1279.98px) {
    .apps :global(.grid-row) {
      grid-template-columns: 2.25rem minmax(0, 1.2fr) minmax(0, 1.6fr) minmax(0, 1fr) 9rem 6.5rem 10.5rem;
    }
    .col-notes {
      display: none;
    }
  }
  @media (max-width: 1023.98px) {
    .apps :global(.grid-row) {
      grid-template-columns: 2.25rem minmax(0, 1.2fr) minmax(0, 1.6fr) 9rem 6.5rem 10.5rem;
    }
    /* The heading is SortHeading's. */
    .apps :global(.col-location) {
      display: none;
    }
  }
  .actions {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 0.5rem;
  }
  .primary-action {
    padding: 0.15rem 0.6rem;
    font-size: 0.85em;
    white-space: nowrap;
  }
  .clip {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .badge {
    padding: 0.1rem 0.45rem;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--danger);
    font-size: 0.85em;
  }
</style>
