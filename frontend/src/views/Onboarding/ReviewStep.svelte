<script lang="ts">
  /**
   * Check the saved profile, its named links included (R59), and say what
   * job you want (R65). A resume read was already checked and saved on the
   * Resume step (R64), so this step starts from what's saved. The target
   * role is saved exactly as typed (R7, U1). Each job's tags (R92) show as
   * chips to keep, remove or add; projects and Research entries (R93) are
   * never tagged by the reader, so when there are some the step asks
   * whether to tag them, with the profile's tags as quick picks. It ends
   * with Export as PDF (R104), which saves the step's changes first, since
   * only the saved profile is exported.
   */
  import { onMount } from 'svelte';

  import ResumeExport from '../../components/ResumeExport.svelte';
  import TagChips from '../../components/TagChips.svelte';
  import UrlField from '../../components/UrlField.svelte';
  import { api, type Profile } from '../../lib/api';
  import { formatYearMonth } from '../../lib/dates';
  import { errorMessage } from '../../lib/errors';
  import { createValidity } from '../../lib/formValidity';
  import { profileTags } from '../../lib/tags';

  let { onnext, onfolder }: { onnext: () => void; onfolder?: (() => void) | undefined } = $props();

  let base = $state<Profile | null>(null);
  let failure = $state('');
  let busy = $state(false);
  // A link that isn't a web address keeps Save off, as on Profile (R59).
  const invalid = createValidity();

  onMount(() => {
    api
      .getProfile()
      .then((saved) => {
        base = saved;
      })
      .catch((err: unknown) => {
        failure = errorMessage(err);
      });
  });

  async function save(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!base) return;
    busy = true;
    failure = '';
    try {
      await api.saveProfile($state.snapshot(base));
      onnext();
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  // Export as PDF saves first and stays on the step.
  async function saveFirst(): Promise<boolean> {
    if (!base || invalid.size > 0) return false;
    failure = '';
    try {
      await api.saveProfile($state.snapshot(base));
      return true;
    } catch (err) {
      failure = errorMessage(err);
      return false;
    }
  }

  const span = (s: string, e: string): string => [s, e].filter((x) => x !== '').join(' to ');
  const named = (...parts: string[]): string => parts.filter((p) => p.trim() !== '').join(', ');
  const tags = $derived(base ? profileTags(base) : []);
</script>

<h2>Check your profile</h2>
{#if !base}
  {#if failure}<p class="error" role="alert">{failure}</p>{:else}<p class="muted">Loading…</p>{/if}
{:else}
  <p>Fill in the basics now; the rest can wait. You can edit everything later on the Profile page.</p>
  <form autocomplete="off" onsubmit={save}>
    <div class="cols">
      <label class="field"><span>Full name</span><input autocomplete="off" type="text" bind:value={base.fullName} /></label>
      <label class="field"><span>Email</span><input autocomplete="off" type="email" bind:value={base.email} /></label>
      <label class="field"><span>Phone</span><input autocomplete="off" type="tel" bind:value={base.phone} /></label>
      <label class="field"><span>Location</span><input autocomplete="off" type="text" bind:value={base.location} /></label>
    </div>
    <div class="cols">
      <UrlField label="LinkedIn" bind:value={base.linkedIn} />
      <UrlField label="GitHub" bind:value={base.gitHub} />
      <UrlField label="Portfolio or website" bind:value={base.website} />
    </div>
    <label class="field">
      <span>Target role (the job you’re looking for)</span>
      <input autocomplete="off" type="text" bind:value={base.targetRole} />
    </label>

    {#if base.experiences.length > 0}
      <h3>Experience</h3>
      <ul>
        {#each base.experiences as e, i (e)}
          <li>
            <b>{e.title}</b>{e.company ? `, ${e.company}` : ''}
            <span class="muted">{span(formatYearMonth(e.start), e.current ? 'now' : formatYearMonth(e.end))}</span>
            <TagChips tags={e.tags} all={tags} name={named(e.title, e.company) || `Experience ${i + 1}`} onchange={(next) => (e.tags = next)} />
          </li>
        {/each}
      </ul>
    {/if}
    {#if base.projects.length > 0}
      <h3>Projects</h3>
      <p>
        Tag your projects? A tag says what kind of job an entry fits, so letters for that kind of job can feature it. Pick one
        of your tags or type a new one, or leave them untagged.
      </p>
      <ul>
        {#each base.projects as pr, i (pr)}
          <li>
            <b>{pr.name}</b>
            <TagChips tags={pr.tags} all={tags} name={pr.name || `Project ${i + 1}`} onchange={(next) => (pr.tags = next)} />
          </li>
        {/each}
      </ul>
    {/if}
    {#if base.research.length > 0}
      <h3>Research</h3>
      <p>
        Tag your research? A tag says what kind of job an entry fits, so letters for that kind of job can feature it. Pick one
        of your tags or type a new one, or leave them untagged.
      </p>
      <ul>
        {#each base.research as r, i (r)}
          <li>
            <b>{r.name}</b>
            <TagChips tags={r.tags} all={tags} name={r.name || `Research ${i + 1}`} onchange={(next) => (r.tags = next)} />
          </li>
        {/each}
      </ul>
    {/if}
    {#if base.education.length > 0}
      <h3>Education</h3>
      <ul>
        {#each base.education as e (e)}
          <li><b>{e.degree}</b>{e.school ? `, ${e.school}` : ''}</li>
        {/each}
      </ul>
    {/if}
    {#if base.skills.length > 0}
      <h3>Skills</h3>
      <p>{base.skills.flatMap((g) => g.items).join(', ')}</p>
    {/if}

    {#if failure}<p class="error" role="alert">{failure}</p>{/if}
    <div class="actions">
      <button type="submit" disabled={busy || invalid.size > 0}>Save profile</button>
      <button type="button" class="secondary" onclick={onnext}>Skip for now</button>
    </div>
  </form>
  <ResumeExport label="Export as PDF" disabled={busy || invalid.size > 0} prepare={saveFirst} {onfolder} />
{/if}
