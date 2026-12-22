<script lang="ts">
  /**
   * The job's files (R55, R58): its posting, its approved letter and the
   * resume it was sent with. Item 32 lists every file of the job, with
   * Locate… and Make it again for a missing one.
   */
  import { api, type ApplicationRow } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';

  let { row, onerror }: { row: ApplicationRow; onerror: (message: string) => void } = $props();

  /** Links and files open only through the backend's safe opener (R33). */
  async function open(action: () => Promise<void>): Promise<void> {
    try {
      await action();
    } catch (err) {
      onerror(errorMessage(err));
    }
  }

  const none = $derived(!row.url && row.letterVersion === 0 && row.appliedAt === '');
</script>

<div class="files">
  {#if none}
    <p class="muted">No files yet.</p>
  {:else}
    <ul>
      {#if row.url}
        <li><button type="button" class="secondary" onclick={() => open(() => api.openPosting(row.id))}>Open posting</button></li>
      {/if}
      {#if row.letterVersion > 0}
        <li>
          <button type="button" class="secondary" onclick={() => open(() => api.openLetter(row.id))}>
            Open letter (version {row.letterVersion})
          </button>
        </li>
      {/if}
      {#if row.appliedAt !== ''}
        <li><button type="button" class="secondary" onclick={() => open(() => api.openResume(row.id))}>Open resume sent</button></li>
      {/if}
    </ul>
  {/if}
</div>

<style>
  ul {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0;
    list-style: none;
  }
</style>
