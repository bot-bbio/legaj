<script lang="ts">
  /**
   * A web address field (R59): empty, or an http(s) address. Anything else
   * is marked as you type and keeps the form from saving, as the backend
   * would refuse it.
   */
  import { onDestroy } from 'svelte';

  import { fieldId, useValidity } from '../lib/formValidity';
  import { PROFILE_LIMITS, isWebUrl } from '../lib/profileLimits';

  let { label, value = $bindable() }: { label: string; value: string } = $props();

  const id = fieldId();
  const validity = useValidity();
  const invalid = $derived(value.trim() !== '' && !isWebUrl(value.trim()));

  $effect(() => {
    if (invalid) validity?.add(id);
    else validity?.delete(id);
  });
  onDestroy(() => validity?.delete(id));
</script>

<label class="field">
  <span>{label}</span>
  <input
    type="url"
    autocomplete="off"
    placeholder="https://"
    maxlength={PROFILE_LIMITS.bullet}
    aria-invalid={invalid}
    aria-describedby={invalid ? `${id}-hint` : undefined}
    bind:value
  />
  {#if invalid}<small id="{id}-hint" class="error">Start it with https:// or http://.</small>{/if}
</label>
