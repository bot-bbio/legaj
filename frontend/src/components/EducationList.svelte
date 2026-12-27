<script lang="ts">
  /** Education (R9, R60): each school, as short rows (R113). */
  import type { Education } from '../lib/api';
  import { readableSpan } from '../lib/dates';
  import { PROFILE_LIMITS } from '../lib/profileLimits';
  import DateField from './DateField.svelte';
  import EntryRow from './EntryRow.svelte';
  import EntrySection from './EntrySection.svelte';

  let { items = $bindable(), onchange }: { items: Education[]; onchange: () => void } = $props();

  // The entry just added, whose form opens at once.
  let added = $state.raw<Education>();

  const named = (...parts: string[]): string => parts.map((p) => p.trim()).filter((p) => p !== '').join(', ');

  const blank = (): Education => ({
    id: '',
    school: '',
    degree: '',
    field: '',
    location: '',
    start: { year: 0, month: 0 },
    end: { year: 0, month: 0 },
    gpa: '',
    details: '',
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

<EntrySection title="Education" add="Add a school" onadd={add}>
  {#each items as edu, i (edu)}
    {@const place = `Education ${i + 1}`}
    {#snippet details()}
      {#if edu.gpa.trim() !== ''}<p>GPA: {edu.gpa}</p>{/if}
      {#if edu.details.trim() !== ''}<p class="text">{edu.details}</p>{/if}
    {/snippet}
    <EntryRow
      title={named([edu.degree, edu.field].map((s) => s.trim()).filter((s) => s !== '').join(' '), edu.school) || place}
      legend={place}
      line={readableSpan(edu.start, edu.end, { yearsOnly: true })}
      details={edu.gpa.trim() !== '' || edu.details.trim() !== '' ? details : undefined}
      fresh={edu === added}
      onremove={() => remove(i)}
    >
      <div class="cols">
        <label class="field"><span>School</span><input autocomplete="off" type="text" bind:value={edu.school} /></label>
        <label class="field"><span>Degree</span><input autocomplete="off" type="text" bind:value={edu.degree} /></label>
        <label class="field"><span>Field of study</span><input autocomplete="off" type="text" bind:value={edu.field} /></label>
      </div>
      <div class="cols">
        <label class="field"><span>Location</span><input autocomplete="off" type="text" bind:value={edu.location} /></label>
        <DateField label="Start" bind:value={edu.start} />
        <DateField label="End" bind:value={edu.end} />
        <label class="field">
          <span>GPA (as written, up to {PROFILE_LIMITS.gpa} characters)</span>
          <input autocomplete="off" type="text" maxlength={PROFILE_LIMITS.gpa} bind:value={edu.gpa} />
        </label>
      </div>
      <label class="field">
        <span>Details (honours, thesis, relevant courses)</span>
        <textarea autocomplete="off" rows="2" bind:value={edu.details}></textarea>
      </label>
    </EntryRow>
  {/each}
</EntrySection>

<style>
  .text {
    white-space: pre-line;
  }
</style>
