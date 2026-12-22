<script lang="ts">
  // The Files tab (R58). The listing and preview arrive with item 37; the
  // backend (FilesAPI) is in place. A job page's Show in Files lands here
  // with its file selected.
  import { takeFilesIntent } from '../lib/stores/filesIntent';

  const intent = takeFilesIntent();
  const selected = intent ? (intent.select.split(/[\\/]/).pop() ?? intent.select) : '';
</script>

<h1>Files</h1>
<p class="muted">The files in your save folder will be listed here.</p>
{#if selected}<p role="status">Selected: {selected}</p>{/if}
