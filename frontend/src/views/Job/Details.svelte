<script lang="ts">
  /**
   * The job's details (R51): company, role, location, link, date added,
   * description and notes, saved together on Save. A click on a table cell
   * lands in its field, ready to type (D63). Leaving with unsaved changes
   * asks first. A link must be http(s); one another job already has offers
   * that job instead (R15). The saved job shows everywhere at once (R3).
   *
   * The materials choice (R26) lives here too (D69). Like the stage control
   * it saves as soon as it's picked, so it's outside Save and never counts
   * as an unsaved change (D71).
   */
  import { tick, untrack } from 'svelte';

  import MaterialsChoice from '../../components/MaterialsChoice.svelte';
  import { api, type ApplicationDetail, type ApplicationRow, type JobEdit } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';
  import {
    discardAndLeave,
    guardLeave,
    keepEditing,
    openJob,
    pendingLeave,
    type DetailsField,
  } from '../../lib/stores/route';

  interface Props {
    /** The job's live row: the materials choice shows its stored value. */
    row: ApplicationRow;
    focus?: DetailsField | undefined;
    onerror: (message: string) => void;
  }

  let { row, focus, onerror }: Props = $props();

  const id = $derived(row.id);

  /** Notes can be up to 10,000 characters (R51). */
  const MAX_NOTES = 10_000;

  interface Form {
    company: string;
    role: string;
    location: string;
    url: string;
    /** yyyy-mm-dd, the local day. */
    added: string;
    description: string;
    notes: string;
  }

  let saved = $state<ApplicationDetail | null>(null);
  let form = $state<Form | null>(null);
  let failure = $state('');
  let message = $state('');
  let busy = $state(false);
  // The live row that already has the edited link (R15), and its name.
  let duplicate = $state<{ id: number; name: string } | null>(null);

  let company = $state<HTMLInputElement | null>(null);
  let role = $state<HTMLInputElement | null>(null);
  let location = $state<HTMLInputElement | null>(null);
  let notes = $state<HTMLTextAreaElement | null>(null);

  const fieldOf = (f: DetailsField): HTMLInputElement | HTMLTextAreaElement | null =>
    ({ company, role, location, notes })[f];

  const pad = (n: number): string => String(n).padStart(2, '0');
  function localDay(iso: string): string {
    const d = new Date(iso);
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  }

  function formOf(d: ApplicationDetail): Form {
    return {
      company: d.row.company,
      role: d.row.role,
      location: d.row.location,
      url: d.row.url,
      added: localDay(d.row.createdAt),
      description: d.description,
      notes: d.notes,
    };
  }

  const changed = $derived.by((): (keyof Form)[] => {
    if (!saved || !form) return [];
    const base = formOf(saved);
    const now = form;
    return (Object.keys(base) as (keyof Form)[]).filter((k) => base[k] !== now[k]);
  });
  const dirty = $derived(changed.length > 0);

  // Any move away (Back, another section, another tab) asks first.
  $effect(() => guardLeave(() => dirty));

  $effect(() => {
    const target = id;
    let stale = false;
    saved = null;
    form = null;
    failure = '';
    api
      .getApplication(target)
      .then(async (d) => {
        if (stale) return;
        saved = d;
        form = formOf(d);
        await tick();
        // Only on opening: the field the user clicked, the cursor at its end.
        const el = !stale && focus ? fieldOf(focus) : null;
        if (el) {
          el.focus();
          el.setSelectionRange(el.value.length, el.value.length);
        }
      })
      .catch((e: unknown) => {
        if (!stale) failure = errorMessage(e);
      });
    return () => {
      stale = true;
    };
  });

  // The live row moved on while the page is open (clip enrichment, another
  // view): the fields the user hasn't touched follow it, and edited ones
  // stay as typed (R51, R3).
  // Only the newest look at the live row counts, and none begun before a
  // save that has since finished: it read the row before the save.
  let follow = 0;
  $effect(() => {
    const live = { id: row.id, company: row.company, role: row.role, location: row.location, url: row.url };
    untrack(() => {
      const was = saved?.row;
      if (!was || !form || was.id !== live.id) return;
      if (was.company === live.company && was.role === live.role && was.location === live.location && was.url === live.url) return;
      const call = ++follow;
      api
        .getApplication(live.id)
        .then((fresh) => {
          if (call !== follow || !saved || !form || saved.row.id !== live.id) return;
          const before = formOf(saved);
          const now = formOf(fresh);
          for (const k of Object.keys(before) as (keyof Form)[]) {
            if (form[k] === before[k]) form[k] = now[k];
          }
          saved = fresh;
        })
        .catch(() => {}); // the page still works on what it has; the next change tries again
    });
  });

  // The question takes the focus, on its safe answer.
  let keep = $state<HTMLButtonElement | null>(null);
  $effect(() => {
    if ($pendingLeave && keep) keep.focus();
  });

  const isWebLink = (s: string): boolean => /^https?:\/\/\S+$/i.test(s);
  const linkProblem = $derived(
    form && form.url.trim() !== '' && !isWebLink(form.url.trim()) ? 'A link must start with http:// or https://.' : '',
  );

  async function save(): Promise<void> {
    if (!form || !saved || linkProblem) return;
    busy = true;
    message = '';
    failure = '';
    duplicate = null;
    const edit: JobEdit = {
      // Noon, so the day is the same in every time zone.
      createdAt: changed.includes('added') ? new Date(`${form.added}T12:00:00`).toISOString() : '',
    };
    // Only the edited fields are sent; the backend keeps the rest, so a
    // field filled meanwhile, by clip enrichment, is never emptied (D31),
    // and the description survives a save that didn't touch it (A9).
    if (changed.includes('company')) edit.company = form.company;
    if (changed.includes('role')) edit.role = form.role;
    if (changed.includes('location')) edit.location = form.location;
    if (changed.includes('url')) edit.url = form.url;
    if (changed.includes('description')) edit.description = form.description;
    if (changed.includes('notes')) edit.notes = form.notes;
    try {
      const v = await api.updateApplication(id, edit);
      if (v.duplicateOf !== 0) {
        const other = await api.getApplication(v.duplicateOf).catch(() => null);
        const name = other ? `${other.row.company || 'Needs company'} · ${other.row.role || 'No role'}` : 'another job';
        duplicate = { id: v.duplicateOf, name };
        return;
      }
      follow++; // a look at the row begun before this save is out of date
      saved = v.detail;
      form = formOf(v.detail);
      message = 'Saved.';
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      busy = false;
    }
  }

  function revert(): void {
    if (saved) form = formOf(saved);
    duplicate = null;
    failure = '';
  }
</script>

{#if !form && failure}
  <p class="error" role="alert">{failure}</p>
{:else if !form}
  <p class="muted">Loading…</p>
{:else}
  <div class="materials">
    <span class="materials-label">Materials</span>
    <MaterialsChoice {row} {onerror} />
    <span class="muted">What must be approved before a Lead moves to Ready. Saved as soon as you choose.</span>
  </div>
  <form
    class="details"
    autocomplete="off"
    onsubmit={(e) => {
      e.preventDefault();
      void save();
    }}
    oninput={() => (message = '')}
  >
    <label class="field">
      <span>Company</span>
      <input bind:this={company} type="text" autocomplete="off" maxlength="200" bind:value={form.company} />
    </label>
    <label class="field">
      <span>Role</span>
      <input bind:this={role} type="text" autocomplete="off" maxlength="200" bind:value={form.role} />
    </label>
    <label class="field">
      <span>Location</span>
      <input bind:this={location} type="text" autocomplete="off" maxlength="200" bind:value={form.location} />
    </label>
    <div class="stack">
      <label class="field">
        <span>Link</span>
        <input
          type="url"
          autocomplete="off"
          bind:value={form.url}
          aria-invalid={linkProblem !== ''}
          aria-describedby={linkProblem ? 'details-link-problem' : undefined}
        />
      </label>
      {#if linkProblem}<span id="details-link-problem" class="error">{linkProblem}</span>{/if}
    </div>
    <label class="field">
      <span>Date added</span>
      <input type="date" autocomplete="off" min="2000-01-01" required bind:value={form.added} />
    </label>
    <label class="field wide">
      <span>Description</span>
      <textarea autocomplete="off" rows="8" bind:value={form.description}></textarea>
    </label>
    <div class="stack wide">
      <label class="field">
        <span>Notes</span>
        <textarea bind:this={notes} autocomplete="off" rows="5" maxlength={MAX_NOTES} bind:value={form.notes}></textarea>
      </label>
      <span class="muted count">{form.notes.length.toLocaleString('en-US')} / {MAX_NOTES.toLocaleString('en-US')}</span>
    </div>

    <div class="actions wide">
      <button type="submit" disabled={busy || !dirty || linkProblem !== ''}>Save</button>
      <button type="button" class="secondary" disabled={busy || !dirty} onclick={revert}>Undo changes</button>
      {#if message}<span class="muted" role="status">{message}</span>{/if}
    </div>
    {#if duplicate}
      <div class="wide notice" role="alert">
        <span>{duplicate.name} already has this link, so nothing was saved.</span>
        <button
          type="button"
          class="secondary"
          onclick={() => {
            if (duplicate) openJob(duplicate.id, 'details');
          }}>Open that job</button
        >
      </div>
    {/if}
    {#if failure}<p class="wide error" role="alert">{failure}</p>{/if}
  </form>
{/if}

{#if $pendingLeave}
  <div class="leave" role="alertdialog" aria-modal="true" aria-labelledby="leave-title">
    <div class="leave-box">
      <p id="leave-title"><strong>You have unsaved changes.</strong></p>
      <p class="muted">Leave without saving them?</p>
      <div class="actions">
        <button type="button" class="danger" onclick={discardAndLeave}>Discard changes</button>
        <button type="button" class="secondary" bind:this={keep} onclick={keepEditing}>Keep editing</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .materials {
    display: flex;
    align-items: center;
    gap: 0.5rem 0.75rem;
    flex-wrap: wrap;
    max-width: 60rem;
    margin-bottom: 1rem;
  }
  .materials-label {
    font-weight: 600;
  }
  .details {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(16rem, 1fr));
    gap: 0.75rem 1rem;
    max-width: 60rem;
  }
  .wide {
    grid-column: 1 / -1;
  }
  .details input,
  .details textarea {
    width: 100%;
    box-sizing: border-box;
  }
  .stack {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }
  .count {
    align-self: flex-end;
    font-size: 0.85em;
    font-variant-numeric: tabular-nums;
  }
  .actions {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    flex-wrap: wrap;
  }
  .notice {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    flex-wrap: wrap;
  }
  .leave {
    position: fixed;
    inset: 0;
    z-index: 40;
    display: grid;
    place-items: center;
    background: color-mix(in srgb, var(--scrim) 40%, transparent);
  }
  .leave-box {
    max-width: 26rem;
    padding: 1.25rem 1.5rem;
    border-radius: 10px;
    background: var(--surface);
    box-shadow: 0 10px 30px rgb(0 0 0 / 0.25);
  }
</style>
