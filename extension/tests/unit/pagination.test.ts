import { describe, expect, it } from 'vitest';
import { CursorPager, type CursorPage } from '../../src/lib/pagination';

type Item = { id: number };

function pages(...ps: CursorPage<Item>[]) {
  const cursors: (string | null)[] = [];
  let i = 0;
  const fetcher = (cursor: string | null) => {
    cursors.push(cursor);
    const p = ps[i++];
    return p ? Promise.resolve(p) : Promise.reject(new Error('no more pages'));
  };
  return { fetcher, cursors };
}

describe('CursorPager', () => {
  it('follows next_cursor until it is null', async () => {
    const { fetcher, cursors } = pages(
      { items: [{ id: 3 }, { id: 2 }], next_cursor: 'c1' },
      { items: [{ id: 1 }], next_cursor: null },
    );
    const pager = new CursorPager<Item>(fetcher, (i) => i.id);
    await pager.loadMore();
    expect(pager.snapshot()).toMatchObject({ done: false, loading: false });
    await pager.loadMore();
    await pager.loadMore(); // no-op once done
    expect(cursors).toEqual([null, 'c1']);
    expect(pager.snapshot().items.map((i) => i.id)).toEqual([3, 2, 1]);
    expect(pager.snapshot().done).toBe(true);
  });

  it('shares one request between concurrent loadMore calls', async () => {
    const { fetcher, cursors } = pages({ items: [{ id: 1 }], next_cursor: 'c1' }, { items: [], next_cursor: null });
    const pager = new CursorPager<Item>(fetcher, (i) => i.id);
    await Promise.all([pager.loadMore(), pager.loadMore(), pager.loadMore()]);
    expect(cursors).toEqual([null]);
  });

  it('de-duplicates items that appear on two pages', async () => {
    const { fetcher } = pages({ items: [{ id: 2 }, { id: 1 }], next_cursor: 'c' }, { items: [{ id: 1 }, { id: 0 }], next_cursor: null });
    const pager = new CursorPager<Item>(fetcher, (i) => i.id);
    await pager.loadMore();
    await pager.loadMore();
    expect(pager.snapshot().items.map((i) => i.id)).toEqual([2, 1, 0]);
  });

  it('stops on an empty page even if a cursor is returned', async () => {
    const { fetcher } = pages({ items: [], next_cursor: 'weird' });
    const pager = new CursorPager<Item>(fetcher, (i) => i.id);
    await pager.loadMore();
    expect(pager.snapshot().done).toBe(true);
  });

  it('records errors and allows retrying', async () => {
    let fail = true;
    const pager = new CursorPager<Item>(
      () => (fail ? Promise.reject(new Error('offline')) : Promise.resolve({ items: [{ id: 1 }], next_cursor: null })),
      (i) => i.id,
    );
    await pager.loadMore();
    expect((pager.snapshot().error as Error).message).toBe('offline');
    fail = false;
    await pager.loadMore();
    expect(pager.snapshot().error).toBeNull();
    expect(pager.snapshot().items).toHaveLength(1);
  });

  it('drops a page that arrives after reset', async () => {
    let resolveOld!: (p: CursorPage<Item>) => void;
    const pager = new CursorPager<Item>(() => new Promise((r) => (resolveOld = r)), (i) => i.id);
    const old = pager.loadMore();
    pager.reset(() => Promise.resolve({ items: [{ id: 9 }], next_cursor: null }));
    const fresh = pager.loadMore();
    resolveOld({ items: [{ id: 1 }], next_cursor: 'x' });
    await Promise.all([old, fresh]);
    expect(pager.snapshot().items.map((i) => i.id)).toEqual([9]);
    expect(pager.snapshot().done).toBe(true);
  });

  it('notifies subscribers and applies local updates', async () => {
    const pager = new CursorPager<{ id: number; read: boolean }>(
      () => Promise.resolve({ items: [{ id: 1, read: false }], next_cursor: null }),
      (i) => i.id,
    );
    const seen: number[] = [];
    pager.subscribe((s) => seen.push(s.items.length));
    await pager.loadMore();
    pager.update((i) => ({ ...i, read: true }));
    expect(pager.snapshot().items[0]!.read).toBe(true);
    expect(seen.length).toBeGreaterThanOrEqual(3);
  });
});
