<script lang="ts">
  import { onMount } from 'svelte';

  import { NAV_SECTIONS, type SectionId } from '../lib/nav';
  import { DUE_REFRESH_MS, dueStore } from '../lib/stores/due';
  import AppIcon from './AppIcon.svelte';
  import Wordmark from './Wordmark.svelte';

  interface Props {
    active: SectionId;
    onselect: (id: SectionId) => void;
  }

  let { active, onselect }: Props = $props();

  // The Interviews tab counts the follow-ups due now (R44, R28).
  const dueCount = $derived($dueStore.status === 'ready' ? $dueStore.data.length : 0);

  onMount(() => {
    const timer = setInterval(() => void dueStore.refresh(), DUE_REFRESH_MS);
    return () => clearInterval(timer);
  });

  const label = (id: SectionId, text: string): string =>
    id === 'interviews' && dueCount > 0 ? `${text}, ${dueCount} follow-up${dueCount === 1 ? '' : 's'} due` : text;
</script>

<!-- The app's one bar (R44): the mark, then the tabs. The current tab is
     marked only by white text and a thin amber underline that floats under
     the word (R109): no box, border or separator. Every tab has the same
     weight, so choosing one moves none of them. -->
<header>
  <p class="brand"><AppIcon /><Wordmark /></p>
  <nav aria-label="Main">
    <ul>
      {#each NAV_SECTIONS as section (section.id)}
        <li>
          <button
            type="button"
            aria-current={section.id === active ? 'page' : undefined}
            aria-label={label(section.id, section.label)}
            onclick={() => onselect(section.id)}
          >
            {section.label}
            {#if section.id === 'interviews' && dueCount > 0}
              <span class="badge" aria-hidden="true">{dueCount}</span>
            {/if}
          </button>
        </li>
      {/each}
    </ul>
  </nav>
</header>

<style>
  header {
    display: flex;
    flex: none;
    align-items: center;
    gap: 2rem;
    padding: 0 1.5rem;
    min-height: 3.75rem;
    background: var(--bar);
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    margin: 0;
  }
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 0 1.6rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  button {
    padding: 0.5rem 0;
    border: 0;
    border-radius: 0;
    background: transparent;
    color: var(--bar-tab);
    font: 700 1.02rem/1.45 'Manrope', 'Segoe UI', system-ui, sans-serif;
    cursor: pointer;
    text-underline-offset: 0.5em;
    transition: color 120ms;
  }
  button:hover {
    color: var(--bar-current);
  }
  button:focus-visible {
    outline: 2px solid var(--bar-current);
    outline-offset: 4px;
    border-radius: 2px;
  }
  button[aria-current='page'] {
    color: var(--bar-current);
    text-decoration: underline 3px var(--sun);
  }
  .badge {
    display: inline-block;
    min-width: 1.3rem;
    margin-left: 0.3rem;
    padding: 0 0.35rem;
    border-radius: 999px;
    background: var(--sun);
    color: var(--on-sun);
    font-size: 0.75em;
    line-height: 1.4;
    text-align: center;
  }
</style>
