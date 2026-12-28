<script lang="ts">
  /**
   * Extra sections (R60): a title and its items, one per line, for
   * certifications, awards, languages and the like. Up to 10 sections of
   * 30 items each. The resume reader fills them; letters and answers see
   * them in the profile. Each is a short row (R113).
   */
  import type { Section } from '../lib/api';
  import { sectionTitle } from '../lib/entryTitle';
  import { PROFILE_LIMITS, linesOf } from '../lib/profileLimits';
  import EntryRow from './EntryRow.svelte';
  import EntrySection from './EntrySection.svelte';

  let { items = $bindable(), onchange }: { items: Section[]; onchange: () => void } = $props();

  // The entry just added, whose form opens at once.
  let added = $state.raw<Section>();

  const rows = (s: Section): string[] => s.items.filter((r) => r.trim() !== '');
  const full = $derived(items.length >= PROFILE_LIMITS.sections);

  function add(): void {
    if (full) return;
    items.push({ id: '', title: '', items: [] });
    added = items.at(-1);
    onchange();
  }

  function remove(index: number): void {
    items.splice(index, 1);
    onchange();
  }
</script>

<EntrySection title="Extra sections" add="Add a section" onadd={add} {full} count="{items.length} of {PROFILE_LIMITS.sections} sections">
  <p class="muted">Certifications, awards, languages: anything else your resume lists.</p>
  {#each items as section, i (section)}
    {@const place = `Section ${i + 1}`}
    {@const listed = rows(section)}
    {#snippet details()}
      <ul>
        {#each listed as row, n (n)}<li>{row}</li>{/each}
      </ul>
    {/snippet}
    <EntryRow
      title={sectionTitle(section) || place}
      legend={place}
      line={listed.length === 0 ? '' : `${listed.length} ${listed.length === 1 ? 'item' : 'items'}`}
      details={listed.length > 0 ? details : undefined}
      fresh={section === added}
      onremove={() => remove(i)}
    >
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
    </EntryRow>
  {/each}
</EntrySection>
