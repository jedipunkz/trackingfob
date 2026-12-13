<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { describeError } from '../api/errors';
  import type { AuthState } from '../lib/messages';
  import { auth, onAuthChanged } from '../lib/rpc';
  import AccountSection from './AccountSection.svelte';
  import DiscoverySection from './DiscoverySection.svelte';
  import InvitesSection from './InvitesSection.svelte';
  import OpmlSection from './OpmlSection.svelte';
  import PasswordSection from './PasswordSection.svelte';
  import ServerSection from './ServerSection.svelte';

  let authState = $state<AuthState | null>(null);
  let error = $state('');

  async function load(): Promise<void> {
    try {
      authState = await auth.state();
    } catch (e) {
      error = describeError(e);
    }
  }

  onMount(() => {
    const off = onAuthChanged(() => void load());
    void load().then(async () => {
      await tick();
      const id = location.hash.slice(1);
      if (id) document.getElementById(id)?.scrollIntoView();
    });
    return off;
  });

  const user = $derived(authState?.user ?? null);
</script>

<main>
  <h1>trackingfob 設定</h1>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if authState}
    <ServerSection serverUrl={authState.serverUrl} />
    <AccountSection {user} serverConfigured={!!authState.serverUrl} />
    {#if user}
      {#key user.id}
        <DiscoverySection />
        <OpmlSection />
        <PasswordSection />
        {#if user.is_admin}
          <InvitesSection />
        {/if}
      {/key}
    {/if}
  {:else if !error}
    <p class="muted">読み込み中…</p>
  {/if}
</main>

<style>
  main {
    max-width: 760px;
    margin: 0 auto;
    padding: 16px 20px 48px;
  }
  h1 {
    font-size: 20px;
  }
  main :global(section) {
    border-top: 1px solid var(--border);
    padding: 8px 0 16px;
  }
  main :global(h2) {
    font-size: 16px;
  }
</style>
