<script lang="ts">
  import { describeError } from '../api/errors';
  import { auth } from '../lib/rpc';
  import { normalizeServerUrl, originPermissionPattern } from '../lib/serverUrl';

  let { serverUrl }: { serverUrl: string | null } = $props();

  // Follows the stored URL but can be edited locally until saved.
  let input = $derived(serverUrl ?? '');
  let message = $state('');
  let ok = $state(false);
  let busy = $state(false);

  function save(e: SubmitEvent): void {
    e.preventDefault();
    message = '';
    const result = normalizeServerUrl(input);
    if (!result.ok) {
      ok = false;
      message = result.error;
      return;
    }
    busy = true;
    // chrome.permissions.request must be called directly from the user gesture.
    chrome.permissions
      .request({ origins: [originPermissionPattern(result.origin)] })
      .then(async (granted) => {
        if (!granted) {
          ok = false;
          message = `${result.origin} へのアクセスが許可されませんでした。`;
          return;
        }
        const changed = result.url !== serverUrl;
        await auth.setServerUrl(result.url);
        input = result.url;
        ok = true;
        message = changed && serverUrl ? '保存しました。サーバーを変更したため再度ログインしてください。' : '保存しました。';
      })
      .catch((err: unknown) => {
        ok = false;
        message = describeError(err);
      })
      .finally(() => {
        busy = false;
      });
  }
</script>

<section id="server" aria-labelledby="server-title">
  <h2 id="server-title">サーバー</h2>
  <form class="stack" onsubmit={save}>
    <label for="server-url">サーバー URL (https のみ)</label>
    <div class="row">
      <input id="server-url" type="url" value={input}
        oninput={(e) => (input = e.currentTarget.value)} placeholder="https://rss.example.com" required disabled={busy} />
      <button class="primary" type="submit" disabled={busy}>保存</button>
    </div>
    <p class="muted small">保存時に、このサーバーへのアクセス許可をブラウザが確認します。許可はこのサーバーの origin のみに限られます。</p>
  </form>
  {#if message}<p class={ok ? 'success' : 'error'} role={ok ? 'status' : 'alert'}>{message}</p>{/if}
</section>

<style>
  input {
    flex: 1;
  }
  .small {
    font-size: 12px;
    margin: 0;
  }
</style>
