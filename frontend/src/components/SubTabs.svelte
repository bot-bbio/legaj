<script lang="ts" generics="Id extends string">
  /**
   * The tabs inside a screen (R116, D128): Interviews' lists and the job
   * page's sections. The screen owns the panel: its id is `{name}-panel`,
   * labelled by `{name}-tab-{id}`.
   */
  interface Props {
    tabs: readonly { id: Id; label: string }[];
    selected: Id;
    /** What the ids start with, unique on the screen. */
    name: string;
    /** The list's name for a screen reader. */
    label: string;
    onselect: (id: Id) => void;
  }

  let { tabs, selected, name, label, onselect }: Props = $props();
</script>

<div class="tabs" role="tablist" aria-label={label}>
  {#each tabs as t (t.id)}
    <button
      type="button"
      role="tab"
      id="{name}-tab-{t.id}"
      aria-selected={selected === t.id}
      aria-controls="{name}-panel"
      data-label={t.label}
      onclick={() => onselect(t.id)}>{t.label}</button
    >
  {/each}
</div>

<style>
  .tabs {
    display: flex;
    gap: 1.5rem;
    margin: 1rem 0 0.75rem;
    border-bottom: 1px solid var(--border);
  }
  button {
    margin-bottom: -1px;
    padding: 0.4rem 0;
    border: 0;
    border-bottom: 3px solid transparent;
    border-radius: 0;
    background: none;
    color: var(--muted);
  }
  button[aria-selected='true'] {
    border-bottom-color: var(--accent);
    color: var(--text);
    font-weight: 600;
  }
  /* Room for the bold label, always, so choosing a tab moves no other. */
  button::after {
    content: attr(data-label);
    display: block;
    height: 0;
    overflow: hidden;
    visibility: hidden;
    font-weight: 600;
  }
</style>
