<script lang="ts">
  import { ApiError, describeError } from '../api/errors';
  import type { Invite, InviteStatus } from '../api/types';
  import { formatDateTime } from '../lib/format';
  import { api } from '../lib/rpc';

  let invites = $state<Invite[]>([]);
  let loading = $state(true);
  let email = $state('');
  let busy = $state(false);
  let error = $state('');
  let created = $state<{ code: string; email: string | null } | null>(null);
  let copied = $state(false);
  let confirmId = $state<string | null>(null);

  const STATUS_LABEL: Record<InviteStatus, string> = { active: '有効', used: '使用済み', expired: '期限切れ' };

  async function load(): Promise<void> {
    loading = true;
    try {
      invites = (await api.invites()).items;
      error = '';
    } catch (e) {
      error = describeError(e);
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    void load();
  });

  async function create(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    busy = true;
    error = '';
    copied = false;
    try {
      const res = await api.createInvite(email.trim() || null);
      created = { code: res.code, email: res.invite.email };
      email = '';
      await load();
    } catch (err) {
      error = describeError(err);
    } finally {
      busy = false;
    }
  }

  async function copy(): Promise<void> {
    if (!created) return;
    try {
      await navigator.clipboard.writeText(created.code);
      copied = true;
    } catch {
      error = 'コピーできませんでした。手動で選択してコピーしてください。';
    }
  }

  async function revoke(id: string): Promise<void> {
    confirmId = null;
    busy = true;
    try {
      await api.revokeInvite(id);
      await load();
    } catch (e) {
      error = e instanceof ApiError && e.status === 409 ? '使用済みの招待は失効できません。' : describeError(e);
    } finally {
      busy = false;
    }
  }
</script>

<section id="invites" aria-labelledby="invites-title">
  <h2 id="invites-title">招待管理</h2>
  <form class="row wrap" onsubmit={create}>
    <label for="invite-email">メールアドレス (任意。指定するとそのアドレスでのみ登録可)</label>
    <input id="invite-email" type="email" bind:value={email} placeholder="user@example.com" />
    <button class="primary" type="submit" disabled={busy}>招待コードを発行</button>
  </form>

  {#if created}
    <div class="created" role="status">
      <p><strong>招待コード</strong>{created.email ? ` (${created.email} 専用)` : ''}: この画面を閉じると再表示できません。7 日で失効します。</p>
      <div class="row">
        <code class="code">{created.code}</code>
        <button onclick={copy}>{copied ? 'コピーしました' : 'コピー'}</button>
        <button class="link" onclick={() => (created = null)}>閉じる</button>
      </div>
    </div>
  {/if}

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if loading}
    <p class="muted">読み込み中…</p>
  {:else if invites.length === 0}
    <p class="muted">招待はまだありません。</p>
  {:else}
    <div class="table-wrap">
      <table>
        <thead>
          <tr><th>メール</th><th>状態</th><th>発行</th><th>期限</th><th>使用者</th><th></th></tr>
        </thead>
        <tbody>
          {#each invites as inv (inv.id)}
            <tr>
              <td>{inv.email ?? '(指定なし)'}</td>
              <td><span class="chip status-{inv.status}">{STATUS_LABEL[inv.status]}</span></td>
              <td>{formatDateTime(inv.created_at)}</td>
              <td>{formatDateTime(inv.expires_at)}</td>
              <td>{inv.used_by_email ?? ''}{inv.used_at ? ` (${formatDateTime(inv.used_at)})` : ''}</td>
              <td>
                {#if inv.status !== 'used'}
                  {#if confirmId === inv.id}
                    <button class="danger" onclick={() => revoke(inv.id)} disabled={busy}>失効する</button>
                    <button onclick={() => (confirmId = null)}>やめる</button>
                  {:else}
                    <button class="danger" onclick={() => (confirmId = inv.id)} disabled={busy}>失効</button>
                  {/if}
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>

<style>
  .wrap {
    flex-wrap: wrap;
  }
  .wrap label {
    width: 100%;
    font-size: 13px;
  }
  .wrap input {
    flex: 1;
    min-width: 200px;
  }
  .created {
    margin: 12px 0;
    padding: 10px;
    border: 1px solid var(--accent);
    border-radius: var(--radius);
  }
  .code {
    font-size: 16px;
    padding: 4px 8px;
    background: var(--bg-alt);
    border-radius: var(--radius);
    user-select: all;
    overflow-wrap: anywhere;
  }
  .table-wrap {
    overflow-x: auto;
    margin-top: 12px;
  }
  table {
    border-collapse: collapse;
    width: 100%;
    font-size: 13px;
  }
  th,
  td {
    text-align: left;
    padding: 4px 6px;
    border-bottom: 1px solid var(--border);
    white-space: nowrap;
  }
  .status-used,
  .status-expired {
    color: var(--fg-muted);
  }
</style>
