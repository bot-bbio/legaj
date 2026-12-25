<script lang="ts">
  /**
   * Letter style (R71): the template every new letter follows. The user
   * gives their own letter (upload a .docx, .pdf or .txt, or paste it) or
   * picks LeGaJ's built-in template. Gemini turns the letter into a template
   * with placeholders; the user edits it here and saves it (at most 6,000
   * characters). Lines that break the letter rules (R72) are listed as the
   * user types, and Save waits until they're fixed. The original letter is
   * never saved, and it's dropped from this screen as soon as the template
   * is made. For the user's own template, a guide sits by the editor and
   * the template mode and note follow it (R98). Below, R83's letter focus,
   * saved apart from the template.
   * Used by Profile and by the wizard's Letter style step, where choosing
   * the built-in template saves it without the editor (quickBuiltIn, R99).
   */
  import { onDestroy, onMount } from 'svelte';

  import LetterFocus from './LetterFocus.svelte';
  import TemplateMode from './TemplateMode.svelte';

  import { api, type LetterTemplate, type TemplateFlag, type TemplateSource } from '../lib/api';
  import { errorMessage } from '../lib/errors';

  let { onsaved, quickBuiltIn = false }: { onsaved?: (t: LetterTemplate) => void; quickBuiltIn?: boolean } = $props();

  const MAX = 6000;
  const CHECK_DELAY_MS = 300;

  let current = $state<LetterTemplate | null>(null);
  // The template being edited, from the user's letter or the built-in one;
  // start is its text when editing began.
  let editing = $state<{ source: TemplateSource; text: string; start: string } | null>(null);
  let flags = $state<TemplateFlag[]>([]);
  let pasting = $state(false);
  let pasted = $state('');
  let busy = $state(false);
  let failure = $state('');
  let note = $state('');

  onMount(() => {
    api
      .letterTemplate()
      .then((t) => (current = t))
      .catch((err: unknown) => (failure = errorMessage(err)));
  });

  const over = $derived(editing ? [...editing.text].length > MAX : false);
  const length = $derived(editing ? [...editing.text].length : 0);

  // The rules are checked in Go as the user types, a moment after they stop.
  let checkTimer: ReturnType<typeof setTimeout> | undefined;
  let checkSeq = 0;
  function recheck(text: string): void {
    clearTimeout(checkTimer);
    const seq = ++checkSeq;
    checkTimer = setTimeout(() => {
      api
        .checkLetterTemplate(text)
        .then((f) => {
          if (seq === checkSeq) flags = f;
        })
        .catch((err: unknown) => (failure = errorMessage(err)));
    }, CHECK_DELAY_MS);
  }

  function edit(source: TemplateSource, text: string, found: TemplateFlag[]): void {
    editing = { source, text, start: text };
    flags = found;
    // The user's letter has done its job: nothing of it stays here.
    pasted = '';
    pasting = false;
    note = '';
  }

  async function run(action: () => Promise<void>): Promise<void> {
    busy = true;
    failure = '';
    note = '';
    try {
      await action();
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  const upload = (): Promise<void> =>
    run(async () => {
      const r = await api.templateFromLetterFile();
      if (!r.cancelled) edit('own', r.draft.text, r.draft.flags);
    });

  const fromPaste = (): Promise<void> =>
    run(async () => {
      const d = await api.templateFromLetterText(pasted);
      edit('own', d.text, d.flags);
    });

  const builtIn = (): Promise<void> =>
    run(async () => {
      const t = await api.builtInLetterTemplate();
      if (quickBuiltIn) {
        const saved = await api.saveLetterTemplate({ source: 'builtin', text: t.text });
        current = saved;
        note = 'Letters follow LeGaJ’s built-in template. Change it later in Profile › Letter style.';
        onsaved?.(saved);
        return;
      }
      edit('builtin', t.text, []);
    });

  function editCurrent(): void {
    if (!current) return;
    edit(current.source === 'own' ? 'own' : 'builtin', current.text, []);
    recheck(current.text);
  }

  onDestroy(() => clearTimeout(checkTimer));

  // The built-in template, once changed, is the user's own: saved as
  // built-in, the edits would be lost.
  const changedBuiltIn = $derived(editing?.source === 'builtin' && editing.text !== editing.start);
  // The guide and the mode are for the user's own template (D99).
  const ownEditing = $derived(editing?.source === 'own' || changedBuiltIn);

  const save = (): Promise<void> =>
    run(async () => {
      if (!editing) return;
      const saved = await api.saveLetterTemplate({ source: changedBuiltIn ? 'own' : editing.source, text: editing.text });
      current = saved;
      editing = null;
      flags = [];
      note = 'Saved. New letters follow this template.';
      onsaved?.(saved);
    });

  function cancel(): void {
    clearTimeout(checkTimer);
    checkSeq++;
    editing = null;
    flags = [];
    pasting = false;
    pasted = '';
  }
</script>

<div class="letter-style">
  {#if current && !editing}
    <p>
      Letters follow
      <strong>{current.source === 'own' ? 'your own template' : 'LeGaJ’s built-in template'}</strong>.
    </p>
  {/if}

  {#if !editing}
    <div class="actions">
      <button type="button" disabled={busy} onclick={upload}>Upload your letter…</button>
      <button type="button" class="secondary" disabled={busy} aria-expanded={pasting} onclick={() => (pasting = !pasting)}
        >Paste your letter</button
      >
      <button type="button" class="secondary" disabled={busy} onclick={builtIn}>Use the built-in template</button>
      {#if current}
        <button type="button" class="secondary" disabled={busy} onclick={editCurrent}>Edit the current template</button>
      {/if}
    </div>
    <p class="muted">
      A .docx, .pdf or .txt letter you wrote. Gemini turns it into a template with placeholders such as [Target
      Company]; the letter itself isn’t kept.
    </p>
    {#if pasting}
      <label class="field">
        <span>Your letter</span>
        <textarea autocomplete="off" rows="10" bind:value={pasted}></textarea>
      </label>
      <div class="actions">
        <button type="button" disabled={busy || pasted.trim() === ''} onclick={fromPaste}>Make a template</button>
      </div>
    {/if}
    {#if busy}<p class="muted" role="status">Working…</p>{/if}
  {:else}
    <label class="field">
      <span>Template ({editing.source === 'own' ? 'from your letter' : 'built in'})</span>
      <textarea
        autocomplete="off"
        rows="18"
        aria-invalid={over || flags.length > 0}
        aria-describedby={flags.length > 0 ? 'template-count template-flags' : 'template-count'}
        bind:value={editing.text}
        oninput={() => editing && recheck(editing.text)}
      ></textarea>
    </label>
    <p id="template-count" class={over ? 'error' : 'muted'}>
      {length.toLocaleString()} of {MAX.toLocaleString()} characters
    </p>
    {#if changedBuiltIn}<p class="muted">With your changes, it’s saved as your own template.</p>{/if}
    {#if ownEditing}
      <aside class="guide" role="note" aria-label="Template guide">
        <p>A template that works well:</p>
        <ul>
          <li>Keep four paragraphs between the greeting and the sign-off.</li>
          <li>Use [Target Company] and [Target Role] wherever the company and the role go.</li>
          <li>Keep it to one page.</li>
          <li>
            Loose, the default, follows its tone, style and structure in new words; Strict keeps its sentences and
            changes only the placeholders and the lines about the job and your achievements.
          </li>
        </ul>
      </aside>
    {/if}
    {#if flags.length > 0}
      <div class="flags" id="template-flags">
        <p>Fix these lines before saving:</p>
        <ul>
          {#each flags as f (f.line)}
            <li>Line {f.line}: {f.reason} <span class="muted">“{f.text}”</span></li>
          {/each}
        </ul>
      </div>
    {/if}
    <div class="actions">
      <button type="button" disabled={busy || over || flags.length > 0 || editing.text.trim() === ''} onclick={save}
        >Save template</button
      >
      <button type="button" class="secondary" disabled={busy} onclick={cancel}>Cancel</button>
    </div>
  {/if}

  {#if note}<p class="muted" role="status">{note}</p>{/if}
  {#if failure}<p class="error" role="alert">{failure}</p>{/if}

  {#if current?.source === 'own' && !editing}<TemplateMode />{/if}
  <LetterFocus />
</div>

<style>
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    margin: 0.5rem 0;
  }
  .guide {
    margin: 0.5rem 0;
    padding: 0.5rem 0.75rem;
    border-left: 4px solid var(--accent);
    background: var(--accent-soft);
  }
  .guide p {
    margin: 0;
  }
  .guide ul {
    margin: 0.25rem 0 0;
    padding-left: 1.1rem;
  }
  .flags ul {
    margin: 0.25rem 0 0;
    padding-left: 1.1rem;
  }
</style>
