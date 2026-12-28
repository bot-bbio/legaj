<script lang="ts">
  /**
   * The wizard's Resume step (R65). The file is stored exactly as it is,
   * then read through the re-read screen (R64): an empty profile goes
   * straight to its review, a filled one is compared section by section,
   * so a read never replaces the profile outright. The step is done once a
   * read is saved, or when the user chooses to fill in the profile by
   * hand; a failed read leaves it pending. With no resume, building one
   * from the profile starts the same way: fill it in by hand, then export
   * it from the review step (R104).
   */
  import { onMount } from 'svelte';

  import { api, type ResumeFileView } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';
  import ReRead from '../Profile/ReRead.svelte';

  let { onnext }: { onnext: () => void } = $props();

  let file = $state<ResumeFileView | null>(null);
  let reading = $state(false);
  let busy = $state(false);
  let failure = $state('');

  onMount(() => {
    api
      .currentResume()
      .then((f) => {
        // ID 0: no resume yet.
        if (f.id > 0) file = f;
      })
      .catch((err: unknown) => {
        failure = errorMessage(err);
      });
  });

  async function choose(): Promise<void> {
    busy = true;
    failure = '';
    try {
      const r = await api.uploadNewResume();
      if (r.cancelled) return;
      file = r.file;
      reading = true;
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function byHand(): Promise<void> {
    busy = true;
    failure = '';
    try {
      await api.fillInByHand();
      onnext();
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

{#if reading}
  <ReRead onclose={() => (reading = false)} onsaved={onnext} />
{:else}
  <h2>Add your resume</h2>
  <p>
    Choose your resume as a PDF, Word (.docx), text (.txt) or Markdown (.md) file. LeGaJ keeps the file exactly as it is
    and sends it when you apply; it never rewrites your resume. Gemini reads it to fill in your profile, and you check
    the result before anything is saved.
  </p>
  {#if file}
    <p>Your resume: <strong>{file.fileName}</strong></p>
  {/if}

  <div class="actions">
    {#if file}
      <button type="button" disabled={busy} onclick={() => (reading = true)}>Read it into my profile</button>
      <button type="button" class="secondary" disabled={busy} onclick={choose}>Choose another file…</button>
    {:else}
      <button type="button" disabled={busy} onclick={choose}>Choose resume file…</button>
    {/if}
    <button type="button" class="secondary" disabled={busy} onclick={byHand}>Fill in my profile by hand</button>
  </div>
  {#if !file}
    <p class="muted">
      No resume? <button type="button" class="link" disabled={busy} onclick={byHand}>Build one from your profile</button>:
      fill it in on the next step, then export it as a PDF.
    </p>
  {/if}
  {#if failure}<p class="error" role="alert">{failure}</p>{/if}

  <div class="actions">
    <button type="button" class="secondary" onclick={onnext}>Skip for now</button>
  </div>
{/if}

<style>
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    text-decoration: underline;
    cursor: pointer;
  }
</style>
