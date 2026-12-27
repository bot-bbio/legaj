<script lang="ts">
  /**
   * The job's cover letter (R52): the drafting in progress, the draft to
   * edit and approve with the model that wrote it, a failure with its reason
   * to generate again or dismiss (R91), or the approved version to open or
   * redraft for review (R99). Under the "Waiting for review"
   * filter, Approve & next opens the next draft in table order. Above it,
   * the letter's focus (R94), unless the job has no letter.
   */
  import FocusLine from './FocusLine.svelte';
  import LetterEditor from '../../components/LetterEditor.svelte';
  import ProfileGap from '../../components/ProfileGap.svelte';
  import { api, type ApplicationRow, type DocumentVersion } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';
  import { openJob } from '../../lib/stores/route';
  import { reviewStore } from '../../lib/stores/review';

  let { row, next }: { row: ApplicationRow; next?: number | undefined } = $props();

  let busy = $state(false);
  let failure = $state('');
  // What Approve & next just saved, shown on the next job's letter.
  let carried = $state<{ forId: number; text: string } | null>(null);

  // This job's place in the letter queue, if it has one.
  const item = $derived($reviewStore.status === 'ready' ? $reviewStore.data.find((i) => i.appId === row.id) : undefined);
  const hasDraft = $derived(item?.status === 'draft' || (item === undefined && row.draftWaiting));
  const name = $derived(row.company || row.role || 'This job');

  async function act(action: () => Promise<void>): Promise<void> {
    busy = true;
    failure = '';
    try {
      await action();
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  const generate = (): Promise<void> =>
    act(async () => {
      const r = await api.generateLetters([row.id]);
      const skip = r.skipped[0];
      if (skip) failure = skip.reason;
    });

  /**
   * The retry after a failure. On an approved letter it's Redraft for review, and says so: a retry there must never
   * approve a new version unseen, which Generate does with Skip review on (R99, D100; G-L5, round 2 R2-5).
   */
  const redraftRetry = $derived(row.letterVersion > 0);

  /** Redraft for review (R99): an editable draft, whatever Skip review says. */
  const redraft = (): Promise<void> =>
    act(async () => {
      const r = await api.redraftLetter(row.id);
      const skip = r.skipped[0];
      if (skip) failure = skip.reason;
      else await reviewStore.refresh();
    });

  /** Approve & next: the next draft's id is the one shown when the button was pressed. */
  function approvedThen(nextId: number): (v: DocumentVersion) => void {
    const saved = name;
    return (v) => {
      carried = { forId: nextId, text: `${saved}: saved as version ${v.version}.` };
      openJob(nextId, 'letter');
    };
  }
</script>

<div class="letter">
  {#if row.materials !== 'answers'}
    {#key row.id}<FocusLine appId={row.id} />{/key}
  {/if}
  {#if carried && carried.forId === row.id}
    <p class="notice" role="status">{carried.text}</p>
  {/if}
  {#if $reviewStore.status === 'loading'}
    <p class="muted">Loading…</p>
  {:else if item?.status === 'queued'}
    <p class="muted">Waiting to start…</p>
  {:else if item?.status === 'running'}
    <p class="muted">Drafting your letter…</p>
  {:else if item?.status === 'failed'}
    <p class="error">{item.reason}</p>
    <div class="actions">
      <button type="button" disabled={busy} onclick={redraftRetry ? redraft : generate}
        >{redraftRetry ? 'Redraft for review' : 'Generate again'}</button
      >
      <button type="button" class="secondary" disabled={busy} onclick={() => act(() => api.dismissJob(row.id))}>
        Dismiss
      </button>
    </div>
  {:else if hasDraft}
    {#if item?.model}<p class="muted">Written by {item.model}.</p>{/if}
    {#if item?.reason}<p class="error">{item.reason}</p>{/if}
    {#key row.id}
      <LetterEditor appId={row.id} onapprovednext={next === undefined ? undefined : approvedThen(next)} />
    {/key}
  {:else if row.letterVersion > 0}
    <p>Version {row.letterVersion} is approved.</p>
    <div class="actions">
      <button type="button" class="secondary" disabled={busy} onclick={() => act(() => api.openLetter(row.id))}>
        Open letter
      </button>
      <button type="button" class="secondary" disabled={busy} onclick={() => act(() => api.showLetterFolder(row.id))}>
        Show in folder
      </button>
      <button type="button" class="secondary" disabled={busy} onclick={redraft}>Redraft for review</button>
    </div>
  {:else if row.materials === 'answers'}
    <p class="muted">This job is set to answers only, so it has no letter.</p>
  {:else}
    <p class="muted">No letter yet.</p>
    <div class="actions">
      <button type="button" disabled={busy} onclick={generate}>Generate letter</button>
    </div>
  {/if}
  {#if failure}<p class="error" role="alert">{failure}</p>{/if}
  <ProfileGap when={failure || (item?.status === 'failed' ? item.reason : '')} />
</div>

<style>
  .letter {
    max-width: 60rem;
  }
  .actions {
    display: flex;
    gap: 0.5rem;
  }
  .notice {
    padding: 0.5rem 0.75rem;
    border-radius: 6px;
    background: var(--accent-soft);
  }
</style>
