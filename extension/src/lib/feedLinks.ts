// Feed detection on the current page (design 6.2 / 6.3).

export interface RawFeedLink {
  href: string;
  type: string;
  title: string;
}

export interface FeedLink {
  url: string;
  type: 'rss' | 'atom' | 'json';
  title: string;
}

/**
 * Collects <link rel="alternate"> feed links from a document. This function is
 * injected with chrome.scripting.executeScript, so it must be self-contained:
 * no references to imports or module-level bindings.
 */
export function collectFeedLinks(doc: Document = document): RawFeedLink[] {
  const accepted = ['application/rss+xml', 'application/atom+xml', 'application/feed+json'];
  const out: RawFeedLink[] = [];
  const links = doc.querySelectorAll('link[rel][href][type]');
  for (const el of Array.from(links)) {
    const rel = (el.getAttribute('rel') ?? '').toLowerCase().split(/\s+/);
    if (!rel.includes('alternate')) continue;
    const type = (el.getAttribute('type') ?? '').toLowerCase().split(';')[0]?.trim() ?? '';
    if (!accepted.includes(type)) continue;
    // `href` property resolves relative URLs against the document base URL.
    const href = (el as HTMLLinkElement).href || el.getAttribute('href') || '';
    out.push({ href, type, title: (el.getAttribute('title') ?? '').trim() });
  }
  return out;
}

const TYPE_LABEL: Record<string, FeedLink['type']> = {
  'application/rss+xml': 'rss',
  'application/atom+xml': 'atom',
  'application/feed+json': 'json',
};

/** Resolves, filters (http/https only) and de-duplicates raw links. */
export function normalizeFeedLinks(raw: readonly RawFeedLink[], pageUrl: string): FeedLink[] {
  const seen = new Set<string>();
  const out: FeedLink[] = [];
  for (const r of raw) {
    const kind = TYPE_LABEL[r.type.toLowerCase()];
    if (!kind) continue;
    let url: URL;
    try {
      url = new URL(r.href, pageUrl);
    } catch {
      continue;
    }
    if (url.protocol !== 'https:' && url.protocol !== 'http:') continue;
    url.hash = '';
    const key = url.toString();
    if (seen.has(key)) continue;
    seen.add(key);
    out.push({ url: key, type: kind, title: r.title });
  }
  return out;
}

/** Whether feed detection can run on a tab URL (normal web pages only). */
export function isScriptableUrl(url: string | undefined): boolean {
  if (!url) return false;
  try {
    const u = new URL(url);
    if (u.protocol !== 'https:' && u.protocol !== 'http:') return false;
    // The Chrome Web Store cannot be scripted by extensions.
    return u.hostname !== 'chromewebstore.google.com' && !(u.hostname === 'chrome.google.com' && u.pathname.startsWith('/webstore'));
  } catch {
    return false;
  }
}
