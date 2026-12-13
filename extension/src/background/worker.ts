// Service worker logic, written against injected dependencies so it can be
// unit-tested without the chrome.* APIs.

import { ApiClient, type SessionStore } from '../api/client';
import { ApiError, CLIENT_ERROR } from '../api/errors';
import type { TokenResponse, UnreadCountResponse, User } from '../api/types';
import { formatBadgeText } from '../lib/badge';
import type { AuthState, WorkerRequest, WorkerResponse } from '../lib/messages';
import { normalizeServerUrl, originPermissionPattern } from '../lib/serverUrl';
import { STORAGE_KEYS } from '../lib/storageKeys';

export interface KeyValueStorage {
  get(keys: string[]): Promise<Record<string, unknown>>;
  set(items: Record<string, unknown>): Promise<void>;
  remove(keys: string[]): Promise<void>;
}

export interface WorkerDeps {
  storage: KeyValueStorage;
  fetch: typeof fetch;
  setBadgeText(text: string): Promise<void>;
  hasOriginPermission(pattern: string): Promise<boolean>;
}

export function createSessionStore(storage: KeyValueStorage): SessionStore {
  return {
    async getRefreshToken() {
      const v = (await storage.get([STORAGE_KEYS.refreshToken]))[STORAGE_KEYS.refreshToken];
      return typeof v === 'string' && v ? v : null;
    },
    async saveSession(tokens: TokenResponse) {
      await storage.set({ [STORAGE_KEYS.refreshToken]: tokens.refresh_token, [STORAGE_KEYS.user]: tokens.user });
    },
    async clearSession() {
      await storage.remove([STORAGE_KEYS.refreshToken, STORAGE_KEYS.user]);
    },
  };
}

/** Paths whose mutations change unread counts, so the badge is refreshed afterwards. */
function affectsUnread(method: string, path: string): boolean {
  if (method === 'GET') return false;
  return (
    path.startsWith('/entries') ||
    path.startsWith('/subscriptions') ||
    path.startsWith('/folders') ||
    path.startsWith('/opml') ||
    path.startsWith('/recommendations/')
  );
}

export function createWorker(deps: WorkerDeps) {
  const store = createSessionStore(deps.storage);

  async function getServerUrl(): Promise<string | null> {
    const v = (await deps.storage.get([STORAGE_KEYS.serverUrl]))[STORAGE_KEYS.serverUrl];
    return typeof v === 'string' && v ? v : null;
  }

  async function getUser(): Promise<User | null> {
    const v = (await deps.storage.get([STORAGE_KEYS.user]))[STORAGE_KEYS.user];
    return v && typeof v === 'object' ? (v as User) : null;
  }

  const client = new ApiClient({
    fetch: deps.fetch,
    getServerUrl,
    store,
    onLoggedOut: () => {
      void deps.setBadgeText('');
    },
  });

  async function authState(): Promise<AuthState> {
    return { serverUrl: await getServerUrl(), user: await getUser() };
  }

  async function updateBadge(): Promise<void> {
    if (!(await getServerUrl()) || !(await store.getRefreshToken())) {
      await deps.setBadgeText('');
      return;
    }
    try {
      const res = await client.request<UnreadCountResponse>({ method: 'GET', path: '/unread-count' });
      await deps.setBadgeText(formatBadgeText(res.unread));
    } catch (e) {
      if (e instanceof ApiError && e.code === CLIENT_ERROR.notLoggedIn) await deps.setBadgeText('');
      // Other errors (offline, server down) keep the previous badge.
    }
  }

  async function setServerUrl(input: string): Promise<AuthState> {
    const result = normalizeServerUrl(input);
    if (!result.ok) throw new ApiError(0, 'invalid_server_url', result.error);
    if (!(await deps.hasOriginPermission(originPermissionPattern(result.origin)))) {
      throw new ApiError(0, 'permission_denied', `${result.origin} へのアクセスが許可されていません。`);
    }
    const current = await getServerUrl();
    if (current !== result.url) {
      // A session belongs to one server: drop it when the server changes.
      client.resetMemory();
      await store.clearSession();
      await deps.setBadgeText('');
      await deps.storage.set({ [STORAGE_KEYS.serverUrl]: result.url });
    }
    return authState();
  }

  async function dispatch(msg: WorkerRequest): Promise<unknown> {
    switch (msg.type) {
      case 'api': {
        // Token-bearing auth endpoints are only reachable through the dedicated
        // messages so that token responses never reach UI pages.
        const path = msg.request.path;
        if (!path.startsWith('/') || path.startsWith('/auth/') || path.includes('..')) {
          throw new ApiError(0, 'forbidden_path', `path not allowed: ${path}`);
        }
        const data = await client.request<unknown>(msg.request);
        if (affectsUnread(msg.request.method, msg.request.path)) void updateBadge();
        return data;
      }
      case 'auth/state':
        return authState();
      case 'auth/login': {
        const user = await client.login({ email: msg.email, password: msg.password });
        void updateBadge();
        return user;
      }
      case 'auth/register': {
        const user = await client.register({ email: msg.email, password: msg.password, invite_code: msg.inviteCode });
        void updateBadge();
        return user;
      }
      case 'auth/logout':
        await client.logout();
        await deps.setBadgeText('');
        return null;
      case 'config/setServerUrl':
        return setServerUrl(msg.serverUrl);
      case 'badge/refresh':
        await updateBadge();
        return null;
    }
  }

  async function handle(msg: WorkerRequest): Promise<WorkerResponse> {
    try {
      return { ok: true, data: await dispatch(msg) };
    } catch (e) {
      const err = e instanceof ApiError ? e : new ApiError(0, 'internal_error', e instanceof Error ? e.message : String(e));
      return { ok: false, error: err.toJSON() };
    }
  }

  return { handle, updateBadge, client };
}

/** Only pages of this extension may use the worker (no content scripts, no web pages). */
export function isTrustedSender(sender: { id?: string; url?: string }, extensionId: string, extensionOrigin: string): boolean {
  if (sender.id !== extensionId) return false;
  if (!sender.url) return false;
  return sender.url.startsWith(extensionOrigin);
}
