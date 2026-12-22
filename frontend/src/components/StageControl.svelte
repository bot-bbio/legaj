<script lang="ts">
  /**
   * A row's stage, changed in place (R49: any stage to any other). It shows
   * the stage's brand fill (R76) beside its name. The value shown is always
   * the stored one: the table's next refresh shows a change, and a refused
   * or failed one puts the old stage back with the reason.
   */
  import { api, type ApplicationRow } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { STAGES } from '../lib/stages';

  let { row, onerror }: { row: ApplicationRow; onerror: (message: string) => void } = $props();

  async function change(e: Event & { currentTarget: HTMLSelectElement }): Promise<void> {
    const select = e.currentTarget;
    const to = select.value;
    try {
      const r = await api.setStage([row.id], to);
      const skip = r.skipped[0];
      if (skip) {
        select.value = row.stage;
        onerror(skip.reason);
      }
    } catch (err) {
      select.value = row.stage;
      onerror(errorMessage(err));
    }
  }
</script>

<span class="control stage-{row.stage}">
  <select aria-label="Stage for {row.company || row.role || 'row'}" value={row.stage} onchange={change}>
    {#each STAGES as s (s.id)}
      <option value={s.id}>{s.label}</option>
    {/each}
  </select>
</span>

<style>
  .control {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    max-width: 100%;
    padding: 0 0.15rem 0 0.5rem;
    border-radius: 999px;
    background: var(--hover);
    font-size: 0.85em;
  }
  /* The stage's brand fill (R76), as a dot beside its name. */
  .control::before {
    content: '';
    flex: none;
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 50%;
    background: var(--stage-lead);
  }
  .stage-ready::before {
    background: var(--stage-ready);
  }
  .stage-applied::before {
    background: var(--stage-applied);
  }
  .stage-interviewing::before {
    background: var(--stage-interviewing);
  }
  .stage-offer::before {
    background: var(--stage-offer);
  }
  .stage-rejected::before {
    background: var(--stage-rejected);
  }
  .stage-withdrawn::before {
    background: var(--stage-withdrawn);
  }
  .stage-ghosted::before {
    background: var(--stage-ghosted);
  }
  select {
    min-width: 0;
    padding: 0.1rem 0.1rem;
    border: 0;
    background: transparent;
    color: var(--text);
    font: inherit;
    cursor: pointer;
  }
  .stage-rejected select,
  .stage-withdrawn select,
  .stage-ghosted select {
    color: var(--muted);
  }
</style>
