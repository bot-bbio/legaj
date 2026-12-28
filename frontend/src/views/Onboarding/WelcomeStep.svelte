<script lang="ts">
  /** The wizard's first step (R65): what LeGaJ does, and the AI disclaimer. */
  import { AI_DISCLAIMER } from '../../lib/disclaimer';

  let { onnext }: { onnext: () => void } = $props();
</script>

<h2>Welcome to LeGaJ</h2>
<p>
  LeGaJ keeps your job search in one place. Clip a posting from your browser and it lands in your Pipeline. LeGaJ drafts
  a cover letter in your own style from your profile, answers application questions, saves every letter as a PDF in your
  save folder, and reminds you when a follow-up is due.
</p>
<p>The next steps set it up. You can skip any of them and come back from Home.</p>

<aside class="notice" aria-label="AI disclaimer">
  <strong>Before you start</strong>
  {#each AI_DISCLAIMER as line, i (i)}
    <p>{line}</p>
  {/each}
</aside>

<div class="actions">
  <button type="button" onclick={onnext}>Get started</button>
</div>

<style>
  .notice {
    margin: 1rem 0;
    padding: 0.75rem 1rem;
    border-left: 4px solid var(--accent);
    background: var(--accent-soft);
    border-radius: 6px;
  }
  .notice p {
    margin: 0.4rem 0 0;
  }
</style>
