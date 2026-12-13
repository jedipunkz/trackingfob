<script lang="ts">
  import { describeError } from '../api/errors';
  import { PASSWORD_MAX_LENGTH, PASSWORD_MIN_LENGTH, type User } from '../api/types';
  import { auth } from '../lib/rpc';

  let { user, serverConfigured }: { user: User | null; serverConfigured: boolean } = $props();

  let mode = $state<'login' | 'register'>('login');
  let email = $state('');
  let password = $state('');
  let inviteCode = $state('');
  let busy = $state(false);
  let error = $state('');

  async function submit(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    error = '';
    if (mode === 'register' && (password.length < PASSWORD_MIN_LENGTH || password.length > PASSWORD_MAX_LENGTH)) {
      error = `パスワードは ${PASSWORD_MIN_LENGTH}〜${PASSWORD_MAX_LENGTH} 文字にしてください。`;
      return;
    }
    busy = true;
    try {
      if (mode === 'login') await auth.login(email.trim(), password);
      else await auth.register(email.trim(), password, inviteCode.trim());
      password = '';
      inviteCode = '';
    } catch (err) {
      error = describeError(err);
    } finally {
      busy = false;
    }
  }

  async function logout(): Promise<void> {
    busy = true;
    try {
      await auth.logout();
    } finally {
      busy = false;
    }
  }
</script>

<section id="account" aria-labelledby="account-title">
  <h2 id="account-title">アカウント</h2>
  {#if !serverConfigured}
    <p class="muted">先にサーバー URL を保存してください。</p>
  {:else if user}
    <p>ログイン中: <strong>{user.email}</strong>{#if user.is_admin}<span class="chip admin">管理者</span>{/if}</p>
    <button onclick={logout} disabled={busy}>ログアウト</button>
  {:else}
    <div class="tabs" role="tablist" aria-label="ログイン方法">
      <button role="tab" aria-selected={mode === 'login'} class:active={mode === 'login'} onclick={() => (mode = 'login')}>ログイン</button>
      <button role="tab" aria-selected={mode === 'register'} class:active={mode === 'register'} onclick={() => (mode = 'register')}>
        招待コードで登録
      </button>
    </div>
    <form class="stack form" onsubmit={submit}>
      <label for="acc-email">メールアドレス</label>
      <input id="acc-email" type="email" autocomplete="username" bind:value={email} required />
      <label for="acc-password">パスワード{mode === 'register' ? ` (${PASSWORD_MIN_LENGTH}〜${PASSWORD_MAX_LENGTH} 文字)` : ''}</label>
      <input
        id="acc-password"
        type="password"
        autocomplete={mode === 'login' ? 'current-password' : 'new-password'}
        bind:value={password}
        required
        maxlength={PASSWORD_MAX_LENGTH}
      />
      {#if mode === 'register'}
        <label for="acc-invite">招待コード</label>
        <input id="acc-invite" type="text" autocomplete="off" spellcheck="false" bind:value={inviteCode} required />
      {/if}
      <div>
        <button class="primary" type="submit" disabled={busy}>{mode === 'login' ? 'ログイン' : '登録'}</button>
      </div>
    </form>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
</section>

<style>
  .form {
    max-width: 360px;
  }
  .admin {
    margin-left: 8px;
  }
  .tabs {
    display: flex;
    border-bottom: 1px solid var(--border);
    margin-bottom: 10px;
  }
  .tabs button {
    border: none;
    border-radius: 0;
    background: transparent;
    border-bottom: 2px solid transparent;
    padding: 6px 14px;
  }
  .tabs button.active {
    border-bottom-color: var(--accent);
    font-weight: 600;
  }
</style>
