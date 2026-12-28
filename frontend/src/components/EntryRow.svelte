<script lang="ts">
  /**
   * One entry on Profile › Experiences (R113): a short row that a click on
   * its title opens to what it says, read only, and Edit turns into the
   * full form. Done puts the row back and saves nothing: only Save profile
   * saves. It stays on the form while a field in it can't be read, or holds
   * a tag that can't be added.
   */
  import { onMount, tick, type Snippet } from 'svelte';

  import { createEntryForm } from '../lib/entryForm.svelte';

  interface Props {
    /** What the entry is called, or its place ("Experience 2") while it has no name. */
    title: string;
    /** The form's own name ("Experience 2"). */
    legend: string;
    /** The muted line: its dates or technologies. */
    line?: string;
    tags?: string[];
    /** What the title opens to; none, and the title is plain text. */
    details?: Snippet | undefined;
    /** Just added: its form opens at once. */
    fresh?: boolean;
    onremove: () => void;
    /** The form's fields. */
    children: Snippet;
  }

  let { title, legend, line = '', tags = [], details, fresh = false, onremove, children }: Props = $props();

  const uid = $props.id();
  const finish = createEntryForm();
  // Whether the row starts as a form; from then on Edit and Done decide.
  // svelte-ignore state_referenced_locally
  let editing = $state(fresh);
  let open = $state(false);
  let fields = $state<HTMLFieldSetElement>();
  let editButton = $state<HTMLButtonElement>();

  const second = $derived([line, tags.length > 0 ? `Tags: ${tags.join(', ')}` : ''].filter((s) => s !== '').join(' · '));

  const firstField = (): void => fields?.querySelector<HTMLElement>('input, textarea')?.focus();

  onMount(() => {
    if (editing) firstField();
  });

  async function edit(): Promise<void> {
    editing = true;
    await tick();
    firstField();
  }

  async function done(): Promise<void> {
    const unread = fields?.querySelector<HTMLElement>('[aria-invalid="true"]');
    if (unread) {
      unread.focus();
      return;
    }
    if (!finish()) return;
    editing = false;
    await tick();
    editButton?.focus();
  }
</script>

{#if editing}
  <fieldset class="item" bind:this={fields}>
    <legend>{legend}</legend>
    {@render children()}
    <p class="actions">
      <button type="button" class="secondary" onclick={done}>Done</button>
      <button type="button" class="secondary" onclick={onremove}>Remove</button>
    </p>
  </fieldset>
{:else}
  <div class="entry">
    <div class="text">
      <h3>
        {#if details}
          <button type="button" class="title" aria-expanded={open} aria-controls="{uid}-details" onclick={() => (open = !open)}>
            <span class="mark" class:open aria-hidden="true"></span>{title}
          </button>
        {:else}
          <span class="title">{title}</span>
        {/if}
      </h3>
      {#if second}<p class="second">{second}</p>{/if}
      {#if details}
        <div class="details" id="{uid}-details" hidden={!open}>
          {#if open}{@render details()}{/if}
        </div>
      {/if}
    </div>
    <button type="button" class="secondary" aria-label="Edit {title}" bind:this={editButton} onclick={edit}>Edit</button>
  </div>
{/if}

<style>
  .entry {
    display: flex;
    align-items: flex-start;
    gap: 1rem;
    padding: 0.75rem 0;
    border-bottom: 1px solid var(--border);
  }
  .text {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  h3 {
    margin: 0;
    font-size: 1rem;
  }
  /* The mark hangs in the left margin, so every title starts at the same
     place, the ones that open and the ones that don't. */
  .title {
    display: block;
    position: relative;
    padding: 0 0 0 1.1rem;
    border: 0;
    border-radius: 3px;
    background: none;
    color: var(--text);
    font: inherit;
    letter-spacing: inherit;
    text-align: left;
  }
  button.title:hover {
    text-decoration: underline;
  }
  .mark {
    position: absolute;
    top: 0.4em;
    left: 0;
    width: 0.65em;
    height: 0.65em;
    color: var(--accent);
    background: currentcolor;
    clip-path: polygon(10% 0, 90% 50%, 10% 100%);
  }
  .mark.open {
    clip-path: polygon(0 15%, 100% 15%, 50% 95%);
  }
  .second {
    margin: 0.1rem 0 0 1.1rem;
    color: var(--muted);
  }
  .details {
    margin: 0.5rem 0 0 1.1rem;
  }
  .details :global(p) {
    margin: 0 0 0.4rem;
  }
  .details :global(ul) {
    margin: 0;
    padding-left: 1.25rem;
  }
  .details :global(li) {
    margin-bottom: 0.3rem;
  }
  fieldset {
    margin-top: 1rem;
    background: var(--surface);
  }
  .actions {
    display: flex;
    gap: 0.5rem;
    margin: 0.75rem 0 0;
  }
</style>
