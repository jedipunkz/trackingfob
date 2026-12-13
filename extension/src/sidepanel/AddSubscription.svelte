<script lang="ts">
  import type { Menu, Subscription } from '../api/types';
  import FolderSelect from '../components/FolderSelect.svelte';
  import Icon from '../components/Icon.svelte';
  import { api } from '../lib/rpc';
  import { subscribeUrl } from '../lib/subscribe';

  interface Props {
    menu: Menu | null;
    showMenuButton: boolean;
    onMenuButton: () => void;
    onSubscribed: (sub: Subscription) => void;
  }

  let { menu, showMenuButton, onMenuButton, onSubscribed }: Props = $props();

  let url = $state('');
  let folderId = $state('');
  let busy = $state(false);
  let message = $state('');
  let messageKind = $state<'error' | 'success' | 'muted'>('muted');
  let candidates = $state<string[]>([]);

  async function submit(target: string): Promise<void> {
    const value = target.trim();
    if (!value) return;
    busy = true;
    message = '';
    try {
      const outcome = await subscribeUrl(api, value, folderId || null);
      switch (outcome.kind) {
        case 'subscribed':
          candidates = [];
          url = '';
          messageKind = 'success';
          message = `「${outcome.subscription.title}」を購読しました。`;
          onSubscribed(outcome.subscription);
          break;
        case 'choose':
          candidates = outcome.candidates;
          messageKind = 'muted';
          message = '複数のフィードが見つかりました。購読するフィードを選んでください。';
          break;
        case 'already':
          messageKind = 'error';
          message = 'このフィードは既に購読しています。';
          break;
        case 'notFeed':
        case 'error':
          messageKind = 'error';
          message = outcome.message;
          break;
      }
    } finally {
      busy = false;
    }
  }

  function onSubmit(e: SubmitEvent): void {
    e.preventDefault();
    candidates = [];
    void submit(url);
  }
</script>

<section class="add" aria-labelledby="add-title">
  <header>
    {#if showMenuButton}
      <button class="icon" aria-label="メニューを開く" title="メニュー" onclick={onMenuButton}><Icon name="menu" /></button>
    {/if}
    <h1 id="add-title">購読を追加</h1>
  </header>

  <form class="stack" onsubmit={onSubmit}>
    <label for="add-url">フィードまたはサイトの URL</label>
    <input id="add-url" type="url" bind:value={url} placeholder="https://example.com/" required disabled={busy} />
    <label for="add-folder">フォルダ</label>
    <FolderSelect id="add-folder" {menu} bind:value={folderId} />
    <div>
      <button class="primary" type="submit" disabled={busy || !url.trim()}>{busy ? '購読中…' : '購読'}</button>
    </div>
  </form>

  {#if message}
    <p class={messageKind} role={messageKind === 'error' ? 'alert' : 'status'}>{message}</p>
  {/if}

  {#if candidates.length > 0}
    <ul class="candidates">
      {#each candidates as c (c)}
        <li>
          <span class="url">{c}</span>
          <button onclick={() => submit(c)} disabled={busy}>このフィードを購読</button>
        </li>
      {/each}
    </ul>
  {/if}

  <p class="muted hint">サイトの URL を入力すると、ページ内のフィードを自動で探します。閲覧中のページのフィードは、ツールバーのアイコンから購読できます。</p>
</section>

<style>
  .add {
    padding: 8px 14px 24px;
    overflow-y: auto;
    height: 100%;
  }
  header {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  h1 {
    font-size: 16px;
    margin: 4px 0 12px;
  }
  form {
    max-width: 520px;
  }
  label {
    font-weight: 600;
    font-size: 13px;
  }
  .candidates {
    list-style: none;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .candidates li {
    display: flex;
    gap: 8px;
    align-items: center;
    justify-content: space-between;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 6px 8px;
  }
  .url {
    overflow-wrap: anywhere;
    font-size: 13px;
  }
  .hint {
    font-size: 12px;
    margin-top: 24px;
  }
</style>
