<script lang="ts">
  import { onMount } from 'svelte';
  import { describeError } from '../api/errors';
  import type { Menu } from '../api/types';
  import FolderSelect from '../components/FolderSelect.svelte';
  import Icon from '../components/Icon.svelte';
  import { detectFeedsInActiveTab, type DetectionResult } from '../lib/detectFeeds';
  import type { FeedLink } from '../lib/feedLinks';
  import type { AuthState } from '../lib/messages';
  import { api, auth } from '../lib/rpc';
  import { subscribeUrl } from '../lib/subscribe';

  let authState = $state<AuthState | null>(null);
  let unread = $state<number | null>(null);
  let detection = $state<DetectionResult | null>(null);
  let menu = $state<Menu | null>(null);
  let folderId = $state('');
  let windowId: number | null = null;
  let status = $state<Record<string, { kind: 'busy' | 'ok' | 'error'; text: string }>>({});
  let error = $state('');

  const loggedIn = $derived(!!authState?.serverUrl && !!authState.user);

  onMount(async () => {
    void chrome.windows.getCurrent().then((w) => (windowId = w.id ?? null));
    try {
      authState = await auth.state();
    } catch (e) {
      error = describeError(e);
      return;
    }
    void detectFeedsInActiveTab().then((d) => (detection = d));
    if (!loggedIn) return;
    api
      .unreadCount()
      .then((r) => (unread = r.unread))
      .catch((e: unknown) => (error = describeError(e)));
    api
      .menu()
      .then((m) => (menu = m))
      .catch(() => {});
  });

  function openSidePanel(): void {
    // Must run synchronously inside the click handler (user gesture).
    if (windowId !== null) {
      void chrome.sidePanel.open({ windowId }).then(() => window.close());
    }
  }

  async function subscribe(feed: FeedLink, url: string = feed.url): Promise<void> {
    status = { ...status, [feed.url]: { kind: 'busy', text: '購読中…' } };
    const outcome = await subscribeUrl(api, url, folderId || null);
    let next: { kind: 'ok' | 'error'; text: string };
    switch (outcome.kind) {
      case 'subscribed':
        next = { kind: 'ok', text: '購読しました' };
        break;
      case 'already':
        next = { kind: 'error', text: '購読済みです' };
        break;
      case 'choose': {
        // A feed link should resolve to one feed; fall back to the first candidate.
        const first = outcome.candidates[0];
        if (first && first !== url) return subscribe(feed, first);
        next = { kind: 'error', text: 'フィードを特定できません' };
        break;
      }
      case 'notFeed':
      case 'error':
        next = { kind: 'error', text: outcome.message };
        break;
    }
    status = { ...status, [feed.url]: next };
  }

  const typeLabel: Record<FeedLink['type'], string> = { rss: 'RSS', atom: 'Atom', json: 'JSON Feed' };
</script>

<main class="popup">
  <header class="row">
    <strong class="name">trackingfob</strong>
    <span class="spacer"></span>
    {#if loggedIn}
      <span class="unread" aria-live="polite">未読 <b>{unread ?? '…'}</b></span>
    {/if}
  </header>

  {#if authState === null && !error}
    <p class="muted">読み込み中…</p>
  {:else if !loggedIn}
    <p>{authState?.serverUrl ? 'ログインしていません。' : 'サーバー URL が設定されていません。'}</p>
    <button class="primary" onclick={() => chrome.runtime.openOptionsPage()}>設定画面を開く</button>
  {:else}
    <button class="primary wide" onclick={openSidePanel}><Icon name="feed" size={16} /> サイドパネルで読む</button>

    <section aria-labelledby="detected-title">
      <h2 id="detected-title">このページのフィード</h2>
      {#if detection === null}
        <p class="muted">検出中…</p>
      {:else if detection.unavailable}
        <p class="muted">{detection.unavailable}</p>
      {:else if detection.feeds.length === 0}
        <p class="muted">フィードは見つかりませんでした。</p>
      {:else}
        <label class="row folder">
          <span>追加先</span>
          <FolderSelect {menu} bind:value={folderId} />
        </label>
        <ul class="feeds">
          {#each detection.feeds as feed (feed.url)}
            {@const st = status[feed.url]}
            <li>
              <div class="info">
                <span class="title">{feed.title || detection.pageTitle || feed.url}</span>
                <span class="url muted">{typeLabel[feed.type]} · {feed.url}</span>
              </div>
              {#if st?.kind === 'ok'}
                <span class="success">{st.text}</span>
              {:else}
                <button onclick={() => subscribe(feed)} disabled={st?.kind === 'busy'}>購読</button>
              {/if}
              {#if st?.kind === 'error'}<span class="error small">{st.text}</span>{/if}
            </li>
          {/each}
        </ul>
      {/if}
    </section>
  {/if}

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  <footer>
    <button class="link" onclick={() => chrome.runtime.openOptionsPage()}>設定</button>
  </footer>
</main>

<style>
  .popup {
    width: 340px;
    padding: 10px 12px;
  }
  .spacer {
    flex: 1;
  }
  .name {
    font-size: 15px;
  }
  .unread b {
    font-size: 16px;
  }
  .wide {
    width: 100%;
    margin: 10px 0 4px;
    display: inline-flex;
    gap: 6px;
    justify-content: center;
    align-items: center;
    padding: 6px;
  }
  h2 {
    font-size: 13px;
    margin: 12px 0 6px;
  }
  .folder {
    font-size: 12px;
    margin-bottom: 6px;
  }
  .feeds {
    list-style: none;
    padding: 0;
    margin: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .feeds li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 6px 8px;
  }
  .info {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .title {
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .url {
    font-size: 11px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .small {
    font-size: 12px;
    width: 100%;
  }
  footer {
    margin-top: 12px;
    text-align: right;
    font-size: 12px;
  }
</style>
