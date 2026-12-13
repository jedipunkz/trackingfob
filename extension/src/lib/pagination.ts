// Cursor pagination helper for GET /entries style endpoints.

export interface CursorPage<T> {
  items: T[];
  next_cursor: string | null;
}

export type PageFetcher<T> = (cursor: string | null) => Promise<CursorPage<T>>;

export interface PagerSnapshot<T> {
  items: T[];
  loading: boolean;
  done: boolean;
  error: unknown;
}

export class CursorPager<T> {
  private items: T[] = [];
  private cursor: string | null = null;
  private done = false;
  private loading = false;
  private error: unknown = null;
  private generation = 0;
  private inflight: Promise<void> | null = null;
  private readonly listeners = new Set<(s: PagerSnapshot<T>) => void>();
  private fetcher: PageFetcher<T>;
  private readonly keyOf: (item: T) => unknown;

  constructor(fetcher: PageFetcher<T>, keyOf: (item: T) => unknown = (i) => i) {
    this.fetcher = fetcher;
    this.keyOf = keyOf;
  }

  snapshot(): PagerSnapshot<T> {
    return { items: this.items, loading: this.loading, done: this.done, error: this.error };
  }

  subscribe(fn: (s: PagerSnapshot<T>) => void): () => void {
    this.listeners.add(fn);
    fn(this.snapshot());
    return () => this.listeners.delete(fn);
  }

  private emit(): void {
    const s = this.snapshot();
    for (const fn of this.listeners) fn(s);
  }

  /** Loads the next page. Concurrent calls share the same request. */
  loadMore(): Promise<void> {
    if (this.done) return Promise.resolve();
    if (this.inflight) return this.inflight;
    const gen = this.generation;
    this.loading = true;
    this.error = null;
    this.emit();
    this.inflight = (async () => {
      try {
        const page = await this.fetcher(this.cursor);
        if (gen !== this.generation) return; // reset while loading: drop stale page
        const seen = new Set(this.items.map(this.keyOf));
        const fresh = page.items.filter((i) => !seen.has(this.keyOf(i)));
        this.items = [...this.items, ...fresh];
        this.cursor = page.next_cursor;
        // A missing cursor or an empty page ends pagination (guards against loops).
        this.done = page.next_cursor === null || page.items.length === 0;
      } catch (e) {
        if (gen !== this.generation) return;
        this.error = e;
      } finally {
        if (gen === this.generation) {
          this.loading = false;
          this.inflight = null;
          this.emit();
        }
      }
    })();
    return this.inflight;
  }

  /** Clears all pages, optionally switching to another fetcher. */
  reset(fetcher?: PageFetcher<T>): void {
    if (fetcher) this.fetcher = fetcher;
    this.generation++;
    this.items = [];
    this.cursor = null;
    this.done = false;
    this.loading = false;
    this.error = null;
    this.inflight = null;
    this.emit();
  }

  /** Applies a local change to loaded items (e.g. read / starred flags). */
  update(fn: (item: T) => T): void {
    this.items = this.items.map(fn);
    this.emit();
  }
}
