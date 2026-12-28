<script lang="ts">
  import Bookmarklet from './Bookmarklet.svelte';

  let { onfinish, busy }: { onfinish: () => void; busy: boolean } = $props();
</script>

<h2>Clip jobs from your browser</h2>
<p>
  The LeGaJ clipper is a bookmark: on any job posting, click it and LeGaJ saves the job, with its full description, to
  your Pipeline.
</p>
<Bookmarklet />

<div class="actions">
  <button type="button" disabled={busy} onclick={onfinish}>Finish</button>
</div>
