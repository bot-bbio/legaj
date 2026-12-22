<script lang="ts">
  /**
   * Extra sections (R60): a title and its items, one per line, for
   * certifications, awards, languages and the like. Up to 10 sections of
   * 30 items each. The resume reader fills them; letters and answers see
   * them in the profile.
   */
  import type { Section } from '../lib/api';
  import { PROFILE_LIMITS, linesOf } from '../lib/profileLimits';

  let { items = $bindable(), onchange }: { items: Section[]; onchange: () => void } = $props();

  const full = $derived(items.length >= PROFILE_LIMITS.sections);

  function add(): void {
    if (full) return;
    items.push({ id: '', title: '', items: [] });
    onchange();
  }

  function remove(index: number): void {
    items.splice(index, 1);
    onchange();
  }
</script>

{#each items as section, i (section)}
  <fieldset class="item">
    <legend>Section {i + 1}</legend>
    <label class="field">
      <span>Title (for example Certifications, Awards, Languages)</span>
      <input autocomplete="off" type="text" maxlength={PROFILE_LIMITS.short} bind:value={section.title} />
    </label>
    <label class="field">
      <span>Items (one per line, up to {PROFILE_LIMITS.sectionRows})</span>
      <textarea
        autocomplete="off"
        rows="3"
        value={section.items.join('\n')}
        oninput={(e) => (section.items = linesOf(e.currentTarget.value))}
      ></textarea>
    </label>
    <p><button type="button" class="secondary" onclick={() => remove(i)}>Remove</button></p>
  </fieldset>
{/each}
<p class="add">
  <button type="button" class="secondary" disabled={full} onclick={add}>Add section</button>
  <span class="muted">{items.length} of {PROFILE_LIMITS.sections} sections</span>
</p>

<style>
  .add {
    display: flex;
    align-items: center;
    gap: 0.75rem;
  }
</style>
