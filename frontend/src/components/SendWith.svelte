<script lang="ts">
  /**
   * The mail client follow-ups open in (R27), kept per device. A client
   * with a note (My mail app: where Windows sets it, R88) shows it under the
   * picker, which it describes.
   */
  import { MAIL_CLIENTS, mailClient, mailClientInfo } from '../lib/stores/mailClient';

  const id = $props.id();
  const note = $derived(mailClientInfo($mailClient).note);
</script>

<div class="send-with">
  <label class="field">
    <span>Send with</span>
    <select bind:value={$mailClient} aria-describedby={note ? `${id}-note` : undefined}>
      {#each MAIL_CLIENTS as c (c.id)}
        <option value={c.id}>{c.label}</option>
      {/each}
    </select>
  </label>
  {#if note}<p id="{id}-note" class="muted note">{note}</p>{/if}
</div>

<style>
  /* As wide as the picker: the note wraps under it, never widening it. */
  .send-with {
    min-width: 14rem;
    width: min-content;
  }
  .note {
    margin: 0 0 0.5rem;
    font-size: 0.85em;
  }
</style>
