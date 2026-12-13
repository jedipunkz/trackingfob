import type { TokenResponse, User } from '../../src/api/types';

export const SERVER = 'https://rss.example.test';

export const user: User = {
  id: '018f0000-0000-7000-8000-000000000001',
  email: 'a@example.com',
  is_admin: false,
  discovery_enabled: true,
  external_search_enabled: false,
  mastodon_instance: null,
  created_at: '2026-12-13T05:14:36Z',
};

export function tokens(n: number, expiresInMs = 15 * 60_000, now = Date.now()): TokenResponse {
  return {
    access_token: `access-${n}`,
    access_token_expires_at: new Date(now + expiresInMs).toISOString(),
    refresh_token: `refresh-${n}`,
    refresh_token_expires_at: new Date(now + 30 * 86_400_000).toISOString(),
    user,
  };
}

export function json(status: number, body: unknown): Response {
  return new Response(body === undefined ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

export function errorBody(code: string, message: string, details?: string[]) {
  return { error: details ? { code, message, details } : { code, message } };
}

export interface Call {
  url: string;
  method: string;
  headers: Record<string, string>;
  body: string | undefined;
}

/** A fetch fake driven by a route handler; records every call. */
export function fakeFetch(handler: (call: Call) => Response | Promise<Response>) {
  const calls: Call[] = [];
  const fn = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const call: Call = {
      url: String(input),
      method: init?.method ?? 'GET',
      headers: { ...(init?.headers as Record<string, string> | undefined) },
      body: typeof init?.body === 'string' ? init.body : undefined,
    };
    calls.push(call);
    return handler(call);
  };
  return { fetch: fn as typeof fetch, calls };
}

export function memoryStore(initialRefresh: string | null = 'refresh-0') {
  const state = { refreshToken: initialRefresh, user: initialRefresh ? user : (null as User | null), cleared: 0 };
  return {
    state,
    store: {
      getRefreshToken: () => Promise.resolve(state.refreshToken),
      saveSession: (t: TokenResponse) => {
        state.refreshToken = t.refresh_token;
        state.user = t.user;
        return Promise.resolve();
      },
      clearSession: () => {
        state.refreshToken = null;
        state.user = null;
        state.cleared++;
        return Promise.resolve();
      },
    },
  };
}
