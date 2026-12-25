<script lang="ts">
  import AnswerBank from '../components/AnswerBank.svelte';
  import EducationList from '../components/EducationList.svelte';
  import ExperienceList from '../components/ExperienceList.svelte';
  import ExtraSections from '../components/ExtraSections.svelte';
  import LetterStyle from '../components/LetterStyle.svelte';
  import LinksEditor from '../components/LinksEditor.svelte';
  import ProjectList from '../components/ProjectList.svelte';
  import ResumeCard from '../components/ResumeCard.svelte';
  import SkillsEditor from '../components/SkillsEditor.svelte';
  import { api, type Profile } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { createValidity } from '../lib/formValidity';
  import { profileStore } from '../lib/stores/profile';
  import { profileTags } from '../lib/tags';
  import ReRead from './Profile/ReRead.svelte';

  // The form edits a draft that follows the store until the user changes
  // something (R3). Saving sends the whole profile (R9).
  let draft = $state<Profile | null>(null);
  let dirty = $state(false);
  let saving = $state(false);
  let saved = $state(false);
  let saveError = $state('');
  const invalid = createValidity();
  // Re-read my resume shows its comparison in place of the form (R64).
  let rereading = $state(false);

  // Replace the draft only when the stored profile actually changed: a
  // refresh with identical data must not re-mount inputs and steal focus.
  let applied = '';
  $effect(() => {
    const s = $profileStore;
    if (s.status !== 'ready' || dirty) return;
    const json = JSON.stringify(s.data);
    if (json !== applied) {
      applied = json;
      draft = structuredClone(s.data);
    }
  });

  function markDirty(): void {
    dirty = true;
    saved = false;
  }

  async function save(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    if (!draft || invalid.size > 0) return;
    saving = true;
    saveError = '';
    try {
      const stored = await api.saveProfile($state.snapshot(draft));
      applied = JSON.stringify(stored);
      draft = structuredClone(stored);
      dirty = false;
      saved = true;
    } catch (err) {
      saveError = errorMessage(err);
    } finally {
      saving = false;
    }
  }
</script>

<h1>Profile</h1>

<ResumeCard onreread={rereading ? undefined : () => (rereading = true)} rereadBlocked={dirty} />

{#if rereading}
  <ReRead onclose={() => (rereading = false)} />
{:else if $profileStore.status === 'loading'}
  <p class="muted">Loading…</p>
{:else if $profileStore.status === 'error'}
  <p class="error">{$profileStore.message}</p>
{:else if draft}
  <form autocomplete="off" onsubmit={save} oninput={markDirty} onchange={markDirty}>
    <section class="card">
      <h2>About you</h2>
      <div class="cols">
        <label class="field"><span>Full name</span><input type="text" autocomplete="off" bind:value={draft.fullName} /></label>
        <label class="field"><span>Email</span><input type="email" autocomplete="off" bind:value={draft.email} /></label>
        <label class="field"><span>Phone</span><input type="tel" autocomplete="off" bind:value={draft.phone} /></label>
      </div>
      <div class="cols">
        <label class="field"><span>Location</span><input autocomplete="off" type="text" bind:value={draft.location} /></label>
        <label class="field"><span>Headline</span><input autocomplete="off" type="text" bind:value={draft.headline} /></label>
        <label class="field"><span>Target role</span><input autocomplete="off" type="text" bind:value={draft.targetRole} /></label>
      </div>
      <label class="field"><span>Summary</span><textarea autocomplete="off" rows="3" bind:value={draft.summary}></textarea></label>
      <h3>Links</h3>
      <LinksEditor
        bind:linkedIn={draft.linkedIn}
        bind:gitHub={draft.gitHub}
        bind:website={draft.website}
        bind:links={draft.links}
        onchange={markDirty}
      />
    </section>

    <section class="card">
      <h2>Experience</h2>
      <ExperienceList bind:items={draft.experiences} tags={profileTags(draft)} onchange={markDirty} />
    </section>

    <section class="card">
      <h2>Education</h2>
      <EducationList bind:items={draft.education} onchange={markDirty} />
    </section>

    <section class="card">
      <h2>Projects</h2>
      <ProjectList bind:items={draft.projects} tags={profileTags(draft)} onchange={markDirty} />
    </section>

    <section class="card">
      <h2>Research</h2>
      <ProjectList kind="research" bind:items={draft.research} tags={profileTags(draft)} onchange={markDirty} />
    </section>

    <section class="card">
      <h2>Skills</h2>
      <SkillsEditor bind:groups={draft.skills} onchange={markDirty} />
    </section>

    <section class="card">
      <h2>Extra sections</h2>
      <p class="muted">Certifications, awards, languages: anything else your resume lists.</p>
      <ExtraSections bind:items={draft.sections} onchange={markDirty} />
    </section>

    <div class="bar">
      <button type="submit" disabled={!dirty || saving || invalid.size > 0}>Save profile</button>
      {#if invalid.size > 0}<span class="error">Fix the highlighted fields first.</span>{/if}
      {#if saved}<span class="muted">Saved.</span>{/if}
      {#if saveError}<span class="error" role="alert">{saveError}</span>{/if}
    </div>
  </form>
{/if}

<section class="card aside" aria-labelledby="letter-style-title">
  <h2 id="letter-style-title">Letter style</h2>
  <p class="muted">The template every new letter follows: yours, made from a letter you wrote, or LeGaJ’s.</p>
  <LetterStyle />
</section>

<section class="card aside" aria-labelledby="answer-bank-title">
  <h2 id="answer-bank-title">Answer bank</h2>
  <p class="muted">Every answer you approve in a job's Answers section, kept even after the job is deleted.</p>
  <AnswerBank />
</section>

<style>
  form {
    max-width: 56rem;
  }
  .aside {
    max-width: 56rem;
    margin-top: 1.5rem;
  }
  .bar {
    position: sticky;
    bottom: 0;
    display: flex;
    align-items: center;
    gap: 1rem;
    padding: 0.75rem 0;
    background: var(--bg);
  }
</style>
