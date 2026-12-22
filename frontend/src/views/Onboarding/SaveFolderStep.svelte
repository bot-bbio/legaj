<script lang="ts">
  /** The wizard's Save folder step (R54, R65). */
  import SaveFolderPicker from '../../components/SaveFolderPicker.svelte';

  let { alreadyChosen, onnext }: { alreadyChosen: boolean; onnext: () => void } = $props();

  let chosen = $state(false);
</script>

<h2>Choose where LeGaJ saves your documents</h2>
<p>
  LeGaJ saves every letter you approve as a PDF in this folder, and a copy of the resume you send. It makes Cover
  Letters, Resumes and Old Docs folders inside it, and never touches your own files there.
</p>

<SaveFolderPicker onchosen={() => (chosen = true)} />

<div class="actions">
  <button type="button" disabled={!(chosen || alreadyChosen)} onclick={onnext}>Next</button>
  <button type="button" class="secondary" onclick={onnext}>Skip for now</button>
</div>
