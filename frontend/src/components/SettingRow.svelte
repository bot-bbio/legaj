<script lang="ts">
  /**
   * One part of Settings (R112): its heading and a short line on the left,
   * its controls on the right, and a rule under it. A link from elsewhere
   * scrolls to it by its part.
   */
  import type { Snippet } from 'svelte';

  import type { SettingsPart } from '../lib/stores/settingsIntent';

  interface Props {
    part: SettingsPart;
    title: string;
    line: string;
    /** The line says what's true now, so a change is read out. */
    live?: boolean;
    children: Snippet;
  }

  let { part, title, line, live = false, children }: Props = $props();
</script>

<section id="settings-{part}" aria-labelledby="settings-{part}-title">
  <div>
    <h2 id="settings-{part}-title" tabindex="-1">{title}</h2>
    <p class="muted" role={live ? 'status' : undefined}>{line}</p>
  </div>
  <div class="controls">{@render children()}</div>
</section>

<style>
  section {
    display: grid;
    grid-template-columns: 20rem minmax(0, 1fr);
    gap: 1rem 2rem;
    padding: 1.25rem 0;
    border-bottom: 1px solid var(--border);
  }
  h2 {
    margin: 0 0 0.35rem;
    font-size: 1.05rem;
  }
  p {
    margin: 0;
  }
  .controls {
    max-width: 44rem;
  }
  .controls > :global(:first-child) {
    margin-top: 0;
  }
  .controls > :global(:last-child) {
    margin-bottom: 0;
  }
  @media (max-width: 800px) {
    section {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
