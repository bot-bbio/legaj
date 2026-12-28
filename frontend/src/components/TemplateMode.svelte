<script lang="ts">
  /**
   * Template mode and note (R98, D99), shown only for the user's own
   * template. Loose, the default, lets each letter follow the template's
   * tone, style and structure; Strict keeps its sentences. The note (at most
   * 200 characters) goes with every letter, and chips fill it in one click.
   * Saved apart from the template and the letter focus; they apply to the
   * next draft at once.
   */
  import { onMount } from 'svelte';

  import { api, type LetterPrefsView } from '../lib/api';
  import { errorMessage } from '../lib/errors';

  const MAX_NOTE = 200;
  const CHIPS = ['Shorter', 'More formal', 'Less salesy', 'Plainer words'];
  const MODES = [
    { id: 'loose', name: 'Loose', example: 'Follows your template’s tone, style and structure, in new words for each job.' },
    {
      id: 'strict',
      name: 'Strict',
      example: 'Keeps your template’s sentences, changing only its [placeholders] and the lines about the job and your achievements.',
    },
  ];

  let loaded = $state(false);
  let mode = $state('loose');
  let note = $state('');
  let dirty = $state(false);
  let busy = $state(false);
  let failure = $state('');
  let saved = $state('');

  function load(v: LetterPrefsView): void {
    mode = v.mode === 'strict' ? 'strict' : 'loose';
    note = v.note;
    dirty = false;
    loaded = true;
  }

  onMount(() => {
    api
      .letterPrefs()
      .then(load)
      .catch((err: unknown) => (failure = errorMessage(err)));
  });

  function changed(): void {
    dirty = true;
    saved = '';
    failure = '';
  }

  /** Adds a chip's words to the note, unless they're there already or the note would be too long. */
  function chip(words: string): void {
    const current = note.trim();
    if (current.toLowerCase().includes(words.toLowerCase())) return;
    const next = current === '' ? words : `${current.replace(/[.\s]+$/, '')}. ${words}`;
    if ([...next].length > MAX_NOTE) return;
    note = next;
    changed();
  }

  async function save(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    busy = true;
    failure = '';
    try {
      load(await api.saveLetterMode(mode, note));
      saved = 'Saved. New letters use this mode and note.';
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

{#if loaded}
  <form class="mode" autocomplete="off" onsubmit={save} aria-labelledby="template-mode-title">
    <h3 id="template-mode-title">Your template’s mode and note</h3>
    <fieldset>
      <legend>Template mode</legend>
      {#each MODES as m (m.id)}
        <label class="choice">
          <input type="radio" name="template-mode" value={m.id} bind:group={mode} onchange={changed} />
          <span><strong>{m.name}</strong> <span class="example">{m.example}</span></span>
        </label>
      {/each}
    </fieldset>
    <label class="field">
      <span>Note for every letter (optional)</span>
      <input type="text" autocomplete="off" maxlength={MAX_NOTE} bind:value={note} oninput={changed} />
    </label>
    <div class="row" role="group" aria-label="Note suggestions">
      {#each CHIPS as c (c)}
        <button type="button" class="chip" onclick={() => chip(c)}>{c}</button>
      {/each}
      <span class="muted">{[...note].length} of {MAX_NOTE} characters</span>
    </div>
    <div class="actions">
      <button type="submit" disabled={!dirty || busy}>Save mode and note</button>
    </div>
    {#if saved}<p class="muted" role="status">{saved}</p>{/if}
  </form>
{/if}
{#if failure}<p class="error" role="alert">{failure}</p>{/if}

<style>
  .mode {
    margin-top: 1.5rem;
  }
  fieldset {
    margin: 0.75rem 0;
    padding: 0;
    border: none;
  }
  legend {
    font-weight: 600;
  }
  .choice {
    display: flex;
    align-items: flex-start;
    gap: 0.4rem;
    margin: 0.3rem 0;
  }
  .example {
    display: block;
    color: var(--muted);
    font-size: 0.9em;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem 0.6rem;
    margin: 0.4rem 0;
  }
  .chip {
    padding: 0.2rem 0.6rem;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--surface);
    color: var(--text);
    font: inherit;
    font-size: 0.9em;
    cursor: pointer;
  }
  .chip:hover {
    background: var(--hover);
  }
  .actions {
    margin: 0.5rem 0;
  }
</style>
