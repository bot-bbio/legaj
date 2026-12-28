<script lang="ts">
  /**
   * Re-read my resume (R64). The current resume is read again and set
   * against the saved profile, section by section: keep what's saved (now),
   * take the new read (new), or, for lists, keep both and add the read's
   * new entries. Each section starts on the backend's choice: new, unless
   * it was edited by hand since the last read (✎) or the read has nothing
   * new for it. Apply shows the result to check before anything is saved;
   * Cancel changes nothing. With an empty profile the check opens at once.
   * Saving records this read as the baseline the next ✎ is measured from.
   * A merge that would pass the profile's tag limit keeps the saved tags and
   * lists the read's it left out (R92).
   */
  import { onMount } from 'svelte';

  import { api, type Profile, type ReRead, type ResumeIssue, type SectionChoice } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';
  import { sectionLabel, sectionLines } from '../../lib/profileSummary';
  import { profileStore } from '../../lib/stores/profile';

  /** onsaved runs after Save to profile, before onclose (the wizard moves on). */
  let { onclose, onsaved }: { onclose: () => void; onsaved?: () => void } = $props();

  type Phase = 'reading' | 'failed' | 'compare' | 'review';
  let phase = $state<Phase>('reading');
  let reread = $state<ReRead | null>(null);
  let choices = $state<Record<string, SectionChoice>>({});
  let merged = $state<Profile | null>(null);
  let leftOut = $state<ResumeIssue[]>([]);
  let busy = $state(false);
  let failure = $state('');

  const saved = $derived($profileStore.status === 'ready' ? $profileStore.data : null);
  const draft = $derived(reread?.draft ?? null);
  const nowLines = (id: string): string[] => (saved ? sectionLines(saved, id) : []);

  // "Both" keeps what's saved and adds the read's new entries: lists only.
  const LIST_CHOICES: readonly SectionChoice[] = ['now', 'new', 'both'];
  const ONE_CHOICES: readonly SectionChoice[] = ['now', 'new'];
  const choicesFor = (list: boolean): readonly SectionChoice[] => (list ? LIST_CHOICES : ONE_CHOICES);
  const asChoice = (c: string): SectionChoice => (c === 'new' || c === 'both' ? c : 'now');

  async function start(): Promise<void> {
    phase = 'reading';
    failure = '';
    leftOut = [];
    try {
      const r = await api.reReadResume();
      reread = r;
      if (r.parseError !== '' || !r.draft) {
        failure = r.parseError || 'LeGaJ couldn’t read your resume.';
        phase = 'failed';
        return;
      }
      choices = Object.fromEntries(r.sections.map((s) => [s.id, asChoice(s.default)]));
      if (r.empty) {
        merged = r.draft;
        phase = 'review';
      } else {
        phase = 'compare';
      }
    } catch (err) {
      failure = errorMessage(err);
      phase = 'failed';
    }
  }

  onMount(() => {
    void start();
  });

  async function apply(): Promise<void> {
    if (!draft) return;
    busy = true;
    failure = '';
    try {
      const applied = await api.applyReRead($state.snapshot(draft), $state.snapshot(choices));
      merged = applied.profile;
      leftOut = applied.issues;
      phase = 'review';
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function save(): Promise<void> {
    if (!merged || !draft) return;
    busy = true;
    failure = '';
    try {
      await api.saveReadProfile($state.snapshot(merged), $state.snapshot(draft));
      void profileStore.refresh();
      onsaved?.();
      onclose();
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  const choiceLabel: Record<SectionChoice, string> = {
    now: 'Now: keep what’s saved',
    new: 'New: use the new read',
    both: 'Both: keep what’s saved and add what’s new',
  };
</script>

<section class="card reread" aria-labelledby="reread-title">
  <h2 id="reread-title">Re-read my resume</h2>

  {#if phase === 'reading'}
    <p class="muted" role="status">Reading your resume again…</p>
    <div class="actions"><button type="button" class="secondary" onclick={onclose}>Cancel</button></div>
  {:else if phase === 'failed'}
    <p class="error" role="alert">{failure}</p>
    <div class="actions">
      <button type="button" onclick={start}>Try again</button>
      <button type="button" class="secondary" onclick={onclose}>Cancel</button>
    </div>
  {:else}
    {#if reread && reread.issues.length > 0}
      <div class="notice" role="note">
        <p>The new read left these out:</p>
        <ul>
          {#each reread.issues as issue, i (i)}
            <li>{issue.section}{issue.item ? ` (${issue.item})` : ''}: {issue.what}</li>
          {/each}
        </ul>
      </div>
    {/if}

    {#if phase === 'compare' && reread && draft}
      <p>Choose, for each section, what your profile keeps. Nothing is saved until you check the result.</p>
      {#each reread.sections as s (s.id)}
        <fieldset class="section">
          <legend>
            {sectionLabel(s.id)}
            {#if s.edited}<span class="edited">✎ edited by hand since the last read</span>{/if}
          </legend>
          {#if s.same}<p class="muted">The new read gives back what’s saved.</p>{/if}
          <div class="sides">
            <div>
              <h3>Now</h3>
              <ul>
                {#each nowLines(s.id) as line, i (i)}<li>{line}</li>{:else}<li class="muted">Empty</li>{/each}
              </ul>
            </div>
            <div>
              <h3>New</h3>
              <ul>
                {#each sectionLines(draft, s.id) as line, i (i)}<li>{line}</li>{:else}<li class="muted">Empty</li>{/each}
              </ul>
            </div>
          </div>
          <div class="choices" role="radiogroup" aria-label="{sectionLabel(s.id)}: keep">
            {#each choicesFor(s.list) as c (c)}
              <label class="check">
                <input type="radio" name="choice-{s.id}" value={c} bind:group={choices[s.id]} />
                <span>{choiceLabel[c]}</span>
              </label>
            {/each}
          </div>
        </fieldset>
      {/each}
      {#if failure}<p class="error" role="alert">{failure}</p>{/if}
      <div class="actions">
        <button type="button" disabled={busy} onclick={apply}>Check the result</button>
        <button type="button" class="secondary" disabled={busy} onclick={onclose}>Cancel</button>
      </div>
    {:else if phase === 'review' && merged}
      <h3>Check the result</h3>
      <p>This is your profile as it will be saved.</p>
      {#if leftOut.length > 0}
        <div class="notice" role="note" aria-label="Tags left out">
          <p>Keeping these sections this way left out some of the new read’s tags:</p>
          <ul>
            {#each leftOut as issue, i (i)}
              <li>{issue.section}{issue.item ? ` (${issue.item})` : ''}: {issue.what}</li>
            {/each}
          </ul>
        </div>
      {/if}
      {#each reread?.sections ?? [] as s (s.id)}
        <section class="result" aria-label="Result: {sectionLabel(s.id)}">
          <h4>{sectionLabel(s.id)}</h4>
          <ul>
            {#each sectionLines(merged, s.id) as line, i (i)}<li>{line}</li>{:else}<li class="muted">Empty</li>{/each}
          </ul>
        </section>
      {/each}
      {#if failure}<p class="error" role="alert">{failure}</p>{/if}
      <div class="actions">
        <button type="button" disabled={busy} onclick={save}>Save to profile</button>
        {#if !reread?.empty}
          <button type="button" class="secondary" disabled={busy} onclick={() => (phase = 'compare')}>Back</button>
        {/if}
        <button type="button" class="secondary" disabled={busy} onclick={onclose}>Cancel</button>
      </div>
    {/if}
  {/if}
</section>

<style>
  .reread {
    max-width: 56rem;
  }
  .section {
    display: grid;
    gap: 0.5rem;
    margin: 0 0 0.75rem;
  }
  .edited {
    margin-left: 0.5rem;
    color: var(--muted);
    font-weight: normal;
  }
  .sides {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 1rem;
  }
  .sides h3,
  .result h4 {
    margin: 0 0 0.25rem;
    font-size: 0.9rem;
  }
  .sides ul,
  .result ul {
    margin: 0;
    padding-left: 1.1rem;
    overflow-wrap: anywhere;
  }
  .choices {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem 1.25rem;
  }
  .actions {
    display: flex;
    gap: 0.5rem;
    margin-top: 0.75rem;
  }
</style>
