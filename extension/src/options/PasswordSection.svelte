<script lang="ts">
  import { describeError } from '../api/errors';
  import { PASSWORD_MAX_LENGTH, PASSWORD_MIN_LENGTH } from '../api/types';
  import { api, auth } from '../lib/rpc';

  let current = $state('');
  let next = $state('');
  let confirm = $state('');
  let busy = $state(false);
  let message = $state('');
  let ok = $state(false);

  async function submit(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    message = '';
    ok = false;
    if (next.length < PASSWORD_MIN_LENGTH || next.length > PASSWORD_MAX_LENGTH) {
      message = `新しいパスワードは ${PASSWORD_MIN_LENGTH}〜${PASSWORD_MAX_LENGTH} 文字にしてください。`;
      return;
    }
    if (next !== confirm) {
      message = '確認用のパスワードが一致しません。';
      return;
    }
    busy = true;
    try {
      await api.changePassword({ current_password: current, new_password: next });
      // The server revokes every refresh token, so this session must log in again.
      await auth.logout();
      ok = true;
      message = 'パスワードを変更しました。新しいパスワードで再度ログインしてください。';
      current = next = confirm = '';
    } catch (err) {
      message = describeError(err);
    } finally {
      busy = false;
    }
  }
</script>

<section id="password" aria-labelledby="password-title">
  <h2 id="password-title">パスワード変更</h2>
  <form class="stack form" onsubmit={submit}>
    <label for="pw-current">現在のパスワード</label>
    <input id="pw-current" type="password" autocomplete="current-password" bind:value={current} required />
    <label for="pw-new">新しいパスワード ({PASSWORD_MIN_LENGTH}〜{PASSWORD_MAX_LENGTH} 文字)</label>
    <input id="pw-new" type="password" autocomplete="new-password" bind:value={next} required maxlength={PASSWORD_MAX_LENGTH} />
    <label for="pw-confirm">新しいパスワード (確認)</label>
    <input id="pw-confirm" type="password" autocomplete="new-password" bind:value={confirm} required maxlength={PASSWORD_MAX_LENGTH} />
    <div><button type="submit" disabled={busy}>変更</button></div>
  </form>
  {#if message}<p class={ok ? 'success' : 'error'} role={ok ? 'status' : 'alert'}>{message}</p>{/if}
</section>

<style>
  .form {
    max-width: 360px;
  }
</style>
