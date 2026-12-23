<script lang="ts">
  /**
   * Check the saved profile, its named links included (R59), and say what
   * job you want (R65). A resume read was already checked and saved on the
   * Resume step (R64), so this step starts from what's saved. The target
   * role is saved exactly as typed (R7, U1).
   */
  import { onMount } from 'svelte';

  import UrlField from '../../components/UrlField.svelte';
  import { api, type Profile } from '../../lib/api';
  import { formatYearMonth } from '../../lib/dates';
  import { errorMessage } from '../../lib/errors';
  import { createValidity } from '../../lib/formValidity';

  let { onnext }: { onnext: () => void } = $props();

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

  const span = (s: string, e: string): string => [s, e].filter((x) => x !== '').join(' to ');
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
        {#each base.experiences as e (e)}
          <li>
            <b>{e.title}</b>{e.company ? `, ${e.company}` : ''}
            <span class="muted">{span(formatYearMonth(e.start), e.current ? 'now' : formatYearMonth(e.end))}</span>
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
{/if}
