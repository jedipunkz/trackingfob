import { describe, expect, it } from 'vitest';
import { createApi } from '../../src/api/endpoints';
import { ApiError } from '../../src/api/errors';
import type { ApiRequest } from '../../src/api/client';
import { candidateReasons } from '../../src/lib/recommendations';
import { normalizeServerUrl, originPermissionPattern, validateHostname } from '../../src/lib/serverUrl';
import { subscribeUrl } from '../../src/lib/subscribe';
import { entriesQuery, markAllReadBody, viewKey } from '../../src/lib/views';

describe('normalizeServerUrl', () => {
  it('accepts https URLs and strips trailing slashes and /api/v1', () => {
    expect(normalizeServerUrl(' https://rss.example.com/ ')).toEqual({ ok: true, url: 'https://rss.example.com', origin: 'https://rss.example.com' });
    expect(normalizeServerUrl('https://h.example.com:8443/rss/api/v1/')).toMatchObject({ ok: true, url: 'https://h.example.com:8443/rss' });
  });

  it('rejects non-https, credentials, queries and garbage', () => {
    for (const bad of ['', 'http://rss.example.com', 'ftp://x', 'https://u:p@h.example.com', 'https://h.example.com/?a=1', 'not a url']) {
      expect(normalizeServerUrl(bad).ok).toBe(false);
    }
  });

  it('builds an origin-only permission pattern', () => {
    expect(originPermissionPattern('https://h.example.com:8443')).toBe('https://h.example.com/*');
  });
});

describe('validateHostname', () => {
  it('accepts hostnames and empty (clear)', () => {
    expect(validateHostname(' MSTDN.jp ')).toEqual({ ok: true, value: 'mstdn.jp' });
    expect(validateHostname('')).toEqual({ ok: true, value: '' });
  });
  it('rejects schemes, paths, ports and invalid labels', () => {
    for (const bad of ['https://mstdn.jp', 'mstdn.jp/tags', 'mstdn.jp:443', 'localhost', '-a.jp', 'a..jp', '@user@mstdn.jp']) {
      expect(validateHostname(bad).ok).toBe(false);
    }
  });
});

describe('endpoints', () => {
  const recorded: ApiRequest[] = [];
  const api = createApi(<T>(req: ApiRequest) => {
    recorded.push(req);
    return Promise.resolve(null as T);
  });

  it('maps calls to the documented paths and bodies', async () => {
    recorded.length = 0;
    await api.reorderSubscriptions(null, ['s1']);
    await api.reorderSubscriptions('f/1', ['s1']);
    await api.updateSubscription('s1', { folder_id: '' });
    await api.setInterestMode('機械 学習/x', 'pinned');
    await api.entries({ status: 'unread', folder_id: 'none', limit: 50 });
    await api.subscribeCandidate('c1', null);
    await api.createInvite(null);
    await api.updateMe({ mastodon_instance: '' });
    expect(recorded.map((r) => `${r.method} ${r.path}`)).toEqual([
      'PUT /folders/none/subscriptions/order',
      'PUT /folders/f%2F1/subscriptions/order',
      'PATCH /subscriptions/s1',
      `PUT /interests/${encodeURIComponent('機械 学習/x')}`,
      'GET /entries',
      'POST /recommendations/c1/subscribe',
      'POST /admin/invites',
      'PATCH /me',
    ]);
    expect(recorded[2]!.body).toEqual({ folder_id: '' });
    expect(recorded[4]!.query).toMatchObject({ status: 'unread', folder_id: 'none', limit: 50 });
    expect(recorded[5]!.body).toEqual({});
    expect(recorded[6]!.body).toEqual({});
    expect(recorded[7]!.body).toEqual({ mastodon_instance: '' });
  });
});

describe('subscribeUrl', () => {
  const fail = (e: unknown) => ({ subscribe: () => Promise.reject(e) });

  it('offers candidates on 409 with feed URL details', async () => {
    const r = await subscribeUrl(fail(new ApiError(409, 'conflict', 'multiple feeds', ['https://a.test/rss', 'https://a.test/atom'])), 'https://a.test', null);
    expect(r).toEqual({ kind: 'choose', candidates: ['https://a.test/rss', 'https://a.test/atom'] });
  });

  it('treats 409 without URLs as already subscribed', async () => {
    expect(await subscribeUrl(fail(new ApiError(409, 'conflict', 'already subscribed')), 'https://a.test', null)).toEqual({ kind: 'already' });
  });

  it('maps 422 to "not a feed" and other errors to a message', async () => {
    expect((await subscribeUrl(fail(new ApiError(422, 'unprocessable_entity', 'no feed')), 'https://a.test', null)).kind).toBe('notFeed');
    expect((await subscribeUrl(fail(new ApiError(0, 'network_error', 'x')), 'https://a.test', null)).kind).toBe('error');
  });

  it('passes folder_id only when set', async () => {
    const bodies: unknown[] = [];
    const api = {
      subscribe: (b: unknown) => {
        bodies.push(b);
        return Promise.resolve({ title: 't' } as never);
      },
    };
    await subscribeUrl(api, 'https://a.test', null);
    await subscribeUrl(api, 'https://a.test', 'f1');
    expect(bodies).toEqual([{ url: 'https://a.test' }, { url: 'https://a.test', folder_id: 'f1' }]);
  });
});

describe('candidateReasons', () => {
  it('builds reasons from linked_by and sources', () => {
    expect(
      candidateReasons({
        sources: ['link', 'blogroll', 'hn', 'mastodon', 'hatena'],
        linked_by: [
          { subscription_id: '1', title: 'X' },
          { subscription_id: '2', title: 'Y' },
        ],
      }),
    ).toEqual(['購読中の『X』『Y』がリンク', '購読中サイトのブログロールに掲載', 'Hacker News で話題', 'Mastodon で話題', 'はてなブックマークで話題']);
    expect(candidateReasons({ sources: ['link'], linked_by: [] })).toEqual(['購読中のフィードがリンク']);
  });
});

describe('views', () => {
  it('maps sources to entry queries and mark-all-read bodies', () => {
    expect(entriesQuery({ kind: 'starred' }, 'unread')).toEqual({ status: 'starred' });
    expect(entriesQuery({ kind: 'unfiled' }, 'all')).toEqual({ status: 'all', folder_id: 'none' });
    expect(entriesQuery({ kind: 'subscription', id: 's', feedId: 'f', title: 't' }, 'unread')).toEqual({ status: 'unread', feed_id: 'f' });
    expect(markAllReadBody({ kind: 'folder', id: 'F', name: 'n' }, 'T')).toEqual({ folder_id: 'F', before: 'T' });
    expect(markAllReadBody({ kind: 'all' }, 'T')).toEqual({ before: 'T' });
    expect(markAllReadBody({ kind: 'starred' }, 'T')).toBeNull();
    expect(viewKey({ kind: 'entries', source: { kind: 'subscription', id: 's', feedId: 'f', title: 't' } })).toBe('sub:s');
    expect(viewKey({ kind: 'recommendations' })).toBe('recommendations');
  });
});
