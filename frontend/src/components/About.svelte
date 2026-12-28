<script lang="ts">
  /** Version, license and the author credits (R41, R114), at the foot of Settings. */
  import { onMount } from 'svelte';

  import { api } from '../lib/api';
  import { GITHUB_URL, LINKEDIN_URL } from '../lib/links';

  let version = $state('');
  onMount(() => {
    void (async () => {
      try {
        version = await api.version();
      } catch {
        version = '';
      }
    })();
  });
</script>

<footer class="about">
  <p>
    LeGaJ {version} · Free and open source under the MIT License · Made by Roberto Montero ·
    <button type="button" class="link" onclick={() => void api.openURL(GITHUB_URL)}>GitHub</button> ·
    <button type="button" class="link" onclick={() => void api.openURL(LINKEDIN_URL)}>LinkedIn</button>
  </p>
</footer>

<style>
  .about {
    margin-top: 2rem;
    color: var(--muted);
    font-size: 0.9em;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--accent);
    text-decoration: underline;
    cursor: pointer;
    font: inherit;
  }
</style>
