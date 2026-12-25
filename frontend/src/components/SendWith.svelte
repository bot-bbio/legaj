<script lang="ts">
  /**
   * The mail client follow-ups open in (R27), kept per device. A client
   * with a note (My mail app: where Windows sets it, R88) shows it under the
   * picker, which it describes. With Gmail, the Gmail address names the
   * account drafts open in (R89): a setting in LeGaJ's database, saved when
   * the field is left, never kept in the browser's storage (R34).
   */
  import { api } from '../lib/api';
  import { errorMessage } from '../lib/errors';
  import { MAIL_CLIENTS, mailClient, mailClientInfo } from '../lib/stores/mailClient';
  import { settingsStore } from '../lib/stores/settings';

  const id = $props.id();
  const note = $derived(mailClientInfo($mailClient).note);

  const ready = $derived($settingsStore.status === 'ready');
  const saved = $derived($settingsStore.status === 'ready' ? ($settingsStore.data.settings.gmailAddress ?? '') : '');
  // What the user typed, until the store holds it: then the field follows
  // the store again (R3).
  let typed = $state<string | null>(null);
  let failure = $state('');
  $effect(() => {
    if (typed !== null && typed === saved) typed = null;
  });

  async function saveAddress(e: Event & { currentTarget: HTMLInputElement }): Promise<void> {
    const sent = e.currentTarget.value;
    typed = sent;
    try {
      const stored = await api.saveGmailAddress(sent);
      // Text typed since then is the user's newer word.
      if (typed === sent) {
        typed = stored;
        failure = '';
      }
    } catch (err) {
      if (typed === sent) failure = errorMessage(err);
    }
  }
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
  {#if $mailClient === 'gmail'}
    <label class="field">
      <span>Gmail address</span>
      <input
        type="email"
        autocomplete="off"
        spellcheck="false"
        value={typed ?? saved}
        disabled={!ready}
        aria-describedby="{id}-gmail-hint"
        aria-invalid={failure ? 'true' : undefined}
        oninput={(e) => (typed = e.currentTarget.value)}
        onchange={saveAddress}
      />
    </label>
    <p id="{id}-gmail-hint" class="muted note">Optional: the Gmail account drafts open in.</p>
    {#if failure}<p class="error note" role="alert">{failure}</p>{/if}
  {/if}
</div>

<style>
  /* As wide as the picker: the notes wrap under it, never widening it. */
  .send-with {
    min-width: 14rem;
    width: min-content;
  }
  .note {
    margin: 0 0 0.5rem;
    font-size: 0.85em;
  }
</style>
