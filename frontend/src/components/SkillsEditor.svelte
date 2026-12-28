<script lang="ts">
  /**
   * Skill groups. Items are typed as comma-separated text. The text is kept
   * as typed (per group) and the parsed list is written to the group, so a
   * comma is never undone by re-rendering. A group's row (R113) already
   * says all of it, so its title opens nothing.
   */
  import type { SkillGroup } from '../lib/api';
  import { skillGroupTitle } from '../lib/entryTitle';
  import EntryRow from './EntryRow.svelte';
  import EntrySection from './EntrySection.svelte';

  let { groups = $bindable(), onchange }: { groups: SkillGroup[]; onchange: () => void } = $props();

  // The entry just added, whose form opens at once.
  let added = $state.raw<SkillGroup>();
  const typed = new WeakMap<SkillGroup, string>();

  function itemsText(group: SkillGroup): string {
    return typed.get(group) ?? group.items.join(', ');
  }

  function onItems(group: SkillGroup, next: string): void {
    typed.set(group, next);
    group.items = next
      .split(',')
      .map((s) => s.trim())
      .filter((s) => s !== '');
  }

  function add(): void {
    groups.push({ category: '', items: [] });
    added = groups.at(-1);
    onchange();
  }

  function remove(index: number): void {
    groups.splice(index, 1);
    onchange();
  }
</script>

<EntrySection title="Skills" add="Add a skill group" onadd={add}>
  {#each groups as group, i (group)}
    {@const place = `Skill group ${i + 1}`}
    <EntryRow
      title={skillGroupTitle(group) || place}
      legend={place}
      line={group.items.join(', ')}
      fresh={group === added}
      onremove={() => remove(i)}
    >
      <div class="cols">
        <label class="field"><span>Category</span><input autocomplete="off" type="text" bind:value={group.category} /></label>
        <label class="field grow">
          <span>Skills (comma-separated)</span>
          <input autocomplete="off" type="text" value={itemsText(group)} oninput={(e) => onItems(group, e.currentTarget.value)} />
        </label>
      </div>
    </EntryRow>
  {/each}
</EntrySection>

<style>
  .grow {
    flex: 1;
  }
</style>
