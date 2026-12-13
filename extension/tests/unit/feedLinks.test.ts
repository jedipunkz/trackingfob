// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest';
import { collectFeedLinks, isScriptableUrl, normalizeFeedLinks } from '../../src/lib/feedLinks';

type HappyWindow = { happyDOM: { setURL(url: string): void } };

function docFrom(html: string, url: string): Document {
  (window as unknown as HappyWindow).happyDOM.setURL(url);
  document.documentElement.innerHTML = html;
  return document;
}

describe('collectFeedLinks', () => {
  it('extracts RSS, Atom and JSON Feed alternate links only', () => {
    const doc = docFrom(
      `<head>
        <link rel="alternate" type="application/rss+xml" title="RSS" href="/feed.xml">
        <link rel="alternate" type="application/atom+xml" title=" Atom " href="https://example.com/atom.xml">
        <link rel="alternate" type="application/feed+json" href="feed.json">
        <link rel="alternate" type="text/html" hreflang="en" href="/en/">
        <link rel="icon" type="image/png" href="/favicon.png">
        <link rel="alternate home" type="APPLICATION/RSS+XML; charset=utf-8" href="/other.rss">
        <link rel="preload" type="application/rss+xml" href="/not-alternate.xml">
      </head><body></body>`,
      'https://example.com/blog/post',
    );
    const links = collectFeedLinks(doc);
    expect(links.map((l) => [l.type, l.href, l.title])).toEqual([
      ['application/rss+xml', 'https://example.com/feed.xml', 'RSS'],
      ['application/atom+xml', 'https://example.com/atom.xml', 'Atom'],
      ['application/feed+json', 'https://example.com/blog/feed.json', ''],
      ['application/rss+xml', 'https://example.com/other.rss', ''],
    ]);
  });

  it('returns an empty list when there are no feeds', () => {
    expect(collectFeedLinks(docFrom('<head><title>x</title></head>', 'https://example.com/'))).toEqual([]);
  });

  it('is self-contained so it can be injected with executeScript', () => {
    // A serialized function cannot reference module-scope bindings.
    const src = collectFeedLinks.toString();
    expect(src).not.toMatch(/TYPE_LABEL|normalizeFeedLinks|import/);
  });
});

describe('normalizeFeedLinks', () => {
  it('resolves relative URLs, drops non-http schemes and duplicates', () => {
    const out = normalizeFeedLinks(
      [
        { href: '/feed', type: 'application/rss+xml', title: 'A' },
        { href: 'https://example.com/feed#top', type: 'application/rss+xml', title: 'dup' },
        { href: 'javascript:alert(1)', type: 'application/rss+xml', title: 'bad' },
        { href: 'http://example.com/atom', type: 'application/atom+xml', title: '' },
        { href: 'x', type: 'text/html', title: 'html' },
      ],
      'https://example.com/post',
    );
    expect(out).toEqual([
      { url: 'https://example.com/feed', type: 'rss', title: 'A' },
      { url: 'http://example.com/atom', type: 'atom', title: '' },
    ]);
  });
});

describe('isScriptableUrl', () => {
  it('allows web pages and rejects browser-internal pages', () => {
    expect(isScriptableUrl('https://example.com/')).toBe(true);
    expect(isScriptableUrl('http://example.com/')).toBe(true);
    expect(isScriptableUrl('chrome://extensions')).toBe(false);
    expect(isScriptableUrl('chrome-extension://abc/sidepanel.html')).toBe(false);
    expect(isScriptableUrl('https://chromewebstore.google.com/detail/x')).toBe(false);
    expect(isScriptableUrl(undefined)).toBe(false);
  });
});
