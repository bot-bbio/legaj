<script lang="ts">
  /**
   * Questions to ask the interviewer (R32, R85): an application's list, at
   * any stage, generated only on request and saved on the application,
   * replacing its list. The prompt leaves out anything the job description
   * already answers (D9), so with no description Suggest is disabled and
   * the panel says why.
   *
   * A round card passes its round: it shows the round's copy of the list
   * (refreshed by roundsStore), and Suggest sends that round's type. The
   * job page passes the job's rounds instead: a picker offers "Any
   * interview" (no round) or one of them.
   */
  import { api, type RoundView } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { kindLabel, wallClock } from '../lib/interviews';
  import { entityStore } from '../lib/stores/entity';

  interface Props {
    appId: number;
    /** A round card's own round. */
    round?: RoundView | undefined;
    /** The job page: the job's rounds, offered beside "Any interview". */
    rounds?: readonly RoundView[] | undefined;
  }

  let { appId, round, rounds = [] }: Props = $props();

  // Whether the job has a description, and its saved list; read again when
  // the application changes (a description saved in Details, a new list).
  const saved = $derived.by(() => {
    const id = appId;
    return entityStore(['application'], () => api.questions(id));
  });
  const info = $derived($saved.status === 'ready' ? $saved.data : null);
  const noDescription = $derived(info !== null && !info.hasDescription);

  // The saved questions; a new set shows at once, and a refreshed round or
  // application replaces it.
  let questions = $derived<string[]>([...(round ? round.questions : (info?.questions ?? []))]);

  // "Any interview" is 0; a picked round that's gone falls back to it.
  let picked = $state(0);
  const roundId = $derived(round ? round.id : rounds.some((r) => r.id === picked) ? picked : 0);

  let busy = $state(false);
  let failure = $state('');
  let copied = $state(false);

  async function suggest(): Promise<void> {
    busy = true;
    failure = '';
    copied = false;
    try {
      const r = await api.suggestQuestions(appId, roundId);
      questions = r.questions;
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  async function copyAll(): Promise<void> {
    failure = '';
    try {
      await api.copyText(questions.map((q) => `- ${q}`).join('\n'));
      copied = true;
    } catch (err) {
      failure = errorMessage(err);
    }
  }
</script>

<section class="questions" aria-label="Questions to ask">
  <div class="head">
    <!-- A section of the job page (h2, beside Upcoming and Past); a part of a round card (h3). -->
    <svelte:element this={round ? 'h3' : 'h2'} class="title">Questions to ask</svelte:element>
    {#if !round && rounds.length > 0}
      <label class="pick">
        <span>Interview</span>
        <select bind:value={picked}>
          <option value={0}>Any interview</option>
          {#each rounds as r (r.id)}
            <option value={r.id}>{kindLabel(r.kind)} · {wallClock(r.local)}</option>
          {/each}
        </select>
      </label>
    {/if}
    <button type="button" class="secondary" disabled={noDescription || busy} onclick={suggest}>
      {questions.length > 0 ? 'Suggest questions again' : 'Suggest questions'}
    </button>
    {#if questions.length > 0}
      <button type="button" class="secondary" onclick={copyAll}>Copy all</button>
    {/if}
  </div>
  {#if noDescription}
    <p class="muted">
      Questions to ask are written from the job description, and this job has none. Add it in Details first.
    </p>
  {/if}
  {#if $saved.status === 'error'}<p class="error" role="alert">{$saved.message}</p>{/if}
  {#if busy}<p class="muted">Thinking of questions…</p>{/if}
  {#if failure}<p class="error" role="alert">{failure}</p>{/if}
  {#if copied}<p class="muted" role="status">Copied.</p>{/if}
  {#if questions.length > 0}
    <ol>
      {#each questions as q, i (i)}<li>{q}</li>{/each}
    </ol>
  {/if}
</section>

<style>
  .questions {
    border-top: 1px solid var(--border);
    padding-top: 0.5rem;
  }
  .head {
    display: flex;
    gap: 0.5rem;
    align-items: center;
  }
  .title {
    margin: 0 auto 0 0;
    font-size: 1rem;
  }
  .pick {
    display: flex;
    gap: 0.4rem;
    align-items: center;
  }
  ol {
    margin: 0.4rem 0 0;
    padding-left: 1.4rem;
  }
</style>
