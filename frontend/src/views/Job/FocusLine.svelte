<script lang="ts">
  /**
   * The job's letter focus (R94): the kind of job its letters are written
   * for, with the words that matched, and a picker of the profile's tags
   * plus Default. A pick is saved on the job and wins over matching in every
   * later draft; a picked tag that's since been deleted gives Default, and
   * this says so.
   */
  import { onMount } from 'svelte';

  import { api, type LetterFocusPick, type LetterFocusView } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';

  let { appId }: { appId: number } = $props();

  let view = $state<LetterFocusView | null>(null);
  let busy = $state(false);
  let failure = $state('');

  onMount(() => {
    api
      .letterFocus(appId)
      .then((v) => (view = v))
      .catch((err: unknown) => (failure = errorMessage(err)));
  });

  const kind = $derived(view && view.kind !== '' ? view.kind : 'Default');
  const why = $derived.by(() => {
    if (!view) return '';
    if (view.pickGone) return 'the tag you picked is no longer in your profile';
    if (view.picked) return 'your pick';
    return view.matched.length > 0 ? `matched: ${view.matched.join(', ')}` : '';
  });
  const suffix = $derived(why ? ` (${why})` : '');
  // The picker's value: "auto" while LeGaJ matches, else the pick.
  const value = $derived(!view?.picked ? 'auto' : view.kind === '' ? 'default' : `tag:${view.kind}`);

  async function choose(next: string): Promise<void> {
    const pick: LetterFocusPick =
      next === 'auto' ? { auto: true, tag: '' } : { auto: false, tag: next.startsWith('tag:') ? next.slice(4) : '' };
    busy = true;
    failure = '';
    try {
      view = await api.setLetterFocus(appId, pick);
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

{#if view}
  <div class="focus">
    <p>
      Focus: <strong>{kind}</strong>{suffix}
    </p>
    {#if view.tags.length > 0}
      <label class="pick">
        <span>Letter focus</span>
        <select {value} disabled={busy} onchange={(e) => void choose(e.currentTarget.value)}>
          <option value="auto">Match the job</option>
          {#each view.tags as tag (tag)}
            <option value="tag:{tag}">{tag}</option>
          {/each}
          <option value="default">Default</option>
        </select>
      </label>
    {/if}
  </div>
  {#if view.featured.length > 0}
    <p class="muted">Features {view.featured.map((f) => f.label).join('; ')}.</p>
  {/if}
{/if}
{#if failure}<p class="error" role="alert">{failure}</p>{/if}

<style>
  .focus {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 1rem;
  }
  .focus p {
    margin: 0;
  }
  .pick {
    display: flex;
    align-items: center;
    gap: 0.4rem;
  }
</style>
