<script lang="ts">
  /**
   * Letter focus (R83): which of the user's roles a letter features when the
   * job doesn't match one of their tags (R94's Default), how many roles it
   * mentions, the key skills that connect them, and the narrative style
   * (R95). Every answer has a
   * default, so skipping still gives a working letter. Saved apart from the
   * template, to the letter preferences; they apply to the next draft.
   */
  import { onMount } from 'svelte';

  import { api, type LetterPrefsView } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { cleanTag, tagKey } from '../lib/tags';

  const MAX_COUNT = 3;
  const MAX_EMPHASIS = 2;
  const MAX_SKILLS = 5;
  const MAX_SKILL_LENGTH = 60;

  /** The narrative styles (R95, D97), each with a one-line example. Depth, the default, adds nothing to V1's plan. */
  const STYLES = [
    { id: 'depth', name: 'Depth', example: 'Your featured role carries the middle of the letter, told in depth.' },
    { id: 'growth', name: 'Growth story', example: 'Your earlier role first, then what it led to in the featured one.' },
    { id: 'bridge', name: 'Skills bridge', example: 'Each key skill, shown in a different role.' },
  ];

  let view = $state<LetterPrefsView | null>(null);
  let count = $state(2);
  let emphasis = $state<string[]>([]);
  let skills = $state<string[]>([]);
  let style = $state('depth');
  let typed = $state('');
  let dirty = $state(false);
  let busy = $state(false);
  let failure = $state('');
  let note = $state('');

  /** The form starts from what's saved; with no emphasis saved, the current (or most recent) role is pre-selected. */
  function load(v: LetterPrefsView): void {
    view = v;
    count = Math.min(v.count, Math.max(v.roles.length, 1));
    const known = new Set(v.roles.map((r) => r.id));
    emphasis = v.emphasis.filter((id) => known.has(id));
    const first = v.roles[0];
    if (emphasis.length === 0 && first) emphasis = [first.id];
    skills = [...v.keySkills];
    style = v.style;
    dirty = false;
  }

  onMount(() => {
    api
      .letterPrefs()
      .then(load)
      .catch((err: unknown) => (failure = errorMessage(err)));
  });

  const counts = $derived(view ? Array.from({ length: Math.min(MAX_COUNT, view.roles.length) }, (_, i) => i + 1) : []);
  const chosen = $derived(new Set(skills.map(tagKey)));
  const picks = $derived(view ? view.skills.filter((s) => !chosen.has(tagKey(s))) : []);

  /**
   * Whether a style can apply with these answers: Growth story needs two roles to mention, Skills bridge a key
   * skill. A job's letter rechecks at draft time (R95).
   */
  function offered(id: string): boolean {
    if (id === 'growth') return count >= 2;
    if (id === 'bridge') return skills.length > 0;
    return id === 'depth';
  }

  /** The style letters use, and the one checked and saved: a saved style that can't apply reads as Depth. */
  const shown = $derived(offered(style) ? style : 'depth');

  function changed(): void {
    dirty = true;
    note = '';
    failure = '';
  }

  function toggle(id: string, on: boolean): void {
    emphasis = on ? [...emphasis, id] : emphasis.filter((e) => e !== id);
    changed();
  }

  function addSkill(raw: string): void {
    const skill = cleanTag(raw);
    if (skill === '' || skills.length >= MAX_SKILLS) return;
    typed = '';
    if (chosen.has(tagKey(skill))) return;
    skills = [...skills, skill];
    changed();
  }

  function removeSkill(index: number): void {
    skills = skills.filter((_, i) => i !== index);
    changed();
  }

  function onkeydown(e: KeyboardEvent): void {
    if (e.key === 'Enter') {
      e.preventDefault(); // Enter adds the skill; Save saves
      addSkill(typed);
    }
  }

  async function save(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    busy = true;
    failure = '';
    try {
      load(await api.saveLetterPrefs({ count, emphasis, keySkills: skills, style: shown }));
      note = 'Saved. New letters use this focus.';
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

{#if view}
  <form class="focus" autocomplete="off" onsubmit={save} aria-labelledby="letter-focus-title">
    <h3 id="letter-focus-title">Letter focus</h3>
    <p class="muted">
      When a job’s title and description name one of your tags, a letter features the roles tagged with it. Otherwise
      it features the roles you emphasize here. Each answer has a default, so you can skip them.
    </p>

    {#if counts.length > 1}
      <fieldset>
        <legend>How many roles to mention</legend>
        <div class="row">
          {#each counts as n (n)}
            <label class="choice">
              <input type="radio" name="letter-count" value={n} bind:group={count} onchange={changed} />
              {n}
            </label>
          {/each}
        </div>
      </fieldset>
    {/if}

    {#if view.roles.length > 0}
      <fieldset>
        <legend>Which roles to emphasize</legend>
        <p class="muted">Pick one or two.</p>
        {#each view.roles as role (role.id)}
          {@const on = emphasis.includes(role.id)}
          <label class="choice">
            <input
              type="checkbox"
              checked={on}
              disabled={(on && emphasis.length === 1) || (!on && emphasis.length >= MAX_EMPHASIS)}
              onchange={(e) => toggle(role.id, e.currentTarget.checked)}
            />
            {role.label}
          </label>
        {/each}
        {#if view.emphasisGone}
          <p class="notice" role="status">
            A role you emphasized is no longer in your profile, so letters use your current role, or your most recent
            one.
          </p>
        {/if}
      </fieldset>
    {/if}

    <fieldset>
      <legend>Key skills that connect your roles</legend>
      <p class="muted">Optional: up to {MAX_SKILLS}. You can do this later in Profile.</p>
      <div class="row" role="group" aria-label="Key skills">
        {#each skills as skill, i (skill)}
          <button type="button" class="chip" aria-label="Remove key skill {skill}" onclick={() => removeSkill(i)}>
            {skill} <span aria-hidden="true">×</span>
          </button>
        {/each}
        {#if skills.length < MAX_SKILLS}
          {#each picks as skill (skill)}
            <button type="button" class="chip pick" aria-label="Add key skill {skill}" onclick={() => addSkill(skill)}
              >+ {skill}</button
            >
          {/each}
          <input
            type="text"
            autocomplete="off"
            maxlength={MAX_SKILL_LENGTH}
            placeholder="Add a key skill"
            aria-label="New key skill"
            bind:value={typed}
            {onkeydown}
          />
          <button type="button" class="secondary" disabled={cleanTag(typed) === ''} onclick={() => addSkill(typed)}
            >Add skill</button
          >
        {/if}
      </div>
    </fieldset>

    <fieldset>
      <legend>Narrative style</legend>
      {#each STYLES as s (s.id)}
        <label class="choice style">
          <input
            type="radio"
            name="letter-style"
            value={s.id}
            checked={shown === s.id}
            disabled={!offered(s.id)}
            onchange={() => {
              style = s.id;
              changed();
            }}
          />
          <span><strong>{s.name}</strong> <span class="example">{s.example}</span></span>
        </label>
      {/each}
      {#if count < 2}<p class="muted">Growth story needs two or more roles to mention.</p>{/if}
      <!-- A job that matches no tag features only the emphasized roles (R94's Default): with one, its letter uses Depth (R95). -->
      {#if shown === 'growth' && emphasis.length < 2}
        <p class="muted">With one role emphasized, jobs that match none of your tags use Depth. Emphasize two roles for Growth story there too.</p>
      {/if}
      {#if skills.length === 0}<p class="muted">Skills bridge needs at least one key skill.</p>{/if}
    </fieldset>

    <div class="actions">
      <button type="submit" disabled={!dirty || busy}>Save letter focus</button>
    </div>
    {#if note}<p class="muted" role="status">{note}</p>{/if}
  </form>
{/if}
{#if failure}<p class="error" role="alert">{failure}</p>{/if}

<style>
  .focus {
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
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem 1rem;
  }
  .choice {
    display: flex;
    align-items: center;
    gap: 0.4rem;
  }
  .style {
    align-items: flex-start;
    margin: 0.3rem 0;
  }
  .example {
    display: block;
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
  input[type='text'] {
    width: 12rem;
  }
  .notice {
    padding: 0.5rem 0.75rem;
    border-radius: 6px;
    background: var(--accent-soft);
  }
  .actions {
    margin: 0.5rem 0;
  }
</style>
