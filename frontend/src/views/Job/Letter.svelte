<script lang="ts">
  /**
   * The job's cover letter (R52): the drafting in progress, the draft to
   * edit and approve, a failure to retry, or the approved version. Item 30
   * adds Approve & next and the model that wrote it.
   */
  import LetterEditor from '../../components/LetterEditor.svelte';
  import { api, type ApplicationRow } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';
  import { reviewStore } from '../../lib/stores/review';

  let { row }: { row: ApplicationRow } = $props();

  let busy = $state(false);
  let failure = $state('');

  // This job's place in the letter queue, if it has one.
  const item = $derived($reviewStore.status === 'ready' ? $reviewStore.data.find((i) => i.appId === row.id) : undefined);
  const hasDraft = $derived(item?.status === 'draft' || (item === undefined && row.draftWaiting));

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
</script>

<div class="letter">
  {#if $reviewStore.status === 'loading'}
    <p class="muted">Loading…</p>
  {:else if item?.status === 'queued'}
    <p class="muted">Waiting to start…</p>
  {:else if item?.status === 'running'}
    <p class="muted">Drafting your letter…</p>
  {:else if item?.status === 'failed'}
    <p class="error">{item.reason}</p>
    <div class="actions">
      <button type="button" disabled={busy} onclick={generate}>Try again</button>
      <button type="button" class="secondary" disabled={busy} onclick={() => act(() => api.dismissJob(row.id))}>
        Dismiss
      </button>
    </div>
  {:else if hasDraft}
    {#key row.id}
      <LetterEditor appId={row.id} />
    {/key}
  {:else if row.letterVersion > 0}
    <p>Version {row.letterVersion} is approved.</p>
    <div class="actions">
      <button type="button" class="secondary" disabled={busy} onclick={() => act(() => api.openLetter(row.id))}>
        Open letter
      </button>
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
</div>

<style>
  .letter {
    max-width: 60rem;
  }
  .actions {
    display: flex;
    gap: 0.5rem;
  }
</style>
