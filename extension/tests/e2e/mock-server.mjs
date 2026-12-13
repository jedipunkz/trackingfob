// Minimal mock of the trackingfob API (docs/api.md shapes) for smoke tests.
import { createServer } from 'node:http';

const now = () => new Date().toISOString();
const later = (ms) => new Date(Date.now() + ms).toISOString();

const user = {
  id: '018f0000-0000-7000-8000-000000000001',
  email: 'admin@example.com',
  is_admin: true,
  discovery_enabled: true,
  external_search_enabled: false,
  mastodon_instance: null,
  created_at: '2026-12-01T00:00:00Z',
};

const sub = (id, title, unread, hasError = false) => ({
  id,
  feed_id: `feed-${id}`,
  title,
  site_url: `https://${id}.example.com/`,
  unread_count: unread,
  has_error: hasError,
});

const menu = {
  all_unread: 1234,
  starred_count: 2,
  recommendations_new: 3,
  folders: [
    { id: 'f-tech', name: 'Tech', sort_order: 0, unread_count: 42, subscriptions: [sub('s1', 'Go ブログ', 30), sub('s2', 'Rust Weekly', 12)] },
    { id: 'f-news', name: 'ニュース', sort_order: 1, unread_count: 7, subscriptions: [sub('s3', '国内ニュース', 7, true)] },
  ],
  unfiled: { unread_count: 5, subscriptions: [sub('s4', '個人ブログ', 5)] },
};

const entries = Array.from({ length: 60 }, (_, i) => ({
  id: 1000 - i,
  feed_id: 'feed-s1',
  subscription_id: 's1',
  feed_title: 'Go ブログ',
  url: `https://s1.example.com/posts/${1000 - i}`,
  title: `記事タイトル ${1000 - i}: サイドパネルで読む RSS`,
  author: i % 3 === 0 ? '山田' : null,
  summary: i % 2 === 0 ? 'これは要約です。サーバーでプレーンテキスト化されています。' : null,
  published_at: new Date(Date.now() - i * 3_600_000).toISOString(),
  is_read: i % 4 === 3,
  is_starred: i % 7 === 0,
}));

const candidates = [
  {
    id: 'c1',
    feed_url: 'https://cand.example.com/feed',
    site_url: 'https://cand.example.com/',
    title: '候補ブログ',
    description: '機械学習と Rust の話題が多い個人ブログ',
    score: 0.73,
    sources: ['link', 'blogroll', 'hatena'],
    linked_by: [
      { subscription_id: 's1', title: 'Go ブログ' },
      { subscription_id: 's2', title: 'Rust Weekly' },
    ],
    matched_terms: ['機械学習', 'rust'],
    sample_entries: [
      { title: 'サンプル記事 1', url: 'https://cand.example.com/1', published_at: now() },
      { title: 'サンプル記事 2', url: 'https://cand.example.com/2', published_at: now() },
      { title: 'サンプル記事 3', url: 'https://cand.example.com/3', published_at: now() },
    ],
    status: 'new',
    discovered_at: now(),
  },
];

function tokens(n) {
  return {
    access_token: `access-${n}`,
    access_token_expires_at: later(15 * 60_000),
    refresh_token: `refresh-${n}`,
    refresh_token_expires_at: later(30 * 86_400_000),
    user,
  };
}

export function startMockServer() {
  let issued = 0;
  const log = [];
  const server = createServer((req, res) => {
    let raw = '';
    req.on('data', (c) => (raw += c));
    req.on('end', () => handle(req, res, raw));
  });
  function handle(req, res, raw) {
    const url = new URL(req.url ?? '/', 'http://localhost');
    const path = url.pathname.replace(/^\/api\/v1/, '');
    log.push(`${req.method} ${path}${url.search} auth=${req.headers.authorization ?? '-'}${raw ? ` body=${raw}` : ''}`);
    res.setHeader('Access-Control-Allow-Origin', '*');
    res.setHeader('Access-Control-Allow-Headers', 'Authorization, Content-Type');
    res.setHeader('Access-Control-Allow-Methods', 'GET, POST, PUT, PATCH, DELETE');
    if (req.method === 'OPTIONS') return void res.writeHead(204).end();
    const send = (status, body) => {
      if (body === undefined) return void res.writeHead(status).end();
      res.writeHead(status, { 'Content-Type': 'application/json; charset=utf-8' }).end(JSON.stringify(body));
    };
    const authed = /^Bearer access-\d+$/.test(req.headers.authorization ?? '');

    if (path === '/auth/refresh' && req.method === 'POST') return send(200, tokens(++issued));
    if (!authed) return send(401, { error: { code: 'unauthorized', message: 'invalid or expired token' } });

    if (path === '/menu') return send(200, menu);
    if (path === '/me') return send(200, user);
    if (path === '/unread-count') return send(200, { unread: menu.all_unread });
    if (path === '/entries') {
      const cursor = Number(url.searchParams.get('cursor') ?? 0);
      const limit = Number(url.searchParams.get('limit') ?? 50);
      const page = entries.slice(cursor, cursor + limit);
      const next = cursor + limit < entries.length ? String(cursor + limit) : null;
      return send(200, { items: page, next_cursor: next });
    }
    const m = path.match(/^\/entries\/(\d+)$/);
    if (m) {
      const e = entries.find((x) => x.id === Number(m[1]));
      if (!e) return send(404, { error: { code: 'not_found', message: 'not found' } });
      return send(200, {
        ...e,
        content_html:
          '<p>本文の段落です。<a href="https://example.com/link">リンク</a></p>' +
          '<script>document.body.innerHTML = "PWNED"</script>' +
          '<img src="data:image/gif;base64,R0lGODlhAQABAAAAACw=" alt="" onerror="document.body.innerHTML=\'PWNED\'">' +
          '<pre><code>fmt.Println("hello")</code></pre>' +
          '<p>' + 'サンドボックス化した iframe 内で表示しています。'.repeat(8) + '</p>',
      });
    }
    if (path === '/entries/state' && req.method === 'PUT') return send(204);
    if (path === '/recommendations') return send(200, { items: url.searchParams.get('status') === 'later' ? [] : candidates, last_run_at: now() });
    if (path === '/interests') return send(200, { items: [{ term: '機械学習', weight: 0.4, mode: 'pinned' }, { term: 'rust', weight: 0.3, mode: 'auto' }] });
    if (path === '/admin/invites') return send(200, { items: [] });
    if (path === '/folders/order' && req.method === 'PUT') return send(204);
    if (/^\/folders\/[^/]+\/subscriptions\/order$/.test(path) && req.method === 'PUT') return send(204);
    const sm = path.match(/^\/subscriptions\/([^/]+)$/);
    if (sm && req.method === 'PATCH') {
      const body = JSON.parse(raw || '{}');
      return send(200, {
        id: sm[1], feed_id: `feed-${sm[1]}`, feed_url: 'https://x.example.com/feed', site_url: null, title: 'x',
        title_override: null, folder_id: body.folder_id || null, sort_order: 0, unread_count: 0,
        last_fetched_at: null, last_error: null, created_at: now(),
      });
    }
    return send(404, { error: { code: 'not_found', message: `no mock for ${path}` } });
  }
  return new Promise((resolve) => {
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address();
      resolve({ url: `http://127.0.0.1:${port}`, log, close: () => new Promise((r) => server.close(r)), user });
    });
  });
}
