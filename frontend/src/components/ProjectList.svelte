<script lang="ts">
  /**
   * Projects (R60): name, description, technologies, link and details, up
   * to 20. Technologies are typed comma-separated and details one per line;
   * the text stays as typed, so a comma or a new line is never undone by
   * re-rendering. The resume reader fills them, but never their tags (R92):
   * a project is tagged by hand, from the profile's tags (tags) or a new one.
   * Research entries (R93) have the same fields and limits, so kind
   * 'research' lists them with this component, named as research.
   */
  import type { Project } from '../lib/api';
  import { PROFILE_LIMITS, linesOf } from '../lib/profileLimits';
  import TagChips from './TagChips.svelte';
  import UrlField from './UrlField.svelte';

  let {
    items = $bindable(),
    tags,
    onchange,
    kind = 'projects',
  }: { items: Project[]; tags: string[]; onchange: () => void; kind?: 'projects' | 'research' } = $props();

  const names = {
    projects: { entry: 'Project', add: 'Add project', count: 'projects' },
    research: { entry: 'Research', add: 'Add research', count: 'research entries' },
  } as const;
  const label = $derived(names[kind]);
  const limit = $derived(PROFILE_LIMITS[kind]);
  const full = $derived(items.length >= limit);
  const typedTechs = new WeakMap<Project, string>();

  const blank = (): Project => ({ id: '', name: '', description: '', technologies: [], link: '', details: [], tags: [] });

  function techsText(p: Project): string {
    return typedTechs.get(p) ?? p.technologies.join(', ');
  }

  function onTechs(p: Project, next: string): void {
    typedTechs.set(p, next);
    p.technologies = next
      .split(',')
      .map((s) => s.trim())
      .filter((s) => s !== '');
  }

  function add(): void {
    if (full) return;
    items.push(blank());
    onchange();
  }

  function remove(index: number): void {
    items.splice(index, 1);
    onchange();
  }
</script>

{#each items as project, i (project)}
  <fieldset class="item">
    <legend>{label.entry} {i + 1}</legend>
    <div class="cols">
      <label class="field">
        <span>Name</span>
        <input autocomplete="off" type="text" maxlength={PROFILE_LIMITS.short} bind:value={project.name} />
      </label>
      <div class="grow"><UrlField label="Link" bind:value={project.link} /></div>
    </div>
    <label class="field">
      <span>Description</span>
      <textarea autocomplete="off" rows="2" maxlength={PROFILE_LIMITS.bullet} bind:value={project.description}></textarea>
    </label>
    <label class="field">
      <span>Technologies (comma-separated, up to {PROFILE_LIMITS.techs})</span>
      <input
        autocomplete="off"
        type="text"
        aria-invalid={project.technologies.length > PROFILE_LIMITS.techs}
        value={techsText(project)}
        oninput={(e) => onTechs(project, e.currentTarget.value)}
      />
    </label>
    <label class="field">
      <span>Details (one per line, up to {PROFILE_LIMITS.details})</span>
      <textarea
        autocomplete="off"
        rows="3"
        value={project.details.join('\n')}
        oninput={(e) => (project.details = linesOf(e.currentTarget.value))}
      ></textarea>
    </label>
    <TagChips
      tags={project.tags}
      all={tags}
      name={project.name.trim() || `${label.entry} ${i + 1}`}
      onchange={(next) => {
        project.tags = next;
        onchange();
      }}
    />
    <p><button type="button" class="secondary" onclick={() => remove(i)}>Remove</button></p>
  </fieldset>
{/each}
<p class="add">
  <button type="button" class="secondary" disabled={full} onclick={add}>{label.add}</button>
  <span class="muted">{items.length} of {limit} {label.count}</span>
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
