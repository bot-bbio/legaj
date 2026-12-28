<script lang="ts">
  /**
   * Export resume (PDF) (R104): a resume built from the saved profile, in
   * LeGaJ's one layout, saved in the save folder's Resumes. With no current
   * resume it becomes the current one; otherwise "Use as my current resume"
   * is offered, unticked. Without a save folder it is refused, with a way to
   * choose one, and nothing is made. A step whose form isn't saved yet saves
   * it first (prepare), since only the saved profile is exported.
   */
  import { api, type ResumeExport } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { resumeStore } from '../lib/stores/resume';

  let {
    label = 'Export resume (PDF)',
    disabled = false,
    unsaved = false,
    prepare,
    onfolder,
  }: {
    label?: string;
    disabled?: boolean;
    /** Off, saying why, while the profile has unsaved changes. */
    unsaved?: boolean;
    /** Runs first; false stops the export (the step shows why). */
    prepare?: (() => Promise<boolean>) | undefined;
    /** Leads to the save folder's choice, offered when none is chosen. */
    onfolder?: (() => void) | undefined;
  } = $props();

  let useAsCurrent = $state(false);
  let busy = $state(false);
  let saved = $state<ResumeExport | null>(null);
  let failure = $state('');
  let noFolder = $state(false);

  const hasResume = $derived($resumeStore.status === 'ready' && $resumeStore.data.id > 0);

  async function exportPDF(): Promise<void> {
    busy = true;
    saved = null;
    failure = '';
    noFolder = false;
    try {
      if (prepare && !(await prepare())) return;
      const out = await api.exportResume(hasResume && useAsCurrent);
      saved = out;
      if (out.current) {
        useAsCurrent = false;
        void resumeStore.refresh();
      }
    } catch (err) {
      failure = errorMessage(err);
      // The folder is asked for after the name; offer its choice only when
      // it's what is missing.
      noFolder = await api
        .saveFolder()
        .then((f) => !f.chosen)
        .catch(() => false);
    } finally {
      busy = false;
    }
  }
</script>

<div class="cols export">
  <button type="button" class="secondary" disabled={busy || disabled || unsaved} onclick={exportPDF}>{label}</button>
  {#if hasResume}
    <label class="check"><input type="checkbox" bind:checked={useAsCurrent} disabled={busy} /> Use as my current resume</label>
  {/if}
</div>
{#if unsaved}<p class="muted">Save your profile changes first to export them.</p>{/if}
{#if saved}
  <p class="muted" role="status">
    Saved to {saved.path}.{saved.current ? ' It’s now your current resume: new applications will use it.' : ''}
  </p>
{/if}
{#if failure}
  <p class="error" role="alert">
    {failure}
    {#if noFolder && onfolder}<button type="button" class="link" onclick={onfolder}>Choose a save folder</button>{/if}
  </p>
{/if}

<style>
  .export {
    align-items: center;
    margin-top: 0.75rem;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    text-decoration: underline;
    cursor: pointer;
  }
</style>
