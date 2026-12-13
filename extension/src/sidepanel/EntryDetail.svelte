<script lang="ts">
  import { untrack } from 'svelte';
  import { describeError } from '../api/errors';
  import type { Entry, EntryDetail } from '../api/types';
  import Icon from '../components/Icon.svelte';
  import { formatDateTime } from '../lib/format';
  import { api } from '../lib/rpc';
  import { openExternal } from '../lib/tabs';
  import ArticleFrame from './ArticleFrame.svelte';

  interface Props {
    entry: Entry;
    onBack: () => void;
    onToggleStar: (entry: Entry) => void;
    onToggleRead: (entry: Entry) => void;
    onStep: (delta: number) => void;
  }

  let { entry, onBack, onToggleStar, onToggleRead, onStep }: Props = $props();

  let detail = $state<EntryDetail | null>(null);
  let error = $state('');
  let loading = $state(false);
  let container = $state<HTMLElement | null>(null);

  $effect(() => {
    const id = entry.id;
    let cancelled = false;
    loading = true;
    error = '';
    detail = null;
    api
      .entry(id)
      .then((d) => {
        if (!cancelled) detail = d;
      })
      .catch((e: unknown) => {
        if (!cancelled) error = describeError(e);
      })
      .finally(() => {
        if (!cancelled) loading = false;
      });
    untrack(() => {
      container?.scrollTo({ top: 0 });
      container?.focus();
    });
    return () => {
      cancelled = true;
    };
  });

  function onKeydown(e: KeyboardEvent): void {
    const t = e.target;
    if (e.altKey || e.ctrlKey || e.metaKey || e.defaultPrevented) return;
    if (t instanceof HTMLInputElement || t instanceof HTMLTextAreaElement || t instanceof HTMLSelectElement) return;
    if (t instanceof Element && t.closest('dialog, [role="dialog"]')) return;
    if (e.key === 'Escape' || e.key === 'Backspace') {
      e.preventDefault();
      onBack();
    } else if (e.key === 'j') {
      onStep(1);
    } else if (e.key === 'k') {
      onStep(-1);
    } else if (e.key === 's') {
      onToggleStar(entry);
    } else if (e.key === 'm') {
      onToggleRead(entry);
    } else if (e.key === 'v') {
      openExternal(entry.url);
    }
  }
</script>

<svelte:window onkeydown={onKeydown} />

<section class="detail" aria-label="記事" tabindex="-1" bind:this={container}>
  <header class="bar">
    <button class="icon" aria-label="一覧へ戻る" title="一覧へ戻る (Esc)" onclick={onBack}><Icon name="chevronLeft" /></button>
    <span class="spacer"></span>
    <button class="icon" aria-label="前の記事" title="前の記事 (k)" onclick={() => onStep(-1)}><Icon name="up" /></button>
    <button class="icon" aria-label="次の記事" title="次の記事 (j)" onclick={() => onStep(1)}><Icon name="down" /></button>
    <button
      class="icon"
      aria-pressed={!entry.is_read}
      aria-label={entry.is_read ? '未読にする' : '既読にする'}
      title={entry.is_read ? '未読にする (m)' : '既読にする (m)'}
      onclick={() => onToggleRead(entry)}
    >
      <Icon name={entry.is_read ? 'circle' : 'circleFilled'} />
    </button>
    <button
      class="icon star"
      class:on={entry.is_starred}
      aria-pressed={entry.is_starred}
      aria-label={entry.is_starred ? 'スターを外す' : 'スターを付ける'}
      title={entry.is_starred ? 'スターを外す (s)' : 'スターを付ける (s)'}
      onclick={() => onToggleStar(entry)}
    >
      <Icon name={entry.is_starred ? 'starFilled' : 'star'} />
    </button>
    <button class="icon" aria-label="元の記事を新しいタブで開く" title="元の記事を開く (v)" onclick={() => openExternal(entry.url)}>
      <Icon name="external" />
    </button>
  </header>

  <div class="content">
    <h1>
      <a href={entry.url} target="_blank" rel="noopener noreferrer" onclick={(e) => (e.preventDefault(), openExternal(entry.url))}>
        {entry.title || '(無題)'}
      </a>
    </h1>
    <p class="meta">
      <span>{entry.feed_title}</span>
      {#if entry.author}<span>{entry.author}</span>{/if}
      <time datetime={entry.published_at}>{formatDateTime(entry.published_at)}</time>
    </p>

    {#if loading}
      <p class="muted">読み込み中…</p>
    {:else if error}
      <p class="error" role="alert">{error}</p>
    {:else if detail}
      {#if detail.content_html}
        <ArticleFrame html={detail.content_html} baseUrl={detail.url} />
      {:else if detail.summary}
        <p class="summary">{detail.summary}</p>
      {:else}
        <p class="muted">本文はありません。</p>
      {/if}
      <p class="open-original">
        <button onclick={() => openExternal(entry.url)}><Icon name="external" size={14} /> 元の記事を開く</button>
      </p>
    {/if}
  </div>
</section>

<style>
  .detail {
    height: 100%;
    overflow-y: auto;
    outline: none;
  }
  .bar {
    position: sticky;
    top: 0;
    display: flex;
    align-items: center;
    gap: 2px;
    padding: 6px 8px;
    background: var(--bg);
    border-bottom: 1px solid var(--border);
    z-index: 1;
  }
  .spacer {
    flex: 1;
  }
  .star.on {
    color: var(--star);
  }
  .content {
    padding: 12px 14px 24px;
  }
  h1 {
    font-size: 18px;
    line-height: 1.4;
    margin: 0 0 6px;
    overflow-wrap: anywhere;
  }
  h1 a {
    color: inherit;
    text-decoration: none;
  }
  h1 a:hover {
    text-decoration: underline;
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    font-size: 12px;
    color: var(--fg-muted);
    margin: 0 0 14px;
  }
  .summary {
    white-space: pre-wrap;
  }
  .open-original button {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
</style>
