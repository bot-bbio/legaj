<script lang="ts">
  /**
   * The setup wizard (R65): Welcome, Gemini key, Save folder, Resume,
   * Review profile, Letter style, Clipper. It opens at Welcome on first
   * run and from "Run setup again", or at a step from the setup checklist;
   * every step is open from the progress list, done or not. Skip skips
   * only the step it's on, which stays on the checklist until its data
   * exists. Finish lands on Home.
   */
  import { api } from '../../lib/api';
  import { errorMessage } from '../../lib/errors';
  import { closeWizard, onboardingStore, type WizardStep } from '../../lib/stores/onboarding';
  import { navigate } from '../../lib/stores/route';
  import ClipperStep from './ClipperStep.svelte';
  import KeyStep from './KeyStep.svelte';
  import LetterStyleStep from './LetterStyleStep.svelte';
  import ResumeStep from './ResumeStep.svelte';
  import ReviewStep from './ReviewStep.svelte';
  import SaveFolderStep from './SaveFolderStep.svelte';
  import WelcomeStep from './WelcomeStep.svelte';

  let { start = 'welcome' }: { start?: WizardStep } = $props();

  const steps: readonly { id: WizardStep; label: string }[] = [
    { id: 'welcome', label: 'Welcome' },
    { id: 'key', label: 'Gemini key' },
    { id: 'folder', label: 'Save folder' },
    { id: 'resume', label: 'Resume' },
    { id: 'profile', label: 'Review profile' },
    { id: 'letter', label: 'Letter style' },
    { id: 'clipper', label: 'Clipper' },
  ];

  // The wizard is rebuilt for each opening (App keys it by step).
  let index = $state(Math.max(0, steps.findIndex((s) => s.id === start)));
  let finishing = $state(false);
  let failure = $state('');

  const current = $derived(steps[index]?.id ?? 'welcome');
  const done = (id: WizardStep): boolean =>
    $onboardingStore.status === 'ready' && $onboardingStore.data.steps.some((s) => s.id === id && s.done);

  function next(): void {
    if (index < steps.length - 1) index += 1;
  }

  async function finish(): Promise<void> {
    finishing = true;
    failure = '';
    try {
      await api.finishOnboarding();
      // Finishing completes the clipper step (R102): Home's checklist must
      // show that at once, not after the change event.
      await onboardingStore.refresh();
      closeWizard();
      navigate('home');
    } catch (err) {
      failure = errorMessage(err);
    } finally {
      finishing = false;
    }
  }
</script>

<div class="wizard">
  <header>
    <h1>Set up LeGaJ</h1>
    <ol class="progress" aria-label="Setup steps">
      {#each steps as s, i (s.id)}
        <li>
          <button
            type="button"
            class="step"
            class:done={s.id !== 'welcome' && done(s.id)}
            aria-current={i === index ? 'step' : undefined}
            onclick={() => (index = i)}>{s.label}</button
          >
        </li>
      {/each}
    </ol>
  </header>

  <section class="card">
    {#if current === 'welcome'}
      <WelcomeStep onnext={next} />
    {:else if current === 'key'}
      <KeyStep alreadySaved={done('key')} onnext={next} />
    {:else if current === 'folder'}
      <SaveFolderStep alreadyChosen={done('folder')} onnext={next} />
    {:else if current === 'resume'}
      <ResumeStep onnext={next} />
    {:else if current === 'profile'}
      <ReviewStep onnext={next} onfolder={() => (index = steps.findIndex((s) => s.id === 'folder'))} />
    {:else if current === 'letter'}
      <LetterStyleStep alreadySaved={done('letter')} onnext={next} />
    {:else}
      <ClipperStep onfinish={finish} busy={finishing} />
    {/if}
    {#if failure}<p class="error" role="alert">{failure}</p>{/if}
  </section>

  {#if index > 0}
    <p><button type="button" class="secondary" onclick={() => (index -= 1)}>Back</button></p>
  {/if}
</div>

<style>
  .wizard {
    max-width: 52rem;
    margin: 2rem auto;
    padding: 0 1.5rem;
  }
  .progress {
    display: flex;
    flex-wrap: wrap;
    gap: 0.25rem 1rem;
    padding: 0;
    list-style: none;
  }
  .step {
    padding: 0.2rem 0;
    border: 0;
    background: none;
    color: var(--muted);
  }
  .step.done {
    color: var(--text);
  }
  .step[aria-current='step'] {
    color: var(--accent);
    font-weight: 600;
  }
  .wizard :global(.actions) {
    display: flex;
    flex-wrap: wrap;
    gap: 0.75rem;
    margin-top: 1.25rem;
  }
</style>
