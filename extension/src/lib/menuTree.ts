// Pure helpers for the left menu tree: reordering folders and moving
// subscriptions. They return new objects and never mutate the input.

import type { Menu, MenuFolder, MenuSubscription } from '../api/types';

export type DropPosition = 'before' | 'after';
/** Folder id, or null for unfiled ("未分類"). */
export type FolderRef = string | null;

export function reorderIds(ids: readonly string[], draggedId: string, targetId: string, position: DropPosition): string[] {
  if (draggedId === targetId || !ids.includes(draggedId) || !ids.includes(targetId)) return [...ids];
  const rest = ids.filter((id) => id !== draggedId);
  const idx = rest.indexOf(targetId);
  rest.splice(position === 'before' ? idx : idx + 1, 0, draggedId);
  return rest;
}

export function moveIdBy(ids: readonly string[], id: string, delta: number): string[] {
  const from = ids.indexOf(id);
  if (from < 0) return [...ids];
  const to = Math.max(0, Math.min(ids.length - 1, from + delta));
  const out = [...ids];
  out.splice(from, 1);
  out.splice(to, 0, id);
  return out;
}

function sameOrder(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((v, i) => v === b[i]);
}

export function applyFolderOrder(menu: Menu, folderIds: readonly string[]): Menu {
  const byId = new Map(menu.folders.map((f) => [f.id, f]));
  const folders = folderIds.map((id) => byId.get(id)).filter((f): f is MenuFolder => f !== undefined);
  return { ...menu, folders: folders.map((f, i) => ({ ...f, sort_order: i })) };
}

/** Returns the new folder order, or null when nothing changes. */
export function planFolderReorder(menu: Menu, draggedId: string, targetId: string, position: DropPosition): string[] | null {
  const ids = menu.folders.map((f) => f.id);
  const next = reorderIds(ids, draggedId, targetId, position);
  return sameOrder(ids, next) ? null : next;
}

export function planFolderMoveBy(menu: Menu, folderId: string, delta: number): string[] | null {
  const ids = menu.folders.map((f) => f.id);
  const next = moveIdBy(ids, folderId, delta);
  return sameOrder(ids, next) ? null : next;
}

export function subscriptionsOf(menu: Menu, folder: FolderRef): MenuSubscription[] {
  if (folder === null) return menu.unfiled.subscriptions;
  return menu.folders.find((f) => f.id === folder)?.subscriptions ?? [];
}

export function findSubscription(menu: Menu, subId: string): { folder: FolderRef; sub: MenuSubscription; index: number } | null {
  const u = menu.unfiled.subscriptions.findIndex((s) => s.id === subId);
  const unfiledSub = menu.unfiled.subscriptions[u];
  if (unfiledSub) return { folder: null, sub: unfiledSub, index: u };
  for (const f of menu.folders) {
    const i = f.subscriptions.findIndex((s) => s.id === subId);
    const sub = f.subscriptions[i];
    if (sub) return { folder: f.id, sub, index: i };
  }
  return null;
}

export interface SubscriptionMovePlan {
  subscriptionId: string;
  menu: Menu;
  /** Set when the subscription changes folder: value for PATCH folder_id ("" = unfiled). */
  patchFolderId: string | null;
  /** New full order of the destination folder for PUT .../subscriptions/order. */
  order: { folder: FolderRef; subscriptionIds: string[] };
}

/**
 * Moves a subscription into `target` before `beforeSubId` (null = append).
 * Returns null when the move is a no-op or the ids are unknown.
 */
export function planSubscriptionMove(
  menu: Menu,
  subId: string,
  target: FolderRef,
  beforeSubId: string | null,
): SubscriptionMovePlan | null {
  const found = findSubscription(menu, subId);
  if (!found) return null;
  if (target !== null && !menu.folders.some((f) => f.id === target)) return null;
  if (beforeSubId === subId) return null;

  const sourceList = subscriptionsOf(menu, found.folder);
  const targetListBefore = subscriptionsOf(menu, target);
  const without = (list: MenuSubscription[]) => list.filter((s) => s.id !== subId);
  const destination = found.folder === target ? without(sourceList) : [...targetListBefore];
  let idx = beforeSubId === null ? destination.length : destination.findIndex((s) => s.id === beforeSubId);
  if (idx < 0) idx = destination.length;
  destination.splice(idx, 0, found.sub);

  const changedFolder = found.folder !== target;
  if (!changedFolder && sameOrder(sourceList.map((s) => s.id), destination.map((s) => s.id))) return null;

  const unread = found.sub.unread_count;
  const listFor = (ref: FolderRef, current: MenuSubscription[]): MenuSubscription[] => {
    if (ref === target) return destination;
    if (ref === found.folder) return without(current);
    return current;
  };
  const countDelta = (ref: FolderRef): number => {
    if (!changedFolder) return 0;
    if (ref === target) return unread;
    if (ref === found.folder) return -unread;
    return 0;
  };

  const next: Menu = {
    ...menu,
    folders: menu.folders.map((f) => ({
      ...f,
      subscriptions: listFor(f.id, f.subscriptions),
      unread_count: f.unread_count + countDelta(f.id),
    })),
    unfiled: {
      subscriptions: listFor(null, menu.unfiled.subscriptions),
      unread_count: menu.unfiled.unread_count + countDelta(null),
    },
  };

  return {
    subscriptionId: subId,
    menu: next,
    patchFolderId: changedFolder ? (target ?? '') : null,
    order: { folder: target, subscriptionIds: destination.map((s) => s.id) },
  };
}

/** Moves a subscription up / down within its folder (keyboard alternative to drag & drop). */
export function planSubscriptionMoveBy(menu: Menu, subId: string, delta: number): SubscriptionMovePlan | null {
  const found = findSubscription(menu, subId);
  if (!found) return null;
  const ids = subscriptionsOf(menu, found.folder).map((s) => s.id);
  const next = moveIdBy(ids, subId, delta);
  if (sameOrder(ids, next)) return null;
  const pos = next.indexOf(subId);
  const before = next[pos + 1] ?? null;
  return planSubscriptionMove(menu, subId, found.folder, before);
}
