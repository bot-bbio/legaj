<script lang="ts">
  /**
   * The resume LeGaJ uses (R10, gate C5). Uploading a new version only stores
   * the file: the profile isn't touched, and applications already marked
   * Applied keep the version they were sent with. Re-read my resume reads it
   * into the profile through a comparison (R64), and a new upload offers it.
   * It waits while the profile form has unsaved changes, which the re-read
   * would otherwise race. Export resume (PDF) builds one from the saved
   * profile (R104), so it waits for unsaved changes too; Arrange sections
   * groups its sections (R121).
   */
  import { api } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { resumeStore } from '../lib/stores/resume';
  import { openSettings } from '../lib/stores/settingsIntent';
  import ResumeArrange from './ResumeArrange.svelte';
  import ResumeExport from './ResumeExport.svelte';

  let {
    onreread,
    rereadBlocked = false,
    unsaved = false,
  }: { onreread?: (() => void) | undefined; rereadBlocked?: boolean; unsaved?: boolean } = $props();

  let busy = $state(false);
  let note = $state('');
  let uploaded = $state(false);
  let failure = $state('');

  async function upload(): Promise<void> {
    busy = true;
    note = '';
    uploaded = false;
    failure = '';
    try {
      const r = await api.uploadNewResume();
      if (!r.cancelled) {
        note = `Saved ${r.file.fileName}. New applications will use it; applications already marked Applied keep the version they were sent with.`;
        uploaded = true;
        void resumeStore.refresh();
      }
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function open(): Promise<void> {
    failure = '';
    try {
      await api.openCurrentResume();
    } catch (err) {
      failure = errorMessage(err);
    }
  }

  const when = (iso: string): string => new Date(iso).toLocaleDateString(undefined, { dateStyle: 'medium' });
</script>

<section class="card" aria-label="Resume">
  <h2>Resume</h2>
  {#if $resumeStore.status === 'ready' && $resumeStore.data.id > 0}
    <p class="cols">
      <span><b>{$resumeStore.data.fileName}</b> <span class="muted">· uploaded {when($resumeStore.data.uploadedAt)}</span></span>
      <button type="button" class="secondary" onclick={open}>Open</button>
      <button type="button" disabled={busy} onclick={upload}>Upload a new version</button>
      {#if onreread}
        <button type="button" class="secondary" disabled={busy || rereadBlocked} onclick={onreread}>Re-read my resume</button>
      {/if}
    </p>
    {#if onreread && rereadBlocked}<p class="muted">Save your profile changes first to re-read your resume.</p>{/if}
  {:else if $resumeStore.status === 'error'}
    <p class="error">{$resumeStore.message}</p>
    <p class="cols">
      <button type="button" class="secondary" onclick={() => resumeStore.refresh()}>Try again</button>
      <button type="button" disabled={busy} onclick={upload}>Upload your resume</button>
    </p>
  {:else}
    <p class="cols">
      <span class="muted">No resume uploaded yet.</span>
      <button type="button" disabled={busy} onclick={upload}>Upload your resume</button>
    </p>
  {/if}
  <ResumeExport {unsaved} onfolder={() => openSettings('folder')} />
  <ResumeArrange />
  {#if note}<p class="muted" role="status">{note}</p>{/if}
  {#if uploaded && onreread}
    <p>
      <button type="button" disabled={rereadBlocked} onclick={onreread}>Re-read it into your profile</button>
    </p>
  {/if}
  {#if failure}<p class="error" role="alert">{failure}</p>{/if}
</section>
