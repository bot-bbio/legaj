<script lang="ts">
  /** The wizard's Letter style step (R65, R71): the same choice as Profile › Letter style. */
  import LetterStyle from '../../components/LetterStyle.svelte';

  let { alreadySaved, onnext }: { alreadySaved: boolean; onnext: () => void } = $props();

  let saved = $state(false);
</script>

<h2>Your letter style</h2>
<p>
  LeGaJ writes each cover letter from a template in your own voice. Upload or paste a letter you wrote and Gemini turns
  it into a template, or start from LeGaJ’s built-in one. You can change it later in Profile.
</p>

<LetterStyle onsaved={() => (saved = true)} />

<div class="actions">
  <button type="button" disabled={!(saved || alreadySaved)} onclick={onnext}>Next</button>
  <button type="button" class="secondary" onclick={onnext}>Skip for now</button>
</div>
