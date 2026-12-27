<script lang="ts">
  /**
   * Profile (R9), in four tabs (R113): Resume, Experiences, Letter and
   * Answer bank. Every tab stays mounted and the others are hidden, never
   * removed: they share one draft, a field reports itself to the form only
   * while it exists (formValidity), and a half-made letter template must
   * survive a visit to another tab and a cancelled re-read. Letter style
   * has forms of its own and forms can't nest, so Save profile sits outside
   * the profile's form and names it.
   */
  import { flushSync } from 'svelte';

  import AnswerBank from '../components/AnswerBank.svelte';
  import EducationList from '../components/EducationList.svelte';
  import ExperienceList from '../components/ExperienceList.svelte';
  import ExtraSections from '../components/ExtraSections.svelte';
  import LetterStyle from '../components/LetterStyle.svelte';
  import LinksEditor from '../components/LinksEditor.svelte';
  import ProjectList from '../components/ProjectList.svelte';
  import ResumeCard from '../components/ResumeCard.svelte';
  import SkillsEditor from '../components/SkillsEditor.svelte';
  import SubTabs from '../components/SubTabs.svelte';
  import { api, type Profile } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { createValidity } from '../lib/formValidity';
  import { profileStore } from '../lib/stores/profile';
  import { profileTags } from '../lib/tags';
  import ReRead from './Profile/ReRead.svelte';

  const TABS = [
    { id: 'resume', label: 'Resume' },
    { id: 'experiences', label: 'Experiences' },
    { id: 'letter', label: 'Letter' },
    { id: 'answers', label: 'Answer bank' },
  ] as const;
  type TabId = (typeof TABS)[number]['id'];
  let tab = $state<TabId>('resume');
  let form = $state<HTMLFormElement>();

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

  // The profile's own tabs always offer Save; the others only while something is unsaved.
  const onForm = $derived(tab === 'resume' || tab === 'experiences');
  const showBar = $derived($profileStore.status === 'ready' && draft !== null && (onForm || dirty || saving || saveError !== ''));

  /** Opens the tab that holds a field, at once: a hidden field can't take the focus. */
  function reveal(field: Element): void {
    const holder = field.closest<HTMLElement>('[data-tab]')?.dataset['tab'];
    const found = TABS.find((t) => t.id === holder);
    if (found && found.id !== tab) flushSync(() => (tab = found.id));
  }

  function showInvalid(): void {
    const field = form?.querySelector<HTMLElement>('[aria-invalid="true"]');
    if (!field) return;
    reveal(field);
    field.focus();
  }

  // The browser refuses to save a bad email and says so at the field, but
  // says nothing when the field is hidden: its tab opens first. Only for the
  // first bad field, which is the one the browser points at.
  function onInvalid(e: Event): void {
    if (e.target instanceof Element && e.target === form?.querySelector('input:invalid, textarea:invalid')) reveal(e.target);
  }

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

{#if rereading}
  <ReRead onclose={() => (rereading = false)} />
{/if}

<div hidden={rereading}>
  <SubTabs tabs={TABS} selected={tab} name="profile" label="Profile" onselect={(id) => (tab = id)} />

  <div role="tabpanel" id="profile-panel" aria-labelledby="profile-tab-{tab}">
    {#if $profileStore.status === 'loading'}
      {#if onForm}<p class="muted">Loading…</p>{/if}
    {:else if $profileStore.status === 'error'}
      {#if onForm}<p class="error">{$profileStore.message}</p>{/if}
    {:else if draft}
      <form
        id="profile-form"
        bind:this={form}
        autocomplete="off"
        onsubmit={save}
        oninput={markDirty}
        onchange={markDirty}
        oninvalidcapture={onInvalid}
      >
        <div data-tab="resume" hidden={tab !== 'resume'}>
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
        </div>

        <div data-tab="experiences" hidden={tab !== 'experiences'}>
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
        </div>
      </form>
    {/if}

    <div hidden={tab !== 'resume'}>
      <ResumeCard onreread={() => (rereading = true)} rereadBlocked={dirty} />
    </div>

    <div hidden={tab !== 'letter'}>
      <section class="card aside" aria-labelledby="letter-style-title">
        <h2 id="letter-style-title">Letter style</h2>
        <p class="muted">The template every new letter follows: yours, made from a letter you wrote, or LeGaJ’s.</p>
        <LetterStyle />
      </section>
    </div>

    <div hidden={tab !== 'answers'}>
      <section class="card aside" aria-labelledby="answer-bank-title">
        <h2 id="answer-bank-title">Answer bank</h2>
        <p class="muted">Every answer you approve in a job's Answers section, kept even after the job is deleted.</p>
        <AnswerBank />
      </section>
    </div>
  </div>

  {#if showBar}
    <div class="bar">
      <button type="submit" form="profile-form" disabled={!dirty || saving || invalid.size > 0}>Save profile</button>
      {#if invalid.size > 0}
        <button type="button" class="fix error" onclick={showInvalid}>Fix the highlighted fields first.</button>
      {/if}
      {#if saved}<span class="muted">Saved.</span>{/if}
      {#if saveError}<span class="error" role="alert">{saveError}</span>{/if}
    </div>
  {/if}
</div>

<style>
  form,
  .aside {
    max-width: 56rem;
  }
  .bar {
    position: sticky;
    /* Down to the window's edge, over the page's own bottom padding. */
    bottom: -1.5rem;
    display: flex;
    align-items: center;
    gap: 1rem;
    padding: 0.75rem 0;
    background: var(--bg);
  }
  /* Reads as the message it is; pressing it opens the field's tab. */
  .fix {
    padding: 0;
    border: 0;
    background: none;
    text-decoration: underline;
  }
</style>
