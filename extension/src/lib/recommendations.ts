// Display helpers for recommendation candidates (design 4.7.6 / 5.3.2).

import type { Candidate, InterestMode } from '../api/types';

export const PRIVACY_TEXT_EXTERNAL_SEARCH =
  '外部検索を有効にすると、関心ワードが検索語として Algolia (Hacker News)・はてなブックマーク・指定した Mastodon サーバーに送信されます。送信するのは検索語のみで、記事本文・購読 URL・ユーザー情報は送信しません。「除外」にした語は検索語に使いません。';

export const PRIVACY_TEXT_DISCOVERY =
  'おすすめは購読中の記事のリンクとブログロールから候補を探します。外部サービスに送るものはありません (候補サイトへの通常の取得のみ)。';

export function quoteTitles(titles: readonly string[]): string {
  return titles.map((t) => `『${t}』`).join('');
}

/** Human-readable reasons, in a stable order. */
export function candidateReasons(c: Pick<Candidate, 'sources' | 'linked_by'>): string[] {
  const reasons: string[] = [];
  const sources = new Set(c.sources);
  if (c.linked_by.length > 0) {
    reasons.push(`購読中の${quoteTitles(c.linked_by.slice(0, 3).map((l) => l.title))}がリンク`);
  } else if (sources.has('link')) {
    reasons.push('購読中のフィードがリンク');
  }
  if (sources.has('blogroll')) reasons.push('購読中サイトのブログロールに掲載');
  if (sources.has('hn')) reasons.push('Hacker News で話題');
  if (sources.has('mastodon')) reasons.push('Mastodon で話題');
  if (sources.has('hatena')) reasons.push('はてなブックマークで話題');
  return reasons;
}

export const INTEREST_MODE_LABEL: Record<InterestMode, string> = {
  pinned: '固定',
  excluded: '除外',
  auto: '自動',
};

export const INTEREST_MODES: readonly InterestMode[] = ['pinned', 'excluded', 'auto'];
