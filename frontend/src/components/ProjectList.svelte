<script lang="ts">
  /**
   * Projects (R60): name, description, technologies, link and details, up
   * to 20. Technologies are typed comma-separated and details one per line;
   * the text stays as typed, so a comma or a new line is never undone by
   * re-rendering. The resume reader fills them, but never their tags (R92):
   * a project is tagged by hand, from the profile's tags (tags) or a new one.
   * Research entries (R93) have the same fields and limits, so kind
   * 'research' lists them with this component, named as research. Each is a
   * short row (R113).
   */
  import type { Project } from '../lib/api';
  import { projectTitle } from '../lib/entryTitle';
  import { PROFILE_LIMITS, linesOf } from '../lib/profileLimits';
  import EntryRow from './EntryRow.svelte';
  import EntrySection from './EntrySection.svelte';
  import TagChips from './TagChips.svelte';
  import UrlField from './UrlField.svelte';

  let {
    items = $bindable(),
    tags,
    onchange,
    kind = 'projects',
  }: { items: Project[]; tags: string[]; onchange: () => void; kind?: 'projects' | 'research' } = $props();

  const names = {
    projects: { title: 'Projects', entry: 'Project', add: 'Add a project', count: 'projects' },
    research: { title: 'Research', entry: 'Research', add: 'Add research', count: 'research entries' },
  } as const;
  const label = $derived(names[kind]);
  const limit = $derived(PROFILE_LIMITS[kind]);
  const full = $derived(items.length >= limit);
  const typedTechs = new WeakMap<Project, string>();

  // The entry just added, whose form opens at once.
  let added = $state.raw<Project>();

  const points = (p: Project): string[] => p.details.filter((d) => d.trim() !== '');
  const says = (p: Project): boolean => p.description.trim() !== '' || p.link.trim() !== '' || points(p).length > 0;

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
    added = items.at(-1);
    onchange();
  }

  function remove(index: number): void {
    items.splice(index, 1);
    onchange();
  }
</script>

<EntrySection title={label.title} add={label.add} onadd={add} {full} count="{items.length} of {limit} {label.count}">
  {#each items as project, i (project)}
    {@const place = `${label.entry} ${i + 1}`}
    {@const title = projectTitle(project) || place}
    {#snippet details()}
      {#if project.description.trim() !== ''}<p>{project.description}</p>{/if}
      {#if project.link.trim() !== ''}<p>{project.link}</p>{/if}
      <ul>
        {#each points(project) as point, n (n)}<li>{point}</li>{/each}
      </ul>
    {/snippet}
    <EntryRow
      {title}
      legend={place}
      line={project.technologies.join(', ')}
      tags={project.tags}
      details={says(project) ? details : undefined}
      fresh={project === added}
      onremove={() => remove(i)}
    >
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
        name={title}
        onchange={(next) => {
          project.tags = next;
          onchange();
        }}
      />
    </EntryRow>
  {/each}
</EntrySection>

<style>
  .grow {
    flex: 1;
  }
</style>
