<script lang="ts">
  /**
   * Form answers for one job (R25, R74), at full width on its job page; it
   * replaces V2's Answers side panel. Typing a question first shows banked
   * answers to similar questions; Generate drafts one answer (R97), which
   * can be edited, or redone with an instruction (not saved) as often as
   * needed, Undo restoring the text before the last redo once. The answer
   * (edited or not) is approved into the answer bank, which lives in
   * Profile. Every answer has a Copy button for pasting into the form.
   */
  import { onDestroy, untrack } from 'svelte';

  import ProfileGap from '../../components/ProfileGap.svelte';
  import { api, type Answer, type ApplicationRow, type Suggestion } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';
  import { entityStore } from '../../lib/stores/entity';

  let { row }: { row: ApplicationRow } = $props();

  // The job page re-creates this section per application ({#key}), so
  // reading the ID once is intended: the store below belongs to this one row.
  const appId = untrack(() => row.id);
  const answers = entityStore(['answer'], () => api.listAnswers(appId));
  const list = $derived($answers.status === 'ready' ? $answers.data : []);

  let question = $state('');
  let busy = $state(false);
  let message = $state('');
  let failure = $state('');
  let suggestions = $state<Suggestion[]>([]);
  // Typed edits of draft answers, by "<answer id>:<updated>". Generating or
  // redoing updates the same answer, so its new text (a new updated time)
  // never shows an edit typed over the old one.
  let edits = $state<Record<string, string>>({});
  // Each draft's instruction, kept only while this section is open (R97).
  let instructions = $state<Record<number, string>>({});
  // The text before each draft's last redo, until Undo uses it.
  let undo = $state<Record<number, string | undefined>>({});

  const MAX_INSTRUCTION = 200;

  // Banked answers to similar questions are offered before generating.
  let timer: ReturnType<typeof setTimeout> | undefined;
  let asked = 0;
  function questionChanged(): void {
    clearTimeout(timer);
    const q = question.trim();
    if (q.length < 3) {
      suggestions = [];
      return;
    }
    timer = setTimeout(() => {
      const mine = ++asked;
      api
        .suggestAnswers(q)
        .then((s) => {
          if (mine === asked) suggestions = s;
        })
        .catch(() => {
          if (mine === asked) suggestions = [];
        });
    }, 250);
  }
  onDestroy(() => clearTimeout(timer));

  async function run(fn: () => Promise<void>): Promise<void> {
    busy = true;
    failure = '';
    message = '';
    try {
      await fn();
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  const generate = (): Promise<void> =>
    run(async () => {
      await api.generateAnswer(appId, question.trim());
      question = '';
      suggestions = [];
      await answers.refresh();
    });

  const copy = (text: string): Promise<void> =>
    run(async () => {
      await api.copyText(text);
      message = 'Copied.';
    });

  const key = (a: Answer): string => `${a.id}:${a.updated}`;
  const draftText = (a: Answer): string => edits[key(a)] ?? a.options[0] ?? '';

  const redo = (a: Answer): Promise<void> =>
    run(async () => {
      const before = draftText(a);
      await api.redoAnswer(a.id, before, (instructions[a.id] ?? '').trim());
      undo[a.id] = before;
      await answers.refresh();
    });

  /** Puts back the text from before the last redo, once; Approve then uses it. */
  function undoRedo(a: Answer): void {
    const before = undo[a.id];
    if (before === undefined) return;
    edits[key(a)] = before;
    undo[a.id] = undefined;
  }

  const approve = (a: Answer): Promise<void> =>
    run(async () => {
      await api.approveAnswer(a.id, draftText(a));
      message = 'Approved and saved to your answer bank in Profile.';
      await answers.refresh();
    });

  const remove = (a: Answer): Promise<void> =>
    run(async () => {
      await api.deleteAnswer(a.id);
      await answers.refresh();
    });
</script>

<div class="answers">
  <label class="field">
    <span>Question (leave empty for “Why this company?”)</span>
    <textarea autocomplete="off" rows="2" bind:value={question} oninput={questionChanged} disabled={busy}></textarea>
  </label>

  {#if suggestions.length > 0}
    <section class="suggestions" aria-label="From your answer bank">
      <h3>From your answer bank</h3>
      {#each suggestions as s (s.answer.id)}
        <div class="banked">
          <p class="muted">{s.answer.question}</p>
          <p>{s.answer.answer}</p>
          <button type="button" class="secondary" disabled={busy} onclick={() => copy(s.answer.answer)}>Copy</button>
        </div>
      {/each}
    </section>
  {/if}

  <div>
    <button type="button" disabled={busy} onclick={generate}>Generate answer</button>
  </div>

  {#if message}<p class="notice" role="status">{message}</p>{/if}
  {#if failure}<p class="error" role="alert">{failure}</p>{/if}
  <ProfileGap when={failure} />

  {#if $answers.status === 'loading'}
    <p class="muted">Loading…</p>
  {:else if $answers.status === 'error'}
    <p class="error">{$answers.message}</p>
  {:else if list.length === 0}
    <p class="muted">No answers yet for this job.</p>
  {:else}
    {#each list as a (a.id)}
      <article aria-label={a.question}>
        <h3>{a.question}</h3>
        {#if a.status === 'approved'}
          <p>{a.answer}</p>
          <div class="actions">
            <button type="button" class="secondary" disabled={busy} onclick={() => copy(a.answer)}>Copy answer</button>
            {#if a.inBank}<span class="badge">In answer bank</span>{/if}
          </div>
        {:else}
          <div class="option">
            <textarea
              autocomplete="off"
              rows="6"
              aria-label="Answer"
              value={draftText(a)}
              oninput={(e) => (edits[key(a)] = e.currentTarget.value)}
              disabled={busy}
            ></textarea>
            <label class="field">
              <span>What to change (not saved)</span>
              <input
                type="text"
                autocomplete="off"
                maxlength={MAX_INSTRUCTION}
                placeholder="For example: shorter, and mention the survey project"
                value={instructions[a.id] ?? ''}
                oninput={(e) => (instructions[a.id] = e.currentTarget.value)}
                disabled={busy}
              />
            </label>
            <div class="actions">
              <button
                type="button"
                class="secondary"
                disabled={busy || (instructions[a.id] ?? '').trim() === ''}
                onclick={() => redo(a)}>Redo with this</button
              >
              {#if undo[a.id] !== undefined}
                <button type="button" class="secondary" disabled={busy} onclick={() => undoRedo(a)}>Undo</button>
              {/if}
              <button type="button" class="secondary" disabled={busy} onclick={() => copy(draftText(a))}>Copy answer</button>
              <button type="button" disabled={busy} onclick={() => approve(a)}>Approve answer</button>
            </div>
          </div>
          <button type="button" class="link" disabled={busy} onclick={() => remove(a)}>Delete this draft</button>
        {/if}
      </article>
    {/each}
  {/if}
</div>

<style>
  .answers {
    display: grid;
    gap: 0.6rem;
    align-content: start;
    max-width: 60rem;
  }
  h3 {
    margin: 0.25rem 0;
    font-size: 1rem;
  }
  article,
  .suggestions {
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 0.5rem 0.75rem;
  }
  .suggestions {
    background: var(--accent-soft);
  }
  .banked + .banked {
    border-top: 1px solid var(--border);
    margin-top: 0.5rem;
  }
  .option {
    display: grid;
    gap: 0.3rem;
    margin-bottom: 0.6rem;
  }
  .option textarea {
    width: 100%;
    box-sizing: border-box;
  }
  .actions {
    display: flex;
    gap: 0.5rem;
    align-items: center;
    flex-wrap: wrap;
  }
  .badge {
    padding: 0.1rem 0.45rem;
    border-radius: 999px;
    background: var(--accent-soft);
    font-size: 0.85em;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--danger);
    text-decoration: underline;
    cursor: pointer;
  }
  .notice {
    padding: 0.4rem 0.6rem;
    border-radius: 6px;
    background: var(--accent-soft);
  }
</style>
