<script lang="ts">
  import { describeError } from '../api/errors';
  import type { UpdateMeRequest, User } from '../api/types';
  import { PRIVACY_TEXT_DISCOVERY, PRIVACY_TEXT_EXTERNAL_SEARCH } from '../lib/recommendations';
  import { api } from '../lib/rpc';
  import { validateHostname } from '../lib/serverUrl';

  let me = $state<User | null>(null);
  let mastodon = $state('');
  let busy = $state(false);
  let message = $state('');
  let ok = $state(false);

  $effect(() => {
    api
      .me()
      .then((u) => {
        me = u;
        mastodon = u.mastodon_instance ?? '';
      })
      .catch((e: unknown) => (message = describeError(e)));
  });

  async function update(body: UpdateMeRequest, done: string): Promise<void> {
    busy = true;
    message = '';
    try {
      me = await api.updateMe(body);
      mastodon = me.mastodon_instance ?? '';
      ok = true;
      message = done;
    } catch (e) {
      ok = false;
      message = describeError(e);
    } finally {
      busy = false;
    }
  }

  function saveMastodon(e: SubmitEvent): void {
    e.preventDefault();
    const v = validateHostname(mastodon);
    if (!v.ok) {
      ok = false;
      message = v.error;
      return;
    }
    // "" clears the instance (PATCH semantics in docs/api.md).
    void update({ mastodon_instance: v.value }, v.value ? 'Mastodon サーバーを保存しました。' : 'Mastodon サーバーの設定を解除しました。');
  }
</script>

<section id="discovery" aria-labelledby="discovery-title">
  <h2 id="discovery-title">おすすめ</h2>
  {#if !me}
    <p class="muted">読み込み中…</p>
  {:else}
    <label class="check">
      <input
        type="checkbox"
        checked={me.discovery_enabled}
        disabled={busy}
        onchange={(e) => update({ discovery_enabled: e.currentTarget.checked }, '保存しました。')}
      />
      おすすめを有効にする
    </label>
    <p class="muted small">{PRIVACY_TEXT_DISCOVERY}</p>

    <label class="check">
      <input
        type="checkbox"
        checked={me.external_search_enabled}
        disabled={busy}
        onchange={(e) => update({ external_search_enabled: e.currentTarget.checked }, '保存しました。')}
      />
      外部検索 (Hacker News / Mastodon / はてなブックマーク) を使う
    </label>
    <p class="privacy small" role="note">{PRIVACY_TEXT_EXTERNAL_SEARCH}</p>

    <form class="stack form" onsubmit={saveMastodon}>
      <label for="mastodon">Mastodon サーバー (ホスト名のみ、例: mstdn.jp。空欄で解除)</label>
      <div class="row">
        <input id="mastodon" type="text" bind:value={mastodon} placeholder="mstdn.jp" spellcheck="false" autocomplete="off" />
        <button type="submit" disabled={busy}>保存</button>
      </div>
      <p class="muted small">外部検索が有効で、サーバーを設定した場合のみ、そのサーバーのタグ RSS を検索します。</p>
    </form>
  {/if}
  {#if message}<p class={ok ? 'success' : 'error'} role={ok ? 'status' : 'alert'}>{message}</p>{/if}
</section>

<style>
  .check {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 600;
    margin-top: 10px;
  }
  .small {
    font-size: 12px;
    margin: 4px 0 0 26px;
  }
  .privacy {
    border-left: 3px solid var(--accent);
    padding-left: 8px;
  }
  .form {
    max-width: 420px;
    margin-top: 14px;
  }
  .form .small {
    margin-left: 0;
  }
  .form input {
    flex: 1;
  }
</style>
