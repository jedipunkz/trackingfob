<script lang="ts">
  import { onMount } from 'svelte';
  import { ApiError, describeError } from '../api/errors';
  import type { Candidate, CandidateStatus, InterestMode, InterestTerm, Menu, User } from '../api/types';
  import FolderSelect from '../components/FolderSelect.svelte';
  import Icon from '../components/Icon.svelte';
  import { displayHost, formatDateTime, formatRelative } from '../lib/format';
  import {
    candidateReasons,
    INTEREST_MODE_LABEL,
    INTEREST_MODES,
    PRIVACY_TEXT_DISCOVERY,
    PRIVACY_TEXT_EXTERNAL_SEARCH,
  } from '../lib/recommendations';
  import { api } from '../lib/rpc';
  import { openExternal } from '../lib/tabs';

  interface Props {
    menu: Menu | null;
    showMenuButton: boolean;
    onMenuButton: () => void;
    onOpenSettings: (section?: string) => void;
    onChanged: () => void;
  }

  let { menu, showMenuButton, onMenuButton, onOpenSettings, onChanged }: Props = $props();

  let me = $state<User | null>(null);
  let loadingMe = $state(true);
  let tab = $state<CandidateStatus>('new');
  let items = $state<Candidate[]>([]);
  let lastRunAt = $state<string | null>(null);
  let loading = $state(false);
  let error = $state('');
  let notice = $state('');
  let busyId = $state<string | null>(null);

  let showInterests = $state(false);
  let interests = $state<InterestTerm[]>([]);
  let interestsError = $state('');

  let dialog = $state<HTMLDialogElement | null>(null);
  let subscribeTarget = $state<Candidate | null>(null);
  let subscribeFolder = $state('');

  onMount(() => {
    void loadMe();
  });

  async function loadMe(): Promise<void> {
    loadingMe = true;
    try {
      me = await api.me();
      if (me.discovery_enabled) await load();
    } catch (e) {
      error = describeError(e);
    } finally {
      loadingMe = false;
    }
  }

  async function load(): Promise<void> {
    loading = true;
    error = '';
    try {
      const res = await api.recommendations(tab);
      items = res.items;
      lastRunAt = res.last_run_at;
    } catch (e) {
      error = describeError(e);
    } finally {
      loading = false;
    }
  }

  function selectTab(t: CandidateStatus): void {
    if (tab === t) return;
    tab = t;
    notice = '';
    void load();
  }

  async function enable(): Promise<void> {
    try {
      me = await api.updateMe({ discovery_enabled: true });
      await load();
    } catch (e) {
      error = describeError(e);
    }
  }

  async function refresh(): Promise<void> {
    notice = '';
    try {
      await api.refreshRecommendations();
      notice = '更新を受け付けました。数分後に再読み込みしてください。';
    } catch (e) {
      notice =
        e instanceof ApiError && e.status === 429 ? '手動更新は 1 時間に 1 回までです。しばらくしてから再試行してください。' : describeError(e);
    }
  }

  async function act(c: Candidate, action: () => Promise<unknown>, done: string): Promise<void> {
    busyId = c.id;
    notice = '';
    try {
      await action();
      items = items.filter((i) => i.id !== c.id);
      notice = done;
      onChanged();
    } catch (e) {
      notice = describeError(e);
    } finally {
      busyId = null;
    }
  }

  function openSubscribe(c: Candidate): void {
    subscribeTarget = c;
    subscribeFolder = '';
    dialog?.showModal();
  }

  async function confirmSubscribe(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const c = subscribeTarget;
    dialog?.close();
    if (!c) return;
    await act(c, () => api.subscribeCandidate(c.id, subscribeFolder || null), `「${c.title}」を購読しました。`);
  }

  async function toggleInterests(): Promise<void> {
    showInterests = !showInterests;
    if (showInterests) {
      interestsError = '';
      try {
        interests = (await api.interests()).items;
      } catch (e) {
        interestsError = describeError(e);
      }
    }
  }

  async function setMode(term: InterestTerm, mode: InterestMode): Promise<void> {
    if (term.mode === mode) return;
    try {
      const updated = await api.setInterestMode(term.term, mode);
      interests = interests.map((t) => (t.term === term.term ? updated : t));
    } catch (e) {
      interestsError = describeError(e);
    }
  }
</script>

<section class="reco" aria-labelledby="reco-title">
  <header>
    {#if showMenuButton}
      <button class="icon" aria-label="メニューを開く" title="メニュー" onclick={onMenuButton}><Icon name="menu" /></button>
    {/if}
    <h1 id="reco-title">おすすめ</h1>
    {#if me?.discovery_enabled}
      <button onclick={toggleInterests} aria-expanded={showInterests}>関心ワード</button>
      <button class="icon" title="今すぐ更新 (1 時間に 1 回)" aria-label="おすすめを今すぐ更新" onclick={refresh}><Icon name="refresh" /></button>
    {/if}
  </header>

  {#if loadingMe}
    <p class="muted">読み込み中…</p>
  {:else if me && !me.discovery_enabled}
    <div class="off">
      <p>おすすめ機能はオフになっています。</p>
      <p class="muted">{PRIVACY_TEXT_DISCOVERY}</p>
      <button class="primary" onclick={enable}>有効にする</button>
    </div>
  {:else if me}
    {#if lastRunAt}
      <p class="muted small">最終実行: {formatDateTime(lastRunAt)}</p>
    {:else}
      <p class="muted small">まだ実行されていません。毎日 1 回自動で候補を探します。</p>
    {/if}

    {#if showInterests}
      <div class="interests" aria-label="関心ワード">
        <h2>関心ワード</h2>
        <p class="muted small">固定: 常に検索に使う / 除外: 使わない / 自動: 抽出結果に任せる</p>
        {#if interestsError}<p class="error" role="alert">{interestsError}</p>{/if}
        {#if interests.length === 0 && !interestsError}
          <p class="muted">関心ワードはまだありません。</p>
        {/if}
        <ul>
          {#each interests as term (term.term)}
            <li class:excluded={term.mode === 'excluded'}>
              <span class="term">{term.term}</span>
              <span class="modes" role="radiogroup" aria-label="{term.term} の扱い">
                {#each INTEREST_MODES as mode (mode)}
                  <button
                    role="radio"
                    aria-checked={term.mode === mode}
                    class:active={term.mode === mode}
                    onclick={() => setMode(term, mode)}>{INTEREST_MODE_LABEL[mode]}</button
                  >
                {/each}
              </span>
            </li>
          {/each}
        </ul>
      </div>
    {/if}

    <div class="tabs" role="tablist" aria-label="候補の種類">
      <button role="tab" aria-selected={tab === 'new'} class:active={tab === 'new'} onclick={() => selectTab('new')}>新着</button>
      <button role="tab" aria-selected={tab === 'later'} class:active={tab === 'later'} onclick={() => selectTab('later')}>あとで</button>
    </div>

    {#if notice}<p class="notice" role="status">{notice}</p>{/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}

    {#if loading}
      <p class="muted">読み込み中…</p>
    {:else if items.length === 0 && !error}
      <p class="muted">{tab === 'new' ? '新しい候補はありません。' : '「あとで」にした候補はありません。'}</p>
    {:else}
      <div role="tabpanel">
      <ul class="cards">
        {#each items as c (c.id)}
          <li class="card">
            <h3>
              <a href={c.site_url} onclick={(e) => (e.preventDefault(), openExternal(c.site_url))}>{c.title}</a>
            </h3>
            <p class="site muted">{displayHost(c.site_url)}</p>
            {#if c.description}<p class="desc">{c.description}</p>{/if}
            {#if c.sample_entries.length > 0}
              <ul class="samples">
                {#each c.sample_entries.slice(0, 3) as s (s.url)}
                  <li>
                    <a href={s.url} onclick={(e) => (e.preventDefault(), openExternal(s.url))}>{s.title}</a>
                    <span class="muted small">{formatRelative(s.published_at)}</span>
                  </li>
                {/each}
              </ul>
            {/if}
            <ul class="reasons">
              {#each candidateReasons(c) as r (r)}
                <li>{r}</li>
              {/each}
            </ul>
            {#if c.matched_terms.length > 0}
              <p class="terms">
                {#each c.matched_terms.slice(0, 5) as t (t)}<span class="chip">{t}</span>{/each}
              </p>
            {/if}
            <div class="actions">
              <button class="primary" disabled={busyId === c.id} onclick={() => openSubscribe(c)}>購読</button>
              {#if c.status !== 'later'}
                <button disabled={busyId === c.id} onclick={() => act(c, () => api.laterCandidate(c.id), '「あとで」に移しました。')}>あとで</button>
              {/if}
              <button disabled={busyId === c.id} onclick={() => act(c, () => api.dismissCandidate(c.id), '今後この候補は表示しません。')}>不要</button>
            </div>
          </li>
        {/each}
      </ul>
      </div>
    {/if}

    {#if !me.external_search_enabled}
      <aside class="external">
        <h2>Hacker News / Mastodon / はてなブックマークからも探す</h2>
        <p class="muted small">{PRIVACY_TEXT_EXTERNAL_SEARCH}</p>
        <button class="link" onclick={() => onOpenSettings('discovery')}>設定画面で外部検索を有効にする</button>
      </aside>
    {/if}
  {:else if error}
    <p class="error" role="alert">{error}</p>
  {/if}
</section>

<dialog bind:this={dialog} aria-labelledby="sub-dialog-title">
  <form method="dialog" onsubmit={confirmSubscribe} class="stack">
    <h2 id="sub-dialog-title">「{subscribeTarget?.title}」を購読</h2>
    <label for="reco-folder">フォルダ</label>
    <FolderSelect id="reco-folder" {menu} bind:value={subscribeFolder} />
    <div class="row">
      <button class="primary" type="submit">購読</button>
      <button type="button" onclick={() => dialog?.close()}>キャンセル</button>
    </div>
  </form>
</dialog>

<style>
  .reco {
    padding: 8px 14px 24px;
    height: 100%;
    overflow-y: auto;
  }
  header {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  h1 {
    flex: 1;
    font-size: 16px;
    margin: 4px 0;
  }
  h2 {
    font-size: 14px;
    margin: 0 0 6px;
  }
  .small {
    font-size: 12px;
  }
  .off {
    margin-top: 16px;
  }
  .tabs {
    display: flex;
    gap: 0;
    border-bottom: 1px solid var(--border);
    margin: 8px 0;
  }
  .tabs button {
    border: none;
    border-radius: 0;
    background: transparent;
    padding: 6px 14px;
    border-bottom: 2px solid transparent;
  }
  .tabs button.active {
    border-bottom-color: var(--accent);
    font-weight: 600;
  }
  .notice {
    font-size: 13px;
  }
  .cards {
    list-style: none;
    padding: 0;
    margin: 0;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .card {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 10px 12px;
  }
  .card h3 {
    font-size: 15px;
    margin: 0;
    overflow-wrap: anywhere;
  }
  .site {
    margin: 0 0 4px;
    font-size: 12px;
  }
  .desc {
    margin: 4px 0;
    font-size: 13px;
  }
  .samples {
    margin: 6px 0;
    padding-left: 18px;
    font-size: 13px;
  }
  .samples a {
    margin-right: 6px;
  }
  .reasons {
    list-style: none;
    padding: 0;
    margin: 6px 0 4px;
    font-size: 12px;
    color: var(--fg-muted);
  }
  .reasons li::before {
    content: '・';
  }
  .terms {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin: 4px 0;
  }
  .actions {
    display: flex;
    gap: 6px;
    margin-top: 8px;
  }
  .interests {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 8px 10px;
    margin: 8px 0;
  }
  .interests ul {
    list-style: none;
    padding: 0;
    margin: 0;
  }
  .interests li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
    padding: 3px 0;
    border-bottom: 1px solid var(--border);
  }
  .interests li.excluded .term {
    text-decoration: line-through;
    color: var(--fg-muted);
  }
  .modes {
    display: inline-flex;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    overflow: hidden;
  }
  .modes button {
    border: none;
    border-radius: 0;
    background: transparent;
    font-size: 12px;
    padding: 1px 8px;
  }
  .modes button.active {
    background: var(--accent);
    color: var(--accent-fg);
  }
  .external {
    margin-top: 20px;
    padding: 10px 12px;
    border: 1px dashed var(--border);
    border-radius: var(--radius);
  }
  dialog {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg);
    color: var(--fg);
    box-shadow: var(--shadow);
    max-width: min(360px, 92vw);
  }
  dialog::backdrop {
    background: rgba(0, 0, 0, 0.35);
  }
</style>
