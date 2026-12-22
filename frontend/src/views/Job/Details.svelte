<script lang="ts">
  /**
   * The job's details (R51): company, role, location, link, date added,
   * description and notes. Read-only here; item 29 makes them editable with
   * Save. A click on a table cell lands in its field (D63).
   */
  import { tick } from 'svelte';

  import { api, type ApplicationDetail } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';
  import type { DetailsField } from '../../lib/stores/route';

  let { id, focus }: { id: number; focus?: DetailsField | undefined } = $props();

  let detail = $state<ApplicationDetail | null>(null);
  let failure = $state('');

  let company = $state<HTMLInputElement | null>(null);
  let role = $state<HTMLInputElement | null>(null);
  let location = $state<HTMLInputElement | null>(null);
  let notes = $state<HTMLTextAreaElement | null>(null);

  const fieldOf = (f: DetailsField): HTMLInputElement | HTMLTextAreaElement | null =>
    ({ company, role, location, notes })[f];

  $effect(() => {
    const target = id;
    let stale = false;
    detail = null;
    failure = '';
    api
      .getApplication(target)
      .then(async (d) => {
        if (stale) return;
        detail = d;
        await tick();
        // Only on opening: the field the user clicked, ready for the cursor.
        if (!stale && focus) fieldOf(focus)?.focus();
      })
      .catch((e: unknown) => {
        if (!stale) failure = errorMessage(e);
      });
    return () => {
      stale = true;
    };
  });

  const added = (iso: string): string => new Date(iso).toLocaleDateString(undefined, { dateStyle: 'medium' });
</script>

{#if failure}
  <p class="error" role="alert">{failure}</p>
{:else if !detail}
  <p class="muted">Loading…</p>
{:else}
  <form class="details" autocomplete="off" onsubmit={(e) => e.preventDefault()}>
    <label class="field">
      <span>Company</span>
      <input bind:this={company} type="text" autocomplete="off" readonly value={detail.row.company} />
    </label>
    <label class="field">
      <span>Role</span>
      <input bind:this={role} type="text" autocomplete="off" readonly value={detail.row.role} />
    </label>
    <label class="field">
      <span>Location</span>
      <input bind:this={location} type="text" autocomplete="off" readonly value={detail.row.location} />
    </label>
    <label class="field">
      <span>Link</span>
      <input type="url" autocomplete="off" readonly value={detail.row.url} />
    </label>
    <label class="field">
      <span>Added</span>
      <input type="text" autocomplete="off" readonly value={added(detail.row.createdAt)} />
    </label>
    <label class="field wide">
      <span>Description</span>
      <textarea autocomplete="off" readonly rows="8" value={detail.description}></textarea>
    </label>
    <label class="field wide">
      <span>Notes</span>
      <textarea bind:this={notes} autocomplete="off" readonly rows="5" value={detail.notes}></textarea>
    </label>
  </form>
{/if}

<style>
  .details {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(16rem, 1fr));
    gap: 0.75rem 1rem;
    max-width: 60rem;
  }
  .wide {
    grid-column: 1 / -1;
  }
  .details input,
  .details textarea {
    width: 100%;
    box-sizing: border-box;
  }
</style>
