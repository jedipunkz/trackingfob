// Side panel navigation targets.

import type { EntriesQuery, EntryStatusFilter, MarkAllReadRequest } from '../api/types';

export type EntrySource =
  | { kind: 'all' }
  | { kind: 'starred' }
  | { kind: 'folder'; id: string; name: string }
  | { kind: 'unfiled' }
  | { kind: 'subscription'; id: string; feedId: string; title: string };

export type View = { kind: 'entries'; source: EntrySource } | { kind: 'recommendations' } | { kind: 'add' };

/** Stable key used to highlight the selected menu item. */
export function viewKey(view: View): string {
  if (view.kind !== 'entries') return view.kind;
  const s = view.source;
  switch (s.kind) {
    case 'all':
    case 'starred':
    case 'unfiled':
      return s.kind;
    case 'folder':
      return `folder:${s.id}`;
    case 'subscription':
      return `sub:${s.id}`;
  }
}

export function sourceTitle(s: EntrySource): string {
  switch (s.kind) {
    case 'all':
      return 'すべて';
    case 'starred':
      return 'スター';
    case 'unfiled':
      return '未分類';
    case 'folder':
      return s.name;
    case 'subscription':
      return s.title;
  }
}

export function entriesQuery(s: EntrySource, filter: EntryStatusFilter): EntriesQuery {
  const status: EntryStatusFilter = s.kind === 'starred' ? 'starred' : filter;
  switch (s.kind) {
    case 'all':
    case 'starred':
      return { status };
    case 'unfiled':
      return { status, folder_id: 'none' };
    case 'folder':
      return { status, folder_id: s.id };
    case 'subscription':
      return { status, feed_id: s.feedId };
  }
}

/** Body for POST /entries/mark-all-read, or null where it does not apply (starred view). */
export function markAllReadBody(s: EntrySource, before: string): MarkAllReadRequest | null {
  switch (s.kind) {
    case 'starred':
      return null;
    case 'all':
      return { before };
    case 'unfiled':
      return { folder_id: 'none', before };
    case 'folder':
      return { folder_id: s.id, before };
    case 'subscription':
      return { feed_id: s.feedId, before };
  }
}
