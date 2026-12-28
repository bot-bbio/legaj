<script lang="ts">
  /**
   * Arrange sections' list (R121): each section the saved profile prints
   * under a heading keeps its own heading or goes under another's, mix and
   * match, one level deep. A section with others under it shows its group's
   * heading, editable. Every change saves at once; the next export reads it.
   */
  import { api, type ResumeArrangement, type ResumeGroup } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { choicesFor, headingOf, isLead, leadOf, MAX_GROUP_HEADING, placeUnder, withHeading } from '../lib/resumeLayout';
  import { resumeLayoutStore } from '../lib/stores/resumeLayout';

  const id = $props.id();
  let busy = $state(false);
  let failure = $state('');

  /**
   * Saves the groups; false when Go refused them (the message shows). The
   * list stays off until the store has read them back: the next change is
   * built from the store, so it must hold this one first.
   */
  async function save(groups: ResumeGroup[]): Promise<boolean> {
    busy = true;
    failure = '';
    try {
      await api.saveResumeLayout({ groups });
      return true;
    } catch (err) {
      failure = errorMessage(err);
      return false;
    } finally {
      await resumeLayoutStore.refresh();
      busy = false;
    }
  }

  async function moved(a: ResumeArrangement, key: string, select: HTMLSelectElement): Promise<void> {
    if (!(await save(placeUnder(a, key, select.value)))) select.value = leadOf(a.groups, key);
  }

  async function renamed(a: ResumeArrangement, lead: string, input: HTMLInputElement): Promise<void> {
    if (!(await save(withHeading(a.groups, lead, input.value)))) input.value = headingOf(a.groups, lead);
  }
</script>

<div class="arrange">
  {#if $resumeLayoutStore.status === 'loading'}
    <p class="muted">Loading your sections…</p>
  {:else if $resumeLayoutStore.status === 'error'}
    <p class="error" role="alert">{$resumeLayoutStore.message}</p>
  {:else if $resumeLayoutStore.data.parts.length < 2}
    <p class="muted">Save two sections or more in your profile to group them under one heading.</p>
  {:else}
    {@const a = $resumeLayoutStore.data}
    <p class="muted">Put a section under another one’s heading to save space. Changes are saved at once and used by your next export.</p>
    <ul>
      {#each a.parts as part, i (part.id)}
        {@const lead = isLead(a.groups, part.id)}
        <li>
          <label for="{id}-{i}">{part.title}</label>
          <select
            id="{id}-{i}"
            value={leadOf(a.groups, part.id)}
            disabled={busy || lead}
            onchange={(e) => moved(a, part.id, e.currentTarget)}
          >
            <option value="">Its own heading</option>
            {#each choicesFor(a, part.id) as c (c.id)}<option value={c.id}>Under {c.title}</option>{/each}
          </select>
          {#if lead}
            <span class="muted" aria-hidden="true">Heading</span>
            <input
              type="text"
              autocomplete="off"
              aria-label="Heading for {part.title}"
              maxlength={MAX_GROUP_HEADING}
              value={headingOf(a.groups, part.id)}
              disabled={busy}
              onchange={(e) => renamed(a, part.id, e.currentTarget)}
            />
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if failure}<p class="error" role="alert">{failure}</p>{/if}
</div>

<style>
  .arrange {
    margin-bottom: 0.75rem;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 0.5rem;
  }
  li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 0.75rem;
  }
  label {
    flex: 0 0 14rem;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  input {
    flex: 1 1 16rem;
    min-width: 0;
  }
</style>
