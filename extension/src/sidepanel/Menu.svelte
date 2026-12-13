<script lang="ts">
  import { onMount } from 'svelte';
  import { describeError } from '../api/errors';
  import type { Menu, MenuSubscription } from '../api/types';
  import Icon from '../components/Icon.svelte';
  import { formatCount } from '../lib/badge';
  import {
    applyFolderOrder,
    planFolderMoveBy,
    planFolderReorder,
    planSubscriptionMove,
    planSubscriptionMoveBy,
    subscriptionsOf,
    type DropPosition,
    type FolderRef,
    type SubscriptionMovePlan,
  } from '../lib/menuTree';
  import { api } from '../lib/rpc';
  import { STORAGE_KEYS } from '../lib/storageKeys';
  import type { View } from '../lib/views';

  interface Props {
    menu: Menu | null;
    selectedKey: string;
    compact: boolean;
    collapsible: boolean;
    isAdmin: boolean;
    onSelect: (view: View) => void;
    onOpenSettings: (section?: string) => void;
    onMenuChange: (menu: Menu) => void;
    onReload: () => Promise<void> | void;
    onToggleCollapse?: () => void;
    /** Set in overlay mode: shows a close button. */
    onClose?: () => void;
  }

  let {
    menu,
    selectedKey,
    compact,
    collapsible,
    isAdmin,
    onSelect,
    onOpenSettings,
    onMenuChange,
    onReload,
    onToggleCollapse,
    onClose,
  }: Props = $props();

  let expanded = $state<string[]>([]);
  let editMode = $state(false);
  let error = $state('');
  let busy = $state(false);
  let newFolderName = $state('');
  let editingKey = $state<string | null>(null);
  let editingValue = $state('');
  let confirmKey = $state<string | null>(null);

  type DragItem = { kind: 'folder'; id: string } | { kind: 'sub'; id: string };
  let drag = $state<DragItem | null>(null);
  let dropHint = $state<{ key: string; position: DropPosition | 'inside' } | null>(null);

  onMount(() => {
    void chrome.storage.local.get([STORAGE_KEYS.menuExpanded]).then((v) => {
      const stored = v[STORAGE_KEYS.menuExpanded];
      if (Array.isArray(stored)) expanded = stored.filter((x): x is string => typeof x === 'string');
    });
  });

  function folderKey(ref: FolderRef): string {
    return ref === null ? 'unfiled' : `folder:${ref}`;
  }

  function isExpanded(ref: FolderRef): boolean {
    return expanded.includes(folderKey(ref));
  }

  function toggleExpanded(ref: FolderRef): void {
    const key = folderKey(ref);
    expanded = expanded.includes(key) ? expanded.filter((k) => k !== key) : [...expanded, key];
    void chrome.storage.local.set({ [STORAGE_KEYS.menuExpanded]: expanded });
  }

  async function run(action: () => Promise<unknown>): Promise<void> {
    busy = true;
    error = '';
    try {
      await action();
    } catch (e) {
      error = describeError(e);
      await onReload();
    } finally {
      busy = false;
    }
  }

  // ---- folder operations ----

  async function createFolder(e: SubmitEvent): Promise<void> {
    e.preventDefault();
    const name = newFolderName.trim();
    if (!name) return;
    await run(async () => {
      await api.createFolder(name);
      newFolderName = '';
      await onReload();
    });
  }

  function startEdit(key: string, value: string): void {
    editingKey = key;
    editingValue = value;
    confirmKey = null;
  }

  async function commitEdit(): Promise<void> {
    const key = editingKey;
    const value = editingValue.trim();
    editingKey = null;
    if (!key) return;
    if (key.startsWith('folder:')) {
      if (!value) return;
      await run(async () => {
        await api.renameFolder(key.slice('folder:'.length), value);
        await onReload();
      });
    } else if (key.startsWith('sub:')) {
      // An empty title clears the override and falls back to the feed title.
      await run(async () => {
        await api.updateSubscription(key.slice('sub:'.length), { title_override: value });
        await onReload();
      });
    }
  }

  function editKeydown(e: KeyboardEvent): void {
    if (e.key === 'Enter') {
      e.preventDefault();
      void commitEdit();
    } else if (e.key === 'Escape') {
      e.preventDefault();
      editingKey = null;
    }
  }

  async function deleteFolder(id: string): Promise<void> {
    confirmKey = null;
    await run(async () => {
      await api.deleteFolder(id);
      await onReload();
    });
  }

  async function unsubscribe(id: string): Promise<void> {
    confirmKey = null;
    await run(async () => {
      await api.unsubscribe(id);
      await onReload();
    });
  }

  async function applyFolderOrderChange(order: string[] | null): Promise<void> {
    if (!order || !menu) return;
    onMenuChange(applyFolderOrder(menu, order));
    await run(() => api.reorderFolders(order));
  }

  async function applySubscriptionPlan(plan: SubscriptionMovePlan | null): Promise<void> {
    if (!plan) return;
    onMenuChange(plan.menu);
    await run(async () => {
      if (plan.patchFolderId !== null) {
        await api.updateSubscription(plan.subscriptionId, { folder_id: plan.patchFolderId });
      }
      await api.reorderSubscriptions(plan.order.folder, plan.order.subscriptionIds);
    });
    if (plan.patchFolderId !== null) await onReload();
  }

  function moveSubscription(subId: string, target: FolderRef, before: string | null): Promise<void> {
    if (!menu) return Promise.resolve();
    return applySubscriptionPlan(planSubscriptionMove(menu, subId, target, before));
  }

  function moveSubscriptionBy(subId: string, delta: number): Promise<void> {
    if (!menu) return Promise.resolve();
    return applySubscriptionPlan(planSubscriptionMoveBy(menu, subId, delta));
  }

  function onMoveSelect(subId: string, e: Event): void {
    const value = (e.currentTarget as HTMLSelectElement).value;
    void moveSubscription(subId, value === '' ? null : value, null);
  }

  // ---- drag & drop (edit mode only) ----

  function dragStart(e: DragEvent, item: DragItem): void {
    if (!editMode) {
      e.preventDefault();
      return;
    }
    drag = item;
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = 'move';
      e.dataTransfer.setData('text/plain', item.id);
    }
  }

  function dragEnd(): void {
    drag = null;
    dropHint = null;
  }

  function verticalPosition(e: DragEvent): DropPosition {
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
    return e.clientY < rect.top + rect.height / 2 ? 'before' : 'after';
  }

  function folderDragOver(e: DragEvent, ref: FolderRef): void {
    if (!editMode || !drag) return;
    if (drag.kind === 'folder') {
      if (ref === null || ref === drag.id) return;
      e.preventDefault();
      dropHint = { key: folderKey(ref), position: verticalPosition(e) };
    } else {
      e.preventDefault();
      dropHint = { key: folderKey(ref), position: 'inside' };
    }
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
  }

  function folderDrop(e: DragEvent, ref: FolderRef): void {
    if (!editMode || !drag || !menu) return;
    e.preventDefault();
    const item = drag;
    const hint = dropHint;
    dragEnd();
    if (item.kind === 'folder') {
      if (ref === null || !hint || hint.position === 'inside') return;
      void applyFolderOrderChange(planFolderReorder(menu, item.id, ref, hint.position));
    } else {
      void moveSubscription(item.id, ref, null);
    }
  }

  function subDragOver(e: DragEvent, sub: MenuSubscription): void {
    if (!editMode || !drag || drag.kind !== 'sub' || drag.id === sub.id) return;
    e.preventDefault();
    e.stopPropagation();
    dropHint = { key: `sub:${sub.id}`, position: verticalPosition(e) };
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
  }

  function subDrop(e: DragEvent, ref: FolderRef, list: MenuSubscription[], index: number): void {
    if (!editMode || !drag || drag.kind !== 'sub') return;
    e.preventDefault();
    e.stopPropagation();
    const item = drag;
    const position = dropHint?.position ?? 'before';
    dragEnd();
    const target = list[index];
    if (!target) return;
    let before: string | null = target.id;
    if (position === 'after') {
      // Insert after the target: before the next item other than the dragged one.
      const rest = list.slice(index + 1).filter((s) => s.id !== item.id);
      before = rest[0]?.id ?? null;
    }
    void moveSubscription(item.id, ref, before);
  }

  function hintClass(key: string): string {
    if (!dropHint || dropHint.key !== key) return '';
    return `drop-${dropHint.position}`;
  }

  const folderOptions = $derived(menu ? menu.folders.map((f) => ({ id: f.id, name: f.name })) : []);
</script>

{#snippet countBadge(n: number)}
  {#if n > 0}<span class="count">{formatCount(n)}</span>{/if}
{/snippet}

{#snippet subscriptionRow(sub: MenuSubscription, ref: FolderRef, list: MenuSubscription[], index: number)}
  {@const key = `sub:${sub.id}`}
  <li
    class="sub {hintClass(key)}"
    draggable={editMode}
    ondragstart={(e) => dragStart(e, { kind: 'sub', id: sub.id })}
    ondragend={dragEnd}
    ondragover={(e) => subDragOver(e, sub)}
    ondragleave={() => (dropHint = null)}
    ondrop={(e) => subDrop(e, ref, list, index)}
  >
    {#if editMode}
      <div class="edit-row">
        <span class="grip" title="ドラッグで並べ替え・移動"><Icon name="grip" size={14} /></span>
        {#if editingKey === key}
          <!-- svelte-ignore a11y_autofocus -->
          <input
            type="text"
            bind:value={editingValue}
            onkeydown={editKeydown}
            onblur={commitEdit}
            aria-label="購読の表示名 (空欄でフィードのタイトル)"
            autofocus
          />
        {:else}
          <span class="label" title={sub.title}>{sub.title}</span>
        {/if}
      </div>
      <div class="edit-actions">
        <button class="icon" title="上へ" aria-label="{sub.title} を上へ" onclick={() => moveSubscriptionBy(sub.id, -1)} disabled={busy || index === 0}
          ><Icon name="up" size={14} /></button
        >
        <button
          class="icon"
          title="下へ"
          aria-label="{sub.title} を下へ"
          onclick={() => moveSubscriptionBy(sub.id, 1)}
          disabled={busy || index === list.length - 1}><Icon name="down" size={14} /></button
        >
        <button class="icon" title="名前を変更" aria-label="{sub.title} の名前を変更" onclick={() => startEdit(key, sub.title)}
          ><Icon name="edit" size={14} /></button
        >
        <select aria-label="{sub.title} をフォルダへ移動" value={ref ?? ''} onchange={(e) => onMoveSelect(sub.id, e)} disabled={busy}>
          <option value="">未分類</option>
          {#each folderOptions as f (f.id)}
            <option value={f.id}>{f.name}</option>
          {/each}
        </select>
        {#if confirmKey === key}
          <button class="danger" onclick={() => unsubscribe(sub.id)} disabled={busy}>解除する</button>
          <button onclick={() => (confirmKey = null)}>やめる</button>
        {:else}
          <button class="icon danger" title="購読解除" aria-label="{sub.title} の購読を解除" onclick={() => (confirmKey = key)}
            ><Icon name="trash" size={14} /></button
          >
        {/if}
      </div>
    {:else}
      <button
        class="item sub-item"
        class:selected={selectedKey === key}
        aria-current={selectedKey === key ? 'page' : undefined}
        onclick={() => onSelect({ kind: 'entries', source: { kind: 'subscription', id: sub.id, feedId: sub.feed_id, title: sub.title } })}
      >
        {#if sub.has_error}<span class="warn" title="取得エラー"><Icon name="warning" size={14} label="取得エラー" /></span>{/if}
        <span class="label" title={sub.title}>{sub.title}</span>
        {@render countBadge(sub.unread_count)}
      </button>
    {/if}
  </li>
{/snippet}

<nav class="menu" class:compact aria-label="メニュー">
  <div class="scroll">
    <ul class="top">
      <li>
        <button
          class="item"
          class:selected={selectedKey === 'all'}
          aria-current={selectedKey === 'all' ? 'page' : undefined}
          title="すべて"
          onclick={() => onSelect({ kind: 'entries', source: { kind: 'all' } })}
        >
          <Icon name="all" />
          {#if !compact}<span class="label">すべて</span>{/if}
          {@render countBadge(menu?.all_unread ?? 0)}
        </button>
      </li>
      <li>
        <button
          class="item"
          class:selected={selectedKey === 'starred'}
          aria-current={selectedKey === 'starred' ? 'page' : undefined}
          title="スター"
          onclick={() => onSelect({ kind: 'entries', source: { kind: 'starred' } })}
        >
          <Icon name="star" />
          {#if !compact}<span class="label">スター</span>{/if}
          {@render countBadge(menu?.starred_count ?? 0)}
        </button>
      </li>
      <li>
        <button
          class="item"
          class:selected={selectedKey === 'recommendations'}
          aria-current={selectedKey === 'recommendations' ? 'page' : undefined}
          title="おすすめ"
          onclick={() => onSelect({ kind: 'recommendations' })}
        >
          <Icon name="sparkle" />
          {#if !compact}<span class="label">おすすめ</span>{/if}
          {#if (menu?.recommendations_new ?? 0) > 0}
            <span class="badge" aria-label="新着候補 {menu?.recommendations_new} 件">{formatCount(menu?.recommendations_new ?? 0)}</span>
          {/if}
        </button>
      </li>
    </ul>

    {#if menu}
      <ul class="folders">
        {#each menu.folders as folder, fi (folder.id)}
          {@const key = `folder:${folder.id}`}
          {@const open = isExpanded(folder.id) || editMode}
          <li
            class="folder {hintClass(key)}"
            draggable={editMode}
            ondragstart={(e) => dragStart(e, { kind: 'folder', id: folder.id })}
            ondragend={dragEnd}
            ondragover={(e) => folderDragOver(e, folder.id)}
            ondragleave={() => (dropHint = null)}
            ondrop={(e) => folderDrop(e, folder.id)}
          >
            {#if compact}
              <button
                class="item"
                class:selected={selectedKey === key}
                title={folder.name}
                aria-label="{folder.name} (未読 {folder.unread_count})"
                onclick={() => onSelect({ kind: 'entries', source: { kind: 'folder', id: folder.id, name: folder.name } })}
              >
                <Icon name="folder" />
                {@render countBadge(folder.unread_count)}
              </button>
            {:else if editMode}
              <div class="edit-row folder-edit">
                <span class="grip" title="ドラッグで並べ替え"><Icon name="grip" size={14} /></span>
                <Icon name="folder" size={16} />
                {#if editingKey === key}
                  <!-- svelte-ignore a11y_autofocus -->
                  <input type="text" bind:value={editingValue} onkeydown={editKeydown} onblur={commitEdit} aria-label="フォルダ名" autofocus />
                {:else}
                  <span class="label">{folder.name}</span>
                {/if}
              </div>
              <div class="edit-actions">
                <button
                  class="icon"
                  title="上へ"
                  aria-label="{folder.name} を上へ"
                  onclick={() => menu && applyFolderOrderChange(planFolderMoveBy(menu, folder.id, -1))}
                  disabled={busy || fi === 0}><Icon name="up" size={14} /></button
                >
                <button
                  class="icon"
                  title="下へ"
                  aria-label="{folder.name} を下へ"
                  onclick={() => menu && applyFolderOrderChange(planFolderMoveBy(menu, folder.id, 1))}
                  disabled={busy || fi === menu.folders.length - 1}><Icon name="down" size={14} /></button
                >
                <button class="icon" title="名前を変更" aria-label="{folder.name} の名前を変更" onclick={() => startEdit(key, folder.name)}
                  ><Icon name="edit" size={14} /></button
                >
                {#if confirmKey === key}
                  <button class="danger" onclick={() => deleteFolder(folder.id)} disabled={busy}>削除する</button>
                  <button onclick={() => (confirmKey = null)}>やめる</button>
                {:else}
                  <button
                    class="icon danger"
                    title="フォルダを削除 (中の購読は未分類へ)"
                    aria-label="{folder.name} を削除"
                    onclick={() => (confirmKey = key)}><Icon name="trash" size={14} /></button
                  >
                {/if}
              </div>
            {:else}
              <div class="folder-row" class:selected={selectedKey === key}>
                <button
                  class="icon toggle"
                  aria-expanded={open}
                  aria-label="{folder.name} を{open ? '閉じる' : '開く'}"
                  onclick={() => toggleExpanded(folder.id)}
                >
                  <Icon name={open ? 'chevronDown' : 'chevronRight'} size={14} />
                </button>
                <button
                  class="item folder-item"
                  aria-current={selectedKey === key ? 'page' : undefined}
                  onclick={() => onSelect({ kind: 'entries', source: { kind: 'folder', id: folder.id, name: folder.name } })}
                >
                  <Icon name={open ? 'folderOpen' : 'folder'} size={16} />
                  <span class="label">{folder.name}</span>
                  {@render countBadge(folder.unread_count)}
                </button>
              </div>
            {/if}
            {#if !compact && open}
              <ul class="subs">
                {#each folder.subscriptions as sub, si (sub.id)}
                  {@render subscriptionRow(sub, folder.id, folder.subscriptions, si)}
                {/each}
                {#if editMode && folder.subscriptions.length === 0}
                  <li class="muted empty">購読をここへドラッグ</li>
                {/if}
              </ul>
            {/if}
          </li>
        {/each}

        {#if menu.unfiled.subscriptions.length > 0 || editMode || compact}
          {@const unfiledOpen = isExpanded(null) || editMode}
          {@const unfiled = subscriptionsOf(menu, null)}
          <li class="folder {hintClass('unfiled')}" ondragover={(e) => folderDragOver(e, null)} ondragleave={() => (dropHint = null)} ondrop={(e) => folderDrop(e, null)}>
            {#if compact}
              <button
                class="item"
                class:selected={selectedKey === 'unfiled'}
                title="未分類"
                aria-label="未分類 (未読 {menu.unfiled.unread_count})"
                onclick={() => onSelect({ kind: 'entries', source: { kind: 'unfiled' } })}
              >
                <Icon name="inbox" />
                {@render countBadge(menu.unfiled.unread_count)}
              </button>
            {:else}
              <div class="folder-row" class:selected={selectedKey === 'unfiled'}>
                <button
                  class="icon toggle"
                  aria-expanded={unfiledOpen}
                  aria-label="未分類を{unfiledOpen ? '閉じる' : '開く'}"
                  onclick={() => toggleExpanded(null)}
                  disabled={editMode}
                >
                  <Icon name={unfiledOpen ? 'chevronDown' : 'chevronRight'} size={14} />
                </button>
                <button
                  class="item folder-item"
                  aria-current={selectedKey === 'unfiled' ? 'page' : undefined}
                  onclick={() => onSelect({ kind: 'entries', source: { kind: 'unfiled' } })}
                  disabled={editMode}
                >
                  <Icon name="inbox" size={16} />
                  <span class="label">未分類</span>
                  {@render countBadge(menu.unfiled.unread_count)}
                </button>
              </div>
              {#if unfiledOpen}
                <ul class="subs">
                  {#each unfiled as sub, si (sub.id)}
                    {@render subscriptionRow(sub, null, unfiled, si)}
                  {/each}
                  {#if editMode && unfiled.length === 0}
                    <li class="muted empty">購読をここへドラッグ</li>
                  {/if}
                </ul>
              {/if}
            {/if}
          </li>
        {/if}
      </ul>

      {#if editMode && !compact}
        <form class="new-folder" onsubmit={createFolder}>
          <input type="text" bind:value={newFolderName} placeholder="新しいフォルダ名" aria-label="新しいフォルダ名" maxlength="100" />
          <button type="submit" disabled={busy || !newFolderName.trim()}>作成</button>
        </form>
      {/if}
    {:else}
      <p class="muted loading">読み込み中…</p>
    {/if}

    <hr />

    <ul class="bottom">
      <li>
        <button
          class="item"
          class:selected={selectedKey === 'add'}
          aria-current={selectedKey === 'add' ? 'page' : undefined}
          title="購読を追加"
          onclick={() => onSelect({ kind: 'add' })}
        >
          <Icon name="plus" />
          {#if !compact}<span class="label">購読を追加</span>{/if}
        </button>
      </li>
      <li>
        <button class="item" title="設定" onclick={() => onOpenSettings()}>
          <Icon name="settings" />
          {#if !compact}<span class="label">設定</span>{/if}
        </button>
      </li>
      {#if isAdmin}
        <li>
          <button class="item" title="招待管理" onclick={() => onOpenSettings('invites')}>
            <Icon name="users" />
            {#if !compact}<span class="label">招待管理</span>{/if}
          </button>
        </li>
      {/if}
    </ul>
  </div>

  {#if error}
    <p class="error menu-error" role="alert">{error}</p>
  {/if}

  <div class="footer">
    {#if !compact}
      <button class:primary={editMode} onclick={() => ((editMode = !editMode), (editingKey = null), (confirmKey = null))} aria-pressed={editMode}>
        {editMode ? '編集を終了' : '編集'}
      </button>
    {/if}
    {#if onClose}
      <button class="icon" title="メニューを閉じる" aria-label="メニューを閉じる" onclick={onClose}><Icon name="close" /></button>
    {/if}
    {#if collapsible}
      <button
        class="icon"
        title={compact ? 'メニューを広げる' : 'メニューを折りたたむ'}
        aria-label={compact ? 'メニューを広げる' : 'メニューを折りたたむ'}
        onclick={() => onToggleCollapse?.()}
      >
        <Icon name={compact ? 'expand' : 'collapse'} />
      </button>
    {/if}
  </div>
</nav>

<style>
  .menu {
    display: flex;
    flex-direction: column;
    height: 100%;
    background: var(--bg-alt);
    border-right: 1px solid var(--border);
    min-width: 0;
  }
  .scroll {
    flex: 1;
    overflow-y: auto;
    padding: 6px 4px;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .subs {
    padding-left: 18px;
  }
  .item {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    border: none;
    background: transparent;
    text-align: left;
    padding: 5px 8px;
    border-radius: var(--radius);
    min-width: 0;
  }
  .item:hover:not(:disabled) {
    background: var(--bg-hover);
  }
  .item.selected,
  .folder-row.selected .folder-item {
    background: var(--bg-selected);
  }
  .compact .item {
    flex-direction: column;
    gap: 0;
    padding: 6px 0;
    align-items: center;
  }
  .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .folder-row {
    display: flex;
    align-items: center;
  }
  .toggle {
    flex: none;
  }
  .sub-item {
    padding-top: 3px;
    padding-bottom: 3px;
  }
  .warn {
    color: var(--danger);
    line-height: 0;
  }
  .edit-row {
    display: flex;
    align-items: center;
    gap: 4px;
    padding: 3px 4px;
    min-width: 0;
  }
  .edit-row input {
    flex: 1;
    min-width: 0;
  }
  .edit-actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px;
    padding: 0 4px 4px 22px;
  }
  .edit-actions select {
    max-width: 110px;
    font-size: 12px;
    padding: 2px 4px;
  }
  .edit-actions button:not(.icon) {
    font-size: 12px;
    padding: 1px 6px;
  }
  .grip {
    cursor: grab;
    color: var(--fg-muted);
    line-height: 0;
  }
  li[draggable='true'] {
    cursor: grab;
  }
  .drop-before {
    box-shadow: inset 0 2px 0 var(--accent);
  }
  .drop-after {
    box-shadow: inset 0 -2px 0 var(--accent);
  }
  .drop-inside {
    outline: 2px dashed var(--accent);
    outline-offset: -2px;
    border-radius: var(--radius);
  }
  .empty {
    font-size: 12px;
    padding: 4px 8px;
  }
  .new-folder {
    display: flex;
    gap: 4px;
    padding: 6px 4px;
  }
  .new-folder input {
    flex: 1;
    min-width: 0;
  }
  hr {
    border: none;
    border-top: 1px solid var(--border);
    margin: 6px 4px;
  }
  .footer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 4px;
    padding: 6px;
    border-top: 1px solid var(--border);
  }
  .compact .footer {
    justify-content: center;
  }
  .menu-error {
    margin: 4px 8px;
    font-size: 12px;
  }
  .loading {
    padding: 8px;
  }
</style>
