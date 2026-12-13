<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import { describeError } from '../api/errors';
  import type { Entry, EntryStatusFilter } from '../api/types';
  import Icon from '../components/Icon.svelte';
  import { formatRelative } from '../lib/format';
  import { CursorPager, type PagerSnapshot } from '../lib/pagination';
  import { api } from '../lib/rpc';
  import { entriesQuery, markAllReadBody, sourceTitle, type EntrySource } from '../lib/views';

  interface Props {
    source: EntrySource;
    filter: EntryStatusFilter;
    selectedId: number | null;
    showMenuButton: boolean;
    onMenuButton: () => void;
    onFilterChange: (f: EntryStatusFilter) => void;
    onOpen: (entry: Entry) => void;
    onToggleStar: (entry: Entry) => void;
    onCountsChanged: () => void;
  }

  let { source, filter, selectedId, showMenuButton, onMenuButton, onFilterChange, onOpen, onToggleStar, onCountsChanged }: Props =
    $props();

  const PAGE_SIZE = 50;

  const pager = new CursorPager<Entry>(() => Promise.resolve({ items: [], next_cursor: null }), (e) => e.id);
  let snap = $state<PagerSnapshot<Entry>>(pager.snapshot());
  const unsubscribe = pager.subscribe((s) => (snap = s));
  onDestroy(unsubscribe);

  let loadedAt = $state(new Date().toISOString());
  let confirmMarkAll = $state(false);
  let actionError = $state('');
  let scroller = $state<HTMLElement | null>(null);
  let sentinel = $state<HTMLElement | null>(null);

  function reload(): void {
    const q = entriesQuery(source, filter);
    loadedAt = new Date().toISOString();
    confirmMarkAll = false;
    actionError = '';
    pager.reset((cursor) => api.entries({ ...q, cursor: cursor ?? undefined, limit: PAGE_SIZE }));
    if (scroller) scroller.scrollTop = 0;
    void pager.loadMore();
  }

  // Reload when the source or the filter changes.
  $effect(() => {
    void source;
    void filter;
    untrack(reload);
  });

  // Infinite scroll: load the next page when the sentinel becomes visible.
  $effect(() => {
    if (!sentinel || !scroller) return;
    const io = new IntersectionObserver(
      (records) => {
        if (records.some((r) => r.isIntersecting)) void pager.loadMore();
      },
      { root: scroller, rootMargin: '400px 0px' },
    );
    io.observe(sentinel);
    return () => io.disconnect();
  });

  /** Applies a local change to one entry (called by the parent after state updates). */
  export function patchEntry(id: number, patch: Partial<Pick<Entry, 'is_read' | 'is_starred'>>): void {
    pager.update((e) => (e.id === id ? { ...e, ...patch } : e));
  }

  export function entryAt(id: number, delta: number): Entry | null {
    const i = snap.items.findIndex((e) => e.id === id);
    if (i < 0) return null;
    return snap.items[i + delta] ?? null;
  }

  export function refresh(): void {
    reload();
  }

  async function markAllRead(): Promise<void> {
    confirmMarkAll = false;
    const body = markAllReadBody(source, loadedAt);
    if (!body) return;
    try {
      await api.markAllRead(body);
      onCountsChanged();
      if (filter === 'unread') reload();
      else pager.update((e) => ({ ...e, is_read: true }));
    } catch (e) {
      actionError = describeError(e);
    }
  }

  const filters: { value: EntryStatusFilter; label: string }[] = [
    { value: 'unread', label: '未読' },
    { value: 'starred', label: 'スター' },
    { value: 'all', label: 'すべて' },
  ];

  function filterKeydown(e: KeyboardEvent, index: number): void {
    if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return;
    e.preventDefault();
    const next = filters[(index + (e.key === 'ArrowRight' ? 1 : filters.length - 1)) % filters.length];
    if (next) onFilterChange(next.value);
  }

  const canMarkAll = $derived(source.kind !== 'starred');
</script>

<section class="list" aria-label="記事一覧">
  <header>
    {#if showMenuButton}
      <button class="icon" aria-label="メニューを開く" title="メニュー" onclick={onMenuButton}><Icon name="menu" /></button>
    {/if}
    <h1 title={sourceTitle(source)}>{sourceTitle(source)}</h1>
    <button class="icon" aria-label="再読み込み" title="再読み込み" onclick={reload}><Icon name="refresh" /></button>
  </header>

  <div class="toolbar">
    {#if source.kind !== 'starred'}
      <div class="segmented" role="radiogroup" aria-label="表示する記事">
        {#each filters as f, i (f.value)}
          <button
            role="radio"
            aria-checked={filter === f.value}
            tabindex={filter === f.value ? 0 : -1}
            class:active={filter === f.value}
            onclick={() => onFilterChange(f.value)}
            onkeydown={(e) => filterKeydown(e, i)}>{f.label}</button
          >
        {/each}
      </div>
    {/if}
    <span class="spacer"></span>
    {#if canMarkAll}
      {#if confirmMarkAll}
        <span class="confirm">
          <button class="primary" onclick={markAllRead}>既読にする</button>
          <button onclick={() => (confirmMarkAll = false)}>やめる</button>
        </span>
      {:else}
        <button onclick={() => (confirmMarkAll = true)} title="表示中の対象をすべて既読にする">
          <Icon name="checkAll" size={16} /> すべて既読
        </button>
      {/if}
    {/if}
  </div>

  {#if actionError}<p class="error msg" role="alert">{actionError}</p>{/if}

  <div class="scroller" bind:this={scroller}>
    <ul>
      {#each snap.items as entry (entry.id)}
        <li class:read={entry.is_read} class:selected={entry.id === selectedId}>
          <button class="entry" onclick={() => onOpen(entry)}>
            <span class="dot" aria-hidden="true">{#if !entry.is_read}<Icon name="circleFilled" size={10} />{/if}</span>
            <span class="body">
              <span class="title">{entry.title || '(無題)'}</span>
              <span class="meta">
                <span class="feed">{entry.feed_title}</span>
                <time datetime={entry.published_at}>{formatRelative(entry.published_at)}</time>
                {#if !entry.is_read}<span class="visually-hidden">未読</span>{/if}
              </span>
              {#if entry.summary}<span class="summary">{entry.summary}</span>{/if}
            </span>
          </button>
          <button
            class="icon star"
            class:on={entry.is_starred}
            aria-pressed={entry.is_starred}
            aria-label={entry.is_starred ? 'スターを外す' : 'スターを付ける'}
            title={entry.is_starred ? 'スターを外す' : 'スターを付ける'}
            onclick={() => onToggleStar(entry)}
          >
            <Icon name={entry.is_starred ? 'starFilled' : 'star'} size={16} />
          </button>
        </li>
      {/each}
    </ul>

    <div bind:this={sentinel} class="sentinel"></div>

    {#if snap.loading}
      <p class="muted msg">読み込み中…</p>
    {:else if snap.error}
      <p class="error msg" role="alert">{describeError(snap.error)}</p>
      <p class="msg"><button onclick={() => pager.loadMore()}>再試行</button></p>
    {:else if snap.items.length === 0}
      <p class="muted msg">{filter === 'unread' && source.kind !== 'starred' ? '未読の記事はありません。' : '記事はありません。'}</p>
    {:else if !snap.done}
      <p class="msg"><button onclick={() => pager.loadMore()}>さらに読み込む</button></p>
    {/if}
  </div>
</section>

<style>
  .list {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-width: 0;
  }
  header {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 8px 8px 4px;
  }
  h1 {
    flex: 1;
    font-size: 16px;
    margin: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .toolbar {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 4px 8px 8px;
    border-bottom: 1px solid var(--border);
    flex-wrap: wrap;
  }
  .toolbar button {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: 13px;
  }
  .spacer {
    flex: 1;
  }
  .segmented {
    display: inline-flex;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    overflow: hidden;
  }
  .segmented button {
    border: none;
    border-radius: 0;
    background: transparent;
    padding: 2px 10px;
  }
  .segmented button.active {
    background: var(--accent);
    color: var(--accent-fg);
  }
  .confirm {
    display: inline-flex;
    gap: 4px;
  }
  .scroller {
    flex: 1;
    overflow-y: auto;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li {
    display: flex;
    align-items: flex-start;
    border-bottom: 1px solid var(--border);
  }
  li.selected {
    background: var(--bg-selected);
  }
  .entry {
    flex: 1;
    display: flex;
    gap: 6px;
    text-align: left;
    border: none;
    border-radius: 0;
    background: transparent;
    padding: 8px 4px 8px 8px;
    min-width: 0;
  }
  .entry:hover {
    background: var(--bg-hover);
  }
  .dot {
    flex: none;
    width: 10px;
    padding-top: 5px;
    color: var(--accent);
    line-height: 0;
  }
  .body {
    display: flex;
    flex-direction: column;
    min-width: 0;
    gap: 2px;
  }
  .title {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  li.read .title {
    font-weight: 400;
    color: var(--fg-muted);
  }
  .meta {
    display: flex;
    gap: 8px;
    font-size: 12px;
    color: var(--fg-muted);
    min-width: 0;
  }
  .feed {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  time {
    flex: none;
  }
  .summary {
    font-size: 12px;
    color: var(--fg-muted);
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .star {
    margin: 6px 6px 0 0;
    color: var(--fg-muted);
  }
  .star.on {
    color: var(--star);
  }
  .sentinel {
    height: 1px;
  }
  .msg {
    padding: 0 12px;
    margin: 12px 0;
    text-align: center;
  }
</style>
