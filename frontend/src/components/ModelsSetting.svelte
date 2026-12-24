<script lang="ts">
  /**
   * Settings › Models (R67, D65, D76): Automatic (the seed model first, then
   * Flash-Lite before Flash, newest first) or the user's own order, each model
   * on or off. A change saves at once (R80), over the saved settings, so an
   * unsaved edit elsewhere on the page isn't saved with it. The last line
   * names the model LeGaJ uses now.
   */
  import { onMount } from 'svelte';

  import { api, type ModelChoice, type ModelsView, type Settings } from '../lib/api';
  import { errorMessage } from '../lib/errors';

  let { settings, onsaved }: { settings: Settings; onsaved?: (s: Settings) => void } = $props();

  let view = $state<ModelsView | null>(null);
  let busy = $state(false);
  let failure = $state('');

  async function load(): Promise<void> {
    try {
      view = await api.models();
    } catch (err) {
      failure = errorMessage(err);
    }
  }

  onMount(() => {
    void load();
  });

  const custom = $derived(settings.models.length > 0);
  const nameOf = (id: string): string => view?.models.find((m) => m.id === id)?.displayName || id;

  // The user's order as it stands: the saved models still listed (D65),
  // then listed models it doesn't name yet, turned on.
  const rows = $derived.by((): ModelChoice[] => {
    const listed = view?.models ?? [];
    const listedIDs = new Set(listed.map((m) => m.id));
    const named = new Set(settings.models.map((m) => m.id));
    return [
      ...settings.models.filter((m) => listedIDs.has(m.id)),
      ...listed.filter((m) => !named.has(m.id)).map((m) => ({ id: m.id, on: true })),
    ];
  });
  const inUse = $derived(view?.order[0] ?? '');
  const allOff = $derived(custom && rows.length > 0 && rows.every((m) => !m.on));

  function moved(list: readonly ModelChoice[], i: number, by: number): ModelChoice[] {
    const out = [...list];
    const j = i + by;
    const a = out[i];
    const b = out[j];
    if (!a || !b) return out;
    out[i] = b;
    out[j] = a;
    return out;
  }

  const toggled = (list: readonly ModelChoice[], id: string, on: boolean): ModelChoice[] =>
    list.map((m) => (m.id === id ? { ...m, on } : m));

  async function save(models: ModelChoice[]): Promise<void> {
    busy = true;
    failure = '';
    try {
      const saved = await api.saveSettings({ ...settings, models });
      onsaved?.(saved.settings);
      // The order in use changed.
      view = await api.models();
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<div class="modes" role="radiogroup" aria-label="Model choice">
  <label class="check">
    <input type="radio" name="models-mode" checked={!custom} disabled={busy} onchange={() => void save([])} />
    <span>Automatic: LeGaJ’s default model first, then Flash-Lite before Flash, newest first</span>
  </label>
  <label class="check">
    <input
      type="radio"
      name="models-mode"
      checked={custom}
      disabled={busy || rows.length === 0}
      onchange={() => void save(rows)}
    />
    <span>My order</span>
  </label>
</div>

{#if custom}
  <ol class="order" aria-label="My model order">
    {#each rows as m, i (m.id)}
      <li>
        <label class="check grow">
          <input
            type="checkbox"
            checked={m.on}
            disabled={busy}
            onchange={(e) => void save(toggled(rows, m.id, e.currentTarget.checked))}
          />
          <span>{nameOf(m.id)}</span>
        </label>
        <button
          type="button"
          class="secondary small"
          aria-label="Move {nameOf(m.id)} up"
          disabled={busy || i === 0}
          onclick={() => void save(moved(rows, i, -1))}>↑</button
        >
        <button
          type="button"
          class="secondary small"
          aria-label="Move {nameOf(m.id)} down"
          disabled={busy || i === rows.length - 1}
          onclick={() => void save(moved(rows, i, 1))}>↓</button
        >
      </li>
    {/each}
  </ol>
  {#if allOff}
    <p class="notice" role="note">Every model is off, so LeGaJ uses the Automatic order.</p>
  {/if}
{/if}

{#if inUse !== ''}
  <p class="muted" role="status">LeGaJ uses {nameOf(inUse)} now.</p>
{/if}
{#if failure}<p class="error" role="alert">{failure}</p>{/if}

<style>
  .modes {
    display: grid;
    gap: 0.35rem;
  }
  .order {
    display: grid;
    gap: 0.35rem;
    margin: 0.75rem 0;
    padding: 0;
    list-style: none;
  }
  .order li {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .grow {
    flex: 1;
  }
  .small {
    padding: 0.15rem 0.5rem;
  }
</style>
