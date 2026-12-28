<script lang="ts">
  /**
   * The profile's links (R59): LinkedIn, GitHub and Portfolio or website,
   * then up to 10 other labelled links. Every one is empty or an http(s)
   * address; the resume reader fills them by host.
   */
  import type { Link } from '../lib/api';
  import { PROFILE_LIMITS } from '../lib/profileLimits';
  import UrlField from './UrlField.svelte';

  let {
    linkedIn = $bindable(),
    gitHub = $bindable(),
    website = $bindable(),
    links = $bindable(),
    onchange,
  }: { linkedIn: string; gitHub: string; website: string; links: Link[]; onchange: () => void } = $props();

  const full = $derived(links.length >= PROFILE_LIMITS.links);

  function add(): void {
    if (full) return;
    links.push({ label: '', url: '' });
    onchange();
  }

  function remove(index: number): void {
    links.splice(index, 1);
    onchange();
  }
</script>

<div class="cols">
  <UrlField label="LinkedIn" bind:value={linkedIn} />
  <UrlField label="GitHub" bind:value={gitHub} />
  <UrlField label="Portfolio or website" bind:value={website} />
</div>

<h3>Other links</h3>
{#each links as link, i (link)}
  <div class="cols">
    <label class="field">
      <span>Label</span>
      <input autocomplete="off" type="text" maxlength={PROFILE_LIMITS.short} bind:value={link.label} />
    </label>
    <div class="grow"><UrlField label="Web address" bind:value={link.url} /></div>
    <button type="button" class="secondary" onclick={() => remove(i)}>Remove link</button>
  </div>
{/each}
<p class="add">
  <button type="button" class="secondary" disabled={full} onclick={add}>Add link</button>
  <span class="muted">{links.length} of {PROFILE_LIMITS.links} other links</span>
</p>

<style>
  .grow {
    flex: 1;
  }
  .add {
    display: flex;
    align-items: center;
    gap: 0.75rem;
  }
</style>
