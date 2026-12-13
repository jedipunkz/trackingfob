<script lang="ts">
  import { onMount } from 'svelte';
  import { describeError } from '../api/errors';
  import type { Entry, EntryStatusFilter, Menu as MenuData } from '../api/types';
  import { computeLayout } from '../lib/layout';
  import { api, auth, onAuthChanged } from '../lib/rpc';
  import type { AuthState } from '../lib/messages';
  import { STORAGE_KEYS } from '../lib/storageKeys';
  import { viewKey, type View } from '../lib/views';
  import AddSubscription from './AddSubscription.svelte';
  import EntryDetail from './EntryDetail.svelte';
  import EntryList from './EntryList.svelte';
  import Menu from './Menu.svelte';
  import Recommendations from './Recommendations.svelte';

  let authState = $state<AuthState | null>(null);
  let width = $state(window.innerWidth);
  let collapsed = $state(false);
  let overlayOpen = $state(false);
  let menu = $state<MenuData | null>(null);
  let menuError = $state('');
  let view = $state<View>({ kind: 'entries', source: { kind: 'all' } });
  let filter = $state<EntryStatusFilter>('unread');
  let openEntry = $state<Entry | null>(null);
  let list = $state<ReturnType<typeof EntryList> | null>(null);
  let errorMessage = $state('');

  const layout = $derived(computeLayout(width, collapsed));
  const loggedIn = $derived(!!authState?.serverUrl && !!authState.user);

  onMount(() => {
    const onResize = () => (width = window.innerWidth);
    window.addEventListener('resize', onResize);
    const offAuth = onAuthChanged(() => void loadAuth());
    const onVisible = () => {
      if (document.visibilityState === 'visible' && loggedIn) void loadMenu();
    };
    document.addEventListener('visibilitychange', onVisible);
    void chrome.storage.local.get([STORAGE_KEYS.menuCollapsed, STORAGE_KEYS.entryFilter]).then((v) => {
      collapsed = v[STORAGE_KEYS.menuCollapsed] === true;
      const f = v[STORAGE_KEYS.entryFilter];
      if (f === 'unread' || f === 'starred' || f === 'all') filter = f;
    });
    void loadAuth();
    return () => {
      window.removeEventListener('resize', onResize);
      document.removeEventListener('visibilitychange', onVisible);
      offAuth();
    };
  });

  async function loadAuth(): Promise<void> {
    try {
      authState = await auth.state();
      if (authState.serverUrl && authState.user) await loadMenu();
      else menu = null;
    } catch (e) {
      errorMessage = describeError(e);
    }
  }

  async function loadMenu(): Promise<void> {
    try {
      menu = await api.menu();
      menuError = '';
    } catch (e) {
      menuError = describeError(e);
    }
  }

  function select(v: View): void {
    view = v;
    openEntry = null;
    overlayOpen = false;
  }

  function setFilter(f: EntryStatusFilter): void {
    filter = f;
    void chrome.storage.local.set({ [STORAGE_KEYS.entryFilter]: f });
  }

  function toggleCollapse(): void {
    collapsed = !collapsed;
    void chrome.storage.local.set({ [STORAGE_KEYS.menuCollapsed]: collapsed });
  }

  function openSettings(section?: string): void {
    overlayOpen = false;
    if (section) void chrome.tabs.create({ url: chrome.runtime.getURL(`/options.html#${section}`) });
    else void chrome.runtime.openOptionsPage();
  }

  async function setEntryState(entry: Entry, patch: { is_read?: boolean; is_starred?: boolean }): Promise<void> {
    const apply = (p: typeof patch) => {
      list?.patchEntry(entry.id, p);
      if (openEntry?.id === entry.id) openEntry = { ...openEntry, ...p };
    };
    const previous = { is_read: entry.is_read, is_starred: entry.is_starred };
    apply(patch);
    try {
      await api.updateEntryStates([{ entry_id: entry.id, ...patch }]);
      void loadMenu();
    } catch (e) {
      apply(previous);
      errorMessage = describeError(e);
    }
  }

  function open(entry: Entry): void {
    openEntry = entry;
    errorMessage = '';
    if (!entry.is_read) void setEntryState(entry, { is_read: true });
  }

  function step(delta: number): void {
    if (!openEntry || !list) return;
    const next = list.entryAt(openEntry.id, delta);
    if (next) open(next);
  }

  // Move focus into the overlay menu when it opens.
  $effect(() => {
    if (!overlayOpen) return;
    queueMicrotask(() => document.querySelector<HTMLElement>('.menu-overlay button')?.focus());
  });

  function onOverlayKeydown(e: KeyboardEvent): void {
    if (e.key === 'Escape') overlayOpen = false;
  }
</script>

<svelte:window onkeydown={overlayOpen ? onOverlayKeydown : undefined} />

{#if authState === null}
  <p class="center muted">読み込み中…</p>
{:else if !loggedIn}
  <div class="center stack">
    <h1>trackingfob</h1>
    {#if !authState.serverUrl}
      <p>サーバー URL が設定されていません。</p>
    {:else}
      <p>ログインしていません。</p>
    {/if}
    <p><button class="primary" onclick={() => chrome.runtime.openOptionsPage()}>設定画面を開く</button></p>
    {#if errorMessage}<p class="error">{errorMessage}</p>{/if}
  </div>
{:else}
  <div class="shell" class:overlay-mode={layout.mode === 'overlay'} data-layout={layout.mode} style:--menu-width="{layout.menuWidth}px">
    {#if layout.mode === 'docked'}
      <aside class="menu-docked">
        <Menu
          {menu}
          selectedKey={viewKey(view)}
          compact={layout.compactMenu}
          collapsible={true}
          isAdmin={authState.user?.is_admin ?? false}
          onSelect={select}
          onOpenSettings={openSettings}
          onMenuChange={(m) => (menu = m)}
          onReload={loadMenu}
          onToggleCollapse={toggleCollapse}
        />
      </aside>
    {:else if overlayOpen}
      <div class="scrim" role="presentation" onclick={() => (overlayOpen = false)}></div>
      <div class="menu-overlay" role="dialog" aria-modal="true" aria-label="メニュー">
        <Menu
          {menu}
          selectedKey={viewKey(view)}
          compact={false}
          collapsible={false}
          isAdmin={authState.user?.is_admin ?? false}
          onSelect={select}
          onOpenSettings={openSettings}
          onMenuChange={(m) => (menu = m)}
          onReload={loadMenu}
          onClose={() => (overlayOpen = false)}
        />
      </div>
    {/if}

    <main class="content">
      {#if menuError}<p class="error banner" role="alert">{menuError}</p>{/if}
      {#if errorMessage}<p class="error banner" role="alert">{errorMessage}</p>{/if}
      {#if view.kind === 'entries'}
        <div class="pane" class:hidden={openEntry !== null}>
          <EntryList
            bind:this={list}
            source={view.source}
            {filter}
            selectedId={openEntry?.id ?? null}
            showMenuButton={layout.showMenuButton}
            onMenuButton={() => (overlayOpen = true)}
            onFilterChange={setFilter}
            onOpen={open}
            onToggleStar={(e) => setEntryState(e, { is_starred: !e.is_starred })}
            onCountsChanged={loadMenu}
          />
        </div>
        {#if openEntry}
          <div class="pane">
            <EntryDetail
              entry={openEntry}
              onBack={() => (openEntry = null)}
              onToggleStar={(e) => setEntryState(e, { is_starred: !e.is_starred })}
              onToggleRead={(e) => setEntryState(e, { is_read: !e.is_read })}
              onStep={step}
            />
          </div>
        {/if}
      {:else if view.kind === 'recommendations'}
        <Recommendations
          {menu}
          showMenuButton={layout.showMenuButton}
          onMenuButton={() => (overlayOpen = true)}
          onOpenSettings={openSettings}
          onChanged={loadMenu}
        />
      {:else if view.kind === 'add'}
        <AddSubscription {menu} showMenuButton={layout.showMenuButton} onMenuButton={() => (overlayOpen = true)} onSubscribed={() => loadMenu()} />
      {/if}
    </main>
  </div>
{/if}

<style>
  :global(html),
  :global(body) {
    height: 100%;
    overflow: hidden;
  }
  :global(#app) {
    height: 100%;
  }
  .center {
    padding: 24px;
    text-align: center;
  }
  .center h1 {
    font-size: 18px;
  }
  .shell {
    position: relative;
    display: flex;
    height: 100%;
  }
  .menu-docked {
    flex: none;
    width: var(--menu-width);
    transition: width 0.15s ease;
    height: 100%;
  }
  .menu-overlay {
    position: absolute;
    inset: 0 auto 0 0;
    width: min(280px, 85vw);
    z-index: 20;
    box-shadow: var(--shadow);
  }
  .scrim {
    position: absolute;
    inset: 0;
    background: rgba(0, 0, 0, 0.35);
    z-index: 10;
  }
  .content {
    flex: 1;
    min-width: 0;
    height: 100%;
    display: flex;
    flex-direction: column;
  }
  .pane {
    flex: 1;
    min-height: 0;
  }
  .pane.hidden {
    display: none;
  }
  .banner {
    margin: 0;
    padding: 6px 10px;
    font-size: 13px;
    border-bottom: 1px solid var(--border);
  }
</style>
