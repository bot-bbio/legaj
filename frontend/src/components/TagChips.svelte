<script lang="ts">
  /**
   * One entry's tags (R92): kinds of job such as "Sales" or "Research".
   * Each shows as a chip, and a click removes it. A tag is typed, or picked
   * from the profile's other tags; a typed one that matches a tag already in
   * the profile takes that spelling. A profile keeps at most
   * PROFILE_LIMITS.tags, so a new fifth is refused with a message.
   */
  import { onEntryDone } from '../lib/entryForm.svelte';
  import { PROFILE_LIMITS } from '../lib/profileLimits';
  import { cleanTag, tagKey } from '../lib/tags';

  let {
    tags,
    all,
    name,
    onchange,
  }: {
    /** This entry's tags. */
    tags: string[];
    /** The profile's distinct tags, this entry's included. */
    all: string[];
    /** The entry, as the controls are labelled ("Analyst, Babbage & Co"). */
    name: string;
    onchange: (next: string[]) => void;
  } = $props();

  let typed = $state('');
  let refusal = $state('');
  let field = $state<HTMLInputElement>();

  const mine = $derived(new Set(tags.map(tagKey)));
  const picks = $derived(all.filter((t) => !mine.has(tagKey(t))));

  function add(raw: string): void {
    refusal = '';
    const tag = cleanTag(raw);
    if (tag === '') return;
    const key = tagKey(tag);
    if (mine.has(key)) {
      typed = '';
      return;
    }
    const known = all.find((t) => tagKey(t) === key);
    if (known === undefined && new Set(all.map(tagKey)).size >= PROFILE_LIMITS.tags) {
      refusal = `A profile keeps at most ${PROFILE_LIMITS.tags} tags: ${all.join(', ')}. Use one of them, or remove one first.`;
      return;
    }
    typed = '';
    onchange([...tags, known ?? tag]);
  }

  function remove(index: number): void {
    refusal = '';
    onchange(tags.filter((_, i) => i !== index));
  }

  // A tag typed but not added yet: the form's Done adds it, or stays open on the refusal.
  onEntryDone(() => {
    add(typed);
    if (refusal !== '') field?.focus();
    return refusal === '';
  });

  function onkeydown(e: KeyboardEvent): void {
    if (e.key === 'Enter') {
      e.preventDefault(); // inside a form, Enter adds the tag and saves nothing
      add(typed);
    }
  }
</script>

<div class="tags" role="group" aria-label="Tags: {name}">
  <span class="label">Tags</span>
  {#each tags as tag, i (tag)}
    <button type="button" class="chip" aria-label="Remove tag {tag}" onclick={() => remove(i)}>
      {tag} <span aria-hidden="true">×</span>
    </button>
  {/each}
  {#each picks as tag (tag)}
    <button type="button" class="chip pick" aria-label="Add tag {tag}" onclick={() => add(tag)}>+ {tag}</button>
  {/each}
  <input
    type="text"
    autocomplete="off"
    maxlength={PROFILE_LIMITS.tagLength}
    placeholder="Add a tag"
    aria-label="New tag: {name}"
    bind:this={field}
    bind:value={typed}
    {onkeydown}
  />
  <button type="button" class="secondary" disabled={cleanTag(typed) === ''} onclick={() => add(typed)}>Add tag</button>
</div>
{#if refusal}<p class="error" role="alert">{refusal}</p>{/if}

<style>
  .tags {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
  }
  .label {
    color: var(--muted);
    font-size: 0.9em;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.2rem 0.6rem;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--text);
    font: inherit;
    font-size: 0.9em;
    cursor: pointer;
  }
  .chip:hover {
    background: var(--hover);
  }
  .pick {
    background: var(--surface);
    color: var(--muted);
  }
  input {
    width: 10rem;
  }
</style>
