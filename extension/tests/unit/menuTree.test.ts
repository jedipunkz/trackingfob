import { describe, expect, it } from 'vitest';
import type { Menu, MenuSubscription } from '../../src/api/types';
import {
  applyFolderOrder,
  findSubscription,
  moveIdBy,
  planFolderMoveBy,
  planFolderReorder,
  planSubscriptionMove,
  planSubscriptionMoveBy,
  reorderIds,
} from '../../src/lib/menuTree';

const sub = (id: string, unread = 1): MenuSubscription => ({
  id,
  feed_id: `feed-${id}`,
  title: id,
  site_url: null,
  unread_count: unread,
  has_error: false,
});

function menu(): Menu {
  return {
    all_unread: 10,
    starred_count: 0,
    recommendations_new: 0,
    folders: [
      { id: 'A', name: 'A', sort_order: 0, unread_count: 3, subscriptions: [sub('a1', 1), sub('a2', 2)] },
      { id: 'B', name: 'B', sort_order: 1, unread_count: 4, subscriptions: [sub('b1', 4)] },
      { id: 'C', name: 'C', sort_order: 2, unread_count: 0, subscriptions: [] },
    ],
    unfiled: { unread_count: 3, subscriptions: [sub('u1', 3)] },
  };
}

const ids = (list: { id: string }[]) => list.map((x) => x.id);

describe('reorderIds / moveIdBy', () => {
  it('moves an id before or after a target', () => {
    expect(reorderIds(['a', 'b', 'c', 'd'], 'a', 'c', 'after')).toEqual(['b', 'c', 'a', 'd']);
    expect(reorderIds(['a', 'b', 'c', 'd'], 'd', 'b', 'before')).toEqual(['a', 'd', 'b', 'c']);
    expect(reorderIds(['a', 'b'], 'a', 'a', 'before')).toEqual(['a', 'b']);
    expect(reorderIds(['a', 'b'], 'x', 'a', 'before')).toEqual(['a', 'b']);
  });

  it('moves by delta and clamps at the ends', () => {
    expect(moveIdBy(['a', 'b', 'c'], 'a', 1)).toEqual(['b', 'a', 'c']);
    expect(moveIdBy(['a', 'b', 'c'], 'a', -1)).toEqual(['a', 'b', 'c']);
    expect(moveIdBy(['a', 'b', 'c'], 'c', 5)).toEqual(['a', 'b', 'c']);
  });
});

describe('folder reordering', () => {
  it('plans the full folder order for PUT /folders/order', () => {
    const m = menu();
    expect(planFolderReorder(m, 'C', 'A', 'before')).toEqual(['C', 'A', 'B']);
    expect(planFolderReorder(m, 'A', 'B', 'before')).toBeNull(); // already in place
    expect(planFolderMoveBy(m, 'B', -1)).toEqual(['B', 'A', 'C']);
    expect(planFolderMoveBy(m, 'A', -1)).toBeNull();
  });

  it('applies an order and renumbers sort_order without mutating the input', () => {
    const m = menu();
    const next = applyFolderOrder(m, ['C', 'A', 'B']);
    expect(ids(next.folders)).toEqual(['C', 'A', 'B']);
    expect(next.folders.map((f) => f.sort_order)).toEqual([0, 1, 2]);
    expect(ids(m.folders)).toEqual(['A', 'B', 'C']);
  });
});

describe('planSubscriptionMove', () => {
  it('reorders within a folder without a PATCH', () => {
    const plan = planSubscriptionMove(menu(), 'a2', 'A', 'a1')!;
    expect(plan.patchFolderId).toBeNull();
    expect(plan.order).toEqual({ folder: 'A', subscriptionIds: ['a2', 'a1'] });
    expect(ids(plan.menu.folders[0]!.subscriptions)).toEqual(['a2', 'a1']);
    expect(plan.menu.folders[0]!.unread_count).toBe(3);
  });

  it('moves to another folder: PATCH folder_id, full target order and unread counts', () => {
    const m = menu();
    const plan = planSubscriptionMove(m, 'a2', 'B', 'b1')!;
    expect(plan.subscriptionId).toBe('a2');
    expect(plan.patchFolderId).toBe('B');
    expect(plan.order).toEqual({ folder: 'B', subscriptionIds: ['a2', 'b1'] });
    expect(ids(plan.menu.folders[0]!.subscriptions)).toEqual(['a1']);
    expect(plan.menu.folders[0]!.unread_count).toBe(1);
    expect(plan.menu.folders[1]!.unread_count).toBe(6);
    // Input untouched.
    expect(ids(m.folders[0]!.subscriptions)).toEqual(['a1', 'a2']);
  });

  it('moves to unfiled with folder_id "" and to an empty folder', () => {
    const toUnfiled = planSubscriptionMove(menu(), 'b1', null, null)!;
    expect(toUnfiled.patchFolderId).toBe('');
    expect(toUnfiled.order).toEqual({ folder: null, subscriptionIds: ['u1', 'b1'] });
    expect(toUnfiled.menu.unfiled.unread_count).toBe(7);
    expect(toUnfiled.menu.folders[1]!.unread_count).toBe(0);

    const fromUnfiled = planSubscriptionMove(menu(), 'u1', 'C', null)!;
    expect(fromUnfiled.patchFolderId).toBe('C');
    expect(fromUnfiled.order).toEqual({ folder: 'C', subscriptionIds: ['u1'] });
    expect(fromUnfiled.menu.unfiled.subscriptions).toEqual([]);
  });

  it('returns null for no-ops and unknown ids', () => {
    expect(planSubscriptionMove(menu(), 'a1', 'A', 'a2')).toBeNull();
    expect(planSubscriptionMove(menu(), 'a1', 'A', 'a1')).toBeNull();
    expect(planSubscriptionMove(menu(), 'zz', 'A', null)).toBeNull();
    expect(planSubscriptionMove(menu(), 'a1', 'ZZ', null)).toBeNull();
  });

  it('moves up and down within a folder', () => {
    expect(planSubscriptionMoveBy(menu(), 'a2', -1)!.order.subscriptionIds).toEqual(['a2', 'a1']);
    expect(planSubscriptionMoveBy(menu(), 'a1', 1)!.order.subscriptionIds).toEqual(['a2', 'a1']);
    expect(planSubscriptionMoveBy(menu(), 'a1', -1)).toBeNull();
  });

  it('finds a subscription and its folder', () => {
    expect(findSubscription(menu(), 'u1')).toMatchObject({ folder: null, index: 0 });
    expect(findSubscription(menu(), 'b1')).toMatchObject({ folder: 'B', index: 0 });
    expect(findSubscription(menu(), 'nope')).toBeNull();
  });
});
