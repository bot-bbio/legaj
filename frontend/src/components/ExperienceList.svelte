<script lang="ts">
  /**
   * Experience (R9): each job, its dates and what was done, and its tags
   * (R92), the kinds of job it shows, as short rows (R113). tags is the
   * profile's tags, offered as quick picks.
   */
  import type { Experience } from '../lib/api';
  import { readableSpan } from '../lib/dates';
  import DateField from './DateField.svelte';
  import EntryRow from './EntryRow.svelte';
  import EntrySection from './EntrySection.svelte';
  import TagChips from './TagChips.svelte';

  let {
    items = $bindable(),
    tags,
    onchange,
  }: { items: Experience[]; tags: string[]; onchange: () => void } = $props();

  // The entry just added, whose form opens at once.
  let added = $state.raw<Experience>();

  const named = (...parts: string[]): string => parts.map((p) => p.trim()).filter((p) => p !== '').join(', ');
  const points = (exp: Experience): string[] => exp.bullets.filter((b) => b.trim() !== '');

  const blank = (): Experience => ({
    id: '',
    company: '',
    title: '',
    location: '',
    start: { year: 0, month: 0 },
    end: { year: 0, month: 0 },
    current: false,
    bullets: [],
    tags: [],
  });

  function add(): void {
    items.push(blank());
    added = items.at(-1);
    onchange();
  }

  function remove(index: number): void {
    items.splice(index, 1);
    onchange();
  }
</script>

<EntrySection title="Experience" add="Add a job" onadd={add}>
  {#each items as exp, i (exp)}
    {@const place = `Experience ${i + 1}`}
    {@const title = named(exp.title, exp.company) || place}
    {#snippet details()}
      <ul>
        {#each points(exp) as point, n (n)}<li>{point}</li>{/each}
      </ul>
    {/snippet}
    <EntryRow
      {title}
      legend={place}
      line={readableSpan(exp.start, exp.end, { current: exp.current })}
      tags={exp.tags}
      details={points(exp).length > 0 ? details : undefined}
      fresh={exp === added}
      onremove={() => remove(i)}
    >
      <div class="cols">
        <label class="field"><span>Company</span><input autocomplete="off" type="text" bind:value={exp.company} /></label>
        <label class="field"><span>Title</span><input autocomplete="off" type="text" bind:value={exp.title} /></label>
        <label class="field"><span>Location</span><input autocomplete="off" type="text" bind:value={exp.location} /></label>
      </div>
      <div class="cols">
        <DateField label="Start" bind:value={exp.start} />
        {#if !exp.current}
          <DateField label="End" bind:value={exp.end} />
        {/if}
        <label class="check">
          <input
            type="checkbox"
            bind:checked={exp.current}
            onchange={() => {
              if (exp.current) exp.end = { year: 0, month: 0 };
            }}
          />
          <span>I work here now</span>
        </label>
      </div>
      <label class="field">
        <span>What you did (one point per line)</span>
        <textarea autocomplete="off" rows="4" value={exp.bullets.join('\n')} oninput={(e) => (exp.bullets = e.currentTarget.value.split('\n'))}
        ></textarea>
      </label>
      <TagChips
        tags={exp.tags}
        all={tags}
        name={title}
        onchange={(next) => {
          exp.tags = next;
          onchange();
        }}
      />
    </EntryRow>
  {/each}
</EntrySection>
