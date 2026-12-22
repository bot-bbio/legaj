<script lang="ts">
  /** The mail client follow-ups open in (R27), kept per device. */
  import { MAIL_CLIENTS, mailClient } from '../lib/stores/mailClient';
</script>

<label class="field send-with">
  <span>Send with</span>
  <select bind:value={$mailClient}>
    {#each MAIL_CLIENTS as c (c.id)}
      <option value={c.id}>{c.label}</option>
    {/each}
  </select>
</label>

<style>
  .send-with {
    min-width: 14rem;
  }
</style>
