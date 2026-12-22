<script lang="ts">
  import ClipperBanner from './components/ClipperBanner.svelte';
  import ModelNoticeBanner from './components/ModelNoticeBanner.svelte';
  import SetupChecklist from './components/SetupChecklist.svelte';
  import StartupGate from './components/StartupGate.svelte';
  import Theme from './components/Theme.svelte';
  import TopBar from './components/TopBar.svelte';
  import UpdateBanner from './components/UpdateBanner.svelte';
  import { onboardingStore, openWizard, wizard } from './lib/stores/onboarding';
  import { navigate, route } from './lib/stores/route';
  import Files from './views/Files.svelte';
  import FollowUps from './views/FollowUps.svelte';
  import Help from './views/Help.svelte';
  import Home from './views/Home.svelte';
  import Interviews from './views/Interviews.svelte';
  import Wizard from './views/Onboarding/Wizard.svelte';
  import Pipeline from './views/Pipeline.svelte';
  import Profile from './views/Profile.svelte';
  import Settings from './views/Settings.svelte';

  // Open the wizard once, on first run (R7). After that it only opens from
  // the setup checklist. firstRun shows it from the very first frame, so the
  // shell never flashes (and never loads its views) before the wizard.
  let autoOpened = $state(false);
  const firstRun = $derived($onboardingStore.status === 'ready' && !$onboardingStore.data.finished && !autoOpened);
  $effect(() => {
    if (firstRun) {
      autoOpened = true;
      openWizard('key');
    }
  });
</script>

<StartupGate>
  <Theme />
  {#if $onboardingStore.status === 'loading'}
    <p class="muted center">Loading…</p>
  {:else if $wizard.open || firstRun}
    {#key $wizard.step}
      <Wizard start={$wizard.open ? $wizard.step : 'key'} />
    {/key}
  {:else}
    <div class="shell">
      <TopBar active={$route} onselect={navigate} />
      <main>
        <UpdateBanner />
        <ClipperBanner />
        <ModelNoticeBanner />
        <SetupChecklist />
        {#if $route === 'home'}
          <Home />
        {:else if $route === 'pipeline'}
          <Pipeline />
        {:else if $route === 'interviews'}
          <Interviews />
          <!-- Follow-ups live under Interviews; item 33 joins the two (R73). -->
          <section class="followups"><FollowUps /></section>
        {:else if $route === 'files'}
          <Files />
        {:else if $route === 'profile'}
          <Profile />
        {:else if $route === 'help'}
          <Help />
        {:else}
          <Settings />
        {/if}
      </main>
    </div>
  {/if}
</StartupGate>

<style>
  .shell {
    display: flex;
    flex-direction: column;
    height: 100vh;
  }
  main {
    flex: 1;
    min-height: 0;
    padding: 1.5rem 2rem;
    overflow: auto;
  }
  main :global(h1) {
    margin: 0 0 1rem;
    font-size: 1.5rem;
  }
  .followups {
    margin-top: 2.5rem;
  }
  .center {
    text-align: center;
    margin-top: 30vh;
  }
</style>
