import { describe, expect, it, vi } from 'vitest';
import { ApiClient, buildUrl } from '../../src/api/client';
import { ApiError, describeError, parseErrorBody } from '../../src/api/errors';
import { createApi } from '../../src/api/endpoints';
import { SERVER, errorBody, fakeFetch, json, memoryStore, tokens } from './helpers';

function setup(handler: Parameters<typeof fakeFetch>[0], refresh: string | null = 'refresh-0') {
  const { fetch, calls } = fakeFetch(handler);
  const { store, state } = memoryStore(refresh);
  const onLoggedOut = vi.fn();
  const client = new ApiClient({ fetch, store, getServerUrl: () => Promise.resolve(SERVER), onLoggedOut });
  return { client, calls, state, onLoggedOut };
}

const isRefresh = (url: string) => url.endsWith('/api/v1/auth/refresh');

describe('buildUrl', () => {
  it('joins the server URL, /api/v1 and the path and drops empty query values', () => {
    expect(buildUrl('https://h.test/', '/entries', { status: 'unread', cursor: undefined, feed_id: null, limit: 50, x: '' })).toBe(
      'https://h.test/api/v1/entries?status=unread&limit=50',
    );
    expect(buildUrl('https://h.test/prefix', '/me')).toBe('https://h.test/prefix/api/v1/me');
  });
});

describe('ApiClient', () => {
  it('obtains an access token via refresh and sends it as a bearer token', async () => {
    let n = 0;
    const { client, calls, state } = setup((c) => (isRefresh(c.url) ? json(200, tokens(++n)) : json(200, { unread: 3 })));
    const res = await client.request<{ unread: number }>({ method: 'GET', path: '/unread-count' });
    expect(res.unread).toBe(3);
    expect(calls).toHaveLength(2);
    expect(JSON.parse(calls[0]!.body!)).toEqual({ refresh_token: 'refresh-0' });
    expect(calls[0]!.headers.Authorization).toBeUndefined();
    expect(calls[1]!.headers.Authorization).toBe('Bearer access-1');
    expect(calls[1]!.url).toBe(`${SERVER}/api/v1/unread-count`);
    // The rotated refresh token is persisted; the access token is not.
    expect(state.refreshToken).toBe('refresh-1');
  });

  it('reuses a valid access token without refreshing again', async () => {
    let n = 0;
    const { client, calls } = setup((c) => (isRefresh(c.url) ? json(200, tokens(++n)) : json(200, {})));
    await client.request({ method: 'GET', path: '/me' });
    await client.request({ method: 'GET', path: '/menu' });
    expect(calls.filter((c) => isRefresh(c.url))).toHaveLength(1);
    expect(calls[2]!.headers.Authorization).toBe('Bearer access-1');
  });

  it('refreshes once on 401 and retries the request', async () => {
    let n = 0;
    const { client, calls } = setup((c) => {
      if (isRefresh(c.url)) return json(200, tokens(++n));
      // access-1 is rejected (e.g. revoked); access-2 works.
      if (c.headers.Authorization === 'Bearer access-1') return json(401, errorBody('unauthorized', 'invalid or expired token'));
      return json(200, { ok: true });
    });
    await expect(client.request({ method: 'GET', path: '/me' })).resolves.toEqual({ ok: true });
    expect(calls.map((c) => c.url.replace(`${SERVER}/api/v1`, ''))).toEqual(['/auth/refresh', '/me', '/auth/refresh', '/me']);
    expect(calls[3]!.headers.Authorization).toBe('Bearer access-2');
  });

  it('does not loop when the retried request is also rejected', async () => {
    let n = 0;
    const { client, calls } = setup((c) => (isRefresh(c.url) ? json(200, tokens(++n)) : json(401, errorBody('unauthorized', 'no'))));
    const err = await client.request({ method: 'GET', path: '/me' }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).status).toBe(401);
    expect(calls).toHaveLength(4);
  });

  it('dedupes concurrent refreshes into a single request', async () => {
    let n = 0;
    let release!: () => void;
    const gate = new Promise<void>((r) => (release = r));
    const { client, calls } = setup(async (c) => {
      if (isRefresh(c.url)) {
        await gate;
        return json(200, tokens(++n));
      }
      return json(200, { path: c.url });
    });
    const all = Promise.all([
      client.request({ method: 'GET', path: '/a' }),
      client.request({ method: 'GET', path: '/b' }),
      client.request({ method: 'GET', path: '/c' }),
    ]);
    release();
    await all;
    expect(calls.filter((c) => isRefresh(c.url))).toHaveLength(1);
    expect(calls.filter((c) => !isRefresh(c.url)).every((c) => c.headers.Authorization === 'Bearer access-1')).toBe(true);
  });

  it('dedupes refreshes triggered by concurrent 401 responses', async () => {
    let n = 0;
    let rejectFirstToken = false;
    const { client, calls } = setup((c) => {
      if (isRefresh(c.url)) return json(200, tokens(++n));
      if (rejectFirstToken && c.headers.Authorization === 'Bearer access-1') return json(401, errorBody('unauthorized', 'revoked'));
      return json(200, { ok: true });
    });
    await client.request({ method: 'GET', path: '/warmup' });
    rejectFirstToken = true;
    const refreshesBefore = calls.filter((c) => isRefresh(c.url)).length;
    const results = await Promise.all([
      client.request({ method: 'GET', path: '/a' }),
      client.request({ method: 'GET', path: '/b' }),
      client.request({ method: 'GET', path: '/c' }),
    ]);
    expect(results).toEqual([{ ok: true }, { ok: true }, { ok: true }]);
    expect(calls.filter((c) => isRefresh(c.url)).length - refreshesBefore).toBe(1);
    const retries = calls.filter((c) => !isRefresh(c.url) && c.headers.Authorization === 'Bearer access-2');
    expect(retries.map((c) => c.url.split('/').pop()).sort()).toEqual(['a', 'b', 'c']);
  });

  it('logs out when the refresh token is rejected', async () => {
    const { client, state, onLoggedOut, calls } = setup((c) =>
      isRefresh(c.url) ? json(401, errorBody('unauthorized', 'invalid refresh token')) : json(200, {}),
    );
    const err = await client.request({ method: 'GET', path: '/me' }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).code).toBe('not_logged_in');
    expect(state.refreshToken).toBeNull();
    expect(state.user).toBeNull();
    expect(onLoggedOut).toHaveBeenCalledTimes(1);
    expect(calls).toHaveLength(1);
  });

  it('keeps the session when refresh fails because of the network or a 5xx', async () => {
    const net = setup((c) => {
      if (isRefresh(c.url)) throw new TypeError('Failed to fetch');
      return json(200, {});
    });
    const e1 = await net.client.request({ method: 'GET', path: '/me' }).catch((e: unknown) => e);
    expect((e1 as ApiError).code).toBe('network_error');
    expect(net.state.refreshToken).toBe('refresh-0');
    expect(net.onLoggedOut).not.toHaveBeenCalled();

    const down = setup((c) => (isRefresh(c.url) ? json(503, errorBody('service_unavailable', 'db down')) : json(200, {})));
    const e2 = await down.client.request({ method: 'GET', path: '/me' }).catch((e: unknown) => e);
    expect((e2 as ApiError).status).toBe(503);
    expect(down.state.refreshToken).toBe('refresh-0');
  });

  it('fails fast without a network call when there is no refresh token', async () => {
    const { client, calls } = setup(() => json(200, {}), null);
    const err = await client.request({ method: 'GET', path: '/me' }).catch((e: unknown) => e);
    expect((err as ApiError).code).toBe('not_logged_in');
    expect(calls).toHaveLength(0);
  });

  it('reports a missing server URL', async () => {
    const { fetch } = fakeFetch(() => json(200, {}));
    const client = new ApiClient({ fetch, store: memoryStore().store, getServerUrl: () => Promise.resolve(null) });
    const err = await client.request({ method: 'GET', path: '/healthz', auth: false }).catch((e: unknown) => e);
    expect((err as ApiError).code).toBe('not_configured');
  });

  it('parses API errors with details', async () => {
    let n = 0;
    const { client } = setup((c) =>
      isRefresh(c.url)
        ? json(200, tokens(++n))
        : json(409, errorBody('conflict', 'multiple feeds', ['https://a.test/rss', 'https://a.test/atom'])),
    );
    const err = (await client.request({ method: 'POST', path: '/subscriptions', body: { url: 'https://a.test' } }).catch((e: unknown) => e)) as ApiError;
    expect(err.status).toBe(409);
    expect(err.code).toBe('conflict');
    expect(err.details).toEqual(['https://a.test/rss', 'https://a.test/atom']);
  });

  it('returns null for 204 and text for text responses, and sends raw bodies', async () => {
    let n = 0;
    const { client, calls } = setup((c) => {
      if (isRefresh(c.url)) return json(200, tokens(++n));
      if (c.url.endsWith('/opml/export')) return new Response('<opml/>', { status: 200, headers: { 'Content-Type': 'text/x-opml' } });
      if (c.url.endsWith('/opml/import')) return json(200, { imported: 1, skipped: 0, errors: [] });
      return new Response(null, { status: 204 });
    });
    const api = createApi((req) => client.request(req));
    await expect(api.deleteFolder('f1')).resolves.toBeNull();
    await expect(api.exportOpml()).resolves.toBe('<opml/>');
    await api.importOpml('<opml version="2.0"/>');
    const imp = calls.find((c) => c.url.endsWith('/opml/import'))!;
    expect(imp.headers['Content-Type']).toBe('text/x-opml');
    expect(imp.body).toBe('<opml version="2.0"/>');
  });

  it('login stores the session; logout revokes and clears it', async () => {
    const { client, state, calls } = setup((c) => {
      if (c.url.endsWith('/auth/login')) return json(200, tokens(7));
      if (c.url.endsWith('/auth/logout')) return new Response(null, { status: 204 });
      return json(200, {});
    }, null);
    const u = await client.login({ email: 'a@example.com', password: 'x'.repeat(12) });
    expect(u.email).toBe('a@example.com');
    expect(state.refreshToken).toBe('refresh-7');
    expect(client.hasAccessToken()).toBe(true);
    await client.logout();
    const logoutCall = calls.find((c) => c.url.endsWith('/auth/logout'))!;
    expect(logoutCall.headers.Authorization).toBe('Bearer access-7');
    expect(JSON.parse(logoutCall.body!)).toEqual({ refresh_token: 'refresh-7' });
    expect(state.refreshToken).toBeNull();
    expect(client.hasAccessToken()).toBe(false);
  });

  it('logout clears the local session even if the server is unreachable', async () => {
    const { client, state } = setup(() => {
      throw new TypeError('offline');
    });
    await client.logout();
    expect(state.refreshToken).toBeNull();
  });

  it('refreshes proactively when the access token is about to expire', async () => {
    let n = 0;
    const { client, calls } = setup((c) => (isRefresh(c.url) ? json(200, tokens(++n, 10_000)) : json(200, {})));
    await client.request({ method: 'GET', path: '/me' });
    await client.request({ method: 'GET', path: '/me' });
    // Tokens expiring within the skew window are refreshed before use.
    expect(calls.filter((c) => isRefresh(c.url))).toHaveLength(2);
  });
});

describe('parseErrorBody / describeError', () => {
  it('parses the documented error shape', () => {
    const e = parseErrorBody(422, JSON.stringify(errorBody('unprocessable_entity', 'invalid', ['email: required'])));
    expect(e).toMatchObject({ status: 422, code: 'unprocessable_entity', message: 'invalid', details: ['email: required'] });
  });

  it('falls back to the status name for non-JSON bodies', () => {
    const e = parseErrorBody(502, '<html>Bad gateway</html>');
    expect(e.code).toBe('bad_gateway');
    expect(parseErrorBody(418, '').code).toBe('http_418');
    expect(parseErrorBody(418, '').message).toBe('HTTP 418');
  });

  it('ignores non-string details', () => {
    const e = parseErrorBody(400, JSON.stringify({ error: { code: 'bad_request', message: 'x', details: ['a', 1, null] } }));
    expect(e.details).toEqual(['a']);
  });

  it('round-trips through structured messaging data', () => {
    const e = new ApiError(429, 'too_many_requests', 'slow down');
    const copy = ApiError.from(JSON.parse(JSON.stringify(e.toJSON())));
    expect(copy).toBeInstanceOf(ApiError);
    expect(copy.status).toBe(429);
    expect(describeError(copy)).toContain('しばらくしてから');
  });
});
