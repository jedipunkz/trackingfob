import { describe, expect, it } from 'vitest';
import { createWorker, isTrustedSender, type KeyValueStorage } from '../../src/background/worker';
import { STORAGE_KEYS } from '../../src/lib/storageKeys';
import { SERVER, fakeFetch, json, tokens } from './helpers';

function memoryStorage(initial: Record<string, unknown> = {}): KeyValueStorage & { data: Record<string, unknown> } {
  const data: Record<string, unknown> = { ...initial };
  return {
    data,
    get: (keys) => Promise.resolve(Object.fromEntries(keys.filter((k) => k in data).map((k) => [k, data[k]]))),
    set: (items) => {
      Object.assign(data, items);
      return Promise.resolve();
    },
    remove: (keys) => {
      for (const k of keys) delete data[k];
      return Promise.resolve();
    },
  };
}

function setup(initial: Record<string, unknown>, handler: Parameters<typeof fakeFetch>[0], permission = true) {
  const storage = memoryStorage(initial);
  const { fetch, calls } = fakeFetch(handler);
  const badges: string[] = [];
  const worker = createWorker({
    storage,
    fetch,
    setBadgeText: (t) => {
      badges.push(t);
      return Promise.resolve();
    },
    hasOriginPermission: () => Promise.resolve(permission),
  });
  return { worker, storage, calls, badges };
}

describe('service worker', () => {
  it('stores only the refresh token and user after login, never the access token', async () => {
    const { worker, storage } = setup({ [STORAGE_KEYS.serverUrl]: SERVER }, (c) =>
      c.url.endsWith('/auth/login') ? json(200, tokens(1)) : json(200, { unread: 0 }),
    );
    const res = await worker.handle({ type: 'auth/login', email: 'a@example.com', password: 'x'.repeat(12) });
    expect(res.ok).toBe(true);
    expect(storage.data[STORAGE_KEYS.refreshToken]).toBe('refresh-1');
    expect(JSON.stringify(storage.data)).not.toContain('access-1');
    expect(JSON.stringify(res)).not.toContain('refresh-1');
    expect(JSON.stringify(res)).not.toContain('access-1');
  });

  it('refuses to proxy auth endpoints so tokens never reach UI pages', async () => {
    const { worker, calls } = setup({ [STORAGE_KEYS.serverUrl]: SERVER, [STORAGE_KEYS.refreshToken]: 'r' }, () => json(200, {}));
    const res = await worker.handle({ type: 'api', request: { method: 'POST', path: '/auth/refresh', body: { refresh_token: 'r' }, auth: false } });
    expect(res).toMatchObject({ ok: false, error: { code: 'forbidden_path' } });
    expect(calls).toHaveLength(0);
  });

  it('updates the badge from /unread-count', async () => {
    let n = 0;
    const { worker, badges } = setup({ [STORAGE_KEYS.serverUrl]: SERVER, [STORAGE_KEYS.refreshToken]: 'refresh-0' }, (c) =>
      c.url.endsWith('/auth/refresh') ? json(200, tokens(++n)) : json(200, { unread: 1234 }),
    );
    await worker.updateBadge();
    expect(badges).toEqual(['999+']);
  });

  it('clears the badge when logged out', async () => {
    const { worker, badges, calls } = setup({ [STORAGE_KEYS.serverUrl]: SERVER }, () => json(200, { unread: 5 }));
    await worker.updateBadge();
    expect(badges).toEqual(['']);
    expect(calls).toHaveLength(0);
  });

  it('validates the server URL, requires the origin permission and drops the session on change', async () => {
    const { worker, storage } = setup({ [STORAGE_KEYS.serverUrl]: SERVER, [STORAGE_KEYS.refreshToken]: 'r' }, () => json(200, {}));
    expect(await worker.handle({ type: 'config/setServerUrl', serverUrl: 'http://insecure.example.com' })).toMatchObject({ ok: false });
    const res = await worker.handle({ type: 'config/setServerUrl', serverUrl: 'https://other.example.com/' });
    expect(res).toMatchObject({ ok: true, data: { serverUrl: 'https://other.example.com', user: null } });
    expect(storage.data[STORAGE_KEYS.refreshToken]).toBeUndefined();

    const denied = setup({}, () => json(200, {}), false);
    expect(await denied.worker.handle({ type: 'config/setServerUrl', serverUrl: 'https://x.example.com' })).toMatchObject({
      ok: false,
      error: { code: 'permission_denied' },
    });
  });
});

describe('isTrustedSender', () => {
  it('accepts only pages of this extension', () => {
    const origin = 'chrome-extension://abc/';
    expect(isTrustedSender({ id: 'abc', url: 'chrome-extension://abc/sidepanel.html' }, 'abc', origin)).toBe(true);
    expect(isTrustedSender({ id: 'abc', url: 'https://evil.example/' }, 'abc', origin)).toBe(false);
    expect(isTrustedSender({ id: 'other', url: 'chrome-extension://other/x.html' }, 'abc', origin)).toBe(false);
    expect(isTrustedSender({ id: 'abc' }, 'abc', origin)).toBe(false);
  });
});
