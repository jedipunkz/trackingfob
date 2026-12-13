// API client used only inside the service worker. It owns the access token
// (memory only) and talks to the session store for the refresh token.

import { ApiError, CLIENT_ERROR, parseErrorBody } from './errors';
import type { LoginRequest, RegisterRequest, TokenResponse, User } from './types';

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';

export type QueryValue = string | number | boolean | null | undefined;

export interface ApiRequest {
  method: HttpMethod;
  /** Path below /api/v1, starting with "/". */
  path: string;
  query?: Record<string, QueryValue>;
  /** JSON request body. */
  body?: unknown;
  /** Raw request body (e.g. OPML XML). Takes precedence over `body`. */
  rawBody?: string;
  /** Content-Type for `rawBody`. */
  contentType?: string;
  /** "json" (default) parses the response; "text" returns it as a string. */
  responseType?: 'json' | 'text';
  /** Whether to send the bearer token. Default true. */
  auth?: boolean;
}

export interface SessionStore {
  getRefreshToken(): Promise<string | null>;
  /** Persists the refresh token and the user (never the access token). */
  saveSession(tokens: TokenResponse): Promise<void>;
  clearSession(): Promise<void>;
}

export interface ApiClientOptions {
  fetch: typeof fetch;
  /** Server origin (and optional path prefix) without "/api/v1", or null if unset. */
  getServerUrl(): Promise<string | null>;
  store: SessionStore;
  /** Called after the session was dropped because the refresh token was rejected. */
  onLoggedOut?(): void;
  now?(): number;
}

export const API_PREFIX = '/api/v1';
/** Refresh proactively when the access token expires within this window. */
const EXPIRY_SKEW_MS = 30_000;

export function buildUrl(serverUrl: string, path: string, query?: Record<string, QueryValue>): string {
  const base = serverUrl.replace(/\/+$/, '');
  const url = new URL(`${base}${API_PREFIX}${path}`);
  if (query) {
    for (const [k, v] of Object.entries(query)) {
      if (v === undefined || v === null || v === '') continue;
      url.searchParams.set(k, String(v));
    }
  }
  return url.toString();
}

export class ApiClient {
  private accessToken: string | null = null;
  private accessTokenExpiresAt = 0;
  private refreshInFlight: Promise<string> | null = null;
  private readonly opts: ApiClientOptions;

  constructor(opts: ApiClientOptions) {
    this.opts = opts;
  }

  private now(): number {
    return this.opts.now ? this.opts.now() : Date.now();
  }

  /** Forgets the in-memory access token (e.g. when the server URL changes). */
  resetMemory(): void {
    this.accessToken = null;
    this.accessTokenExpiresAt = 0;
  }

  hasAccessToken(): boolean {
    return this.accessToken !== null;
  }

  async request<T>(req: ApiRequest): Promise<T> {
    const needsAuth = req.auth !== false;
    if (!needsAuth) {
      const res = await this.send(req, null);
      return this.handleResponse<T>(req, res);
    }

    let token = await this.getAccessToken();
    let res = await this.send(req, token);
    if (res.status === 401) {
      // The token may have been revoked or expired early: refresh once and retry.
      token = await this.refreshAfterRejection(token);
      res = await this.send(req, token);
    }
    return this.handleResponse<T>(req, res);
  }

  async login(body: LoginRequest): Promise<User> {
    const tokens = await this.request<TokenResponse>({ method: 'POST', path: '/auth/login', body, auth: false });
    await this.acceptTokens(tokens);
    return tokens.user;
  }

  async register(body: RegisterRequest): Promise<User> {
    const tokens = await this.request<TokenResponse>({ method: 'POST', path: '/auth/register', body, auth: false });
    await this.acceptTokens(tokens);
    return tokens.user;
  }

  /** Revokes the refresh token on the server (best effort) and clears the local session. */
  async logout(): Promise<void> {
    const refreshToken = await this.opts.store.getRefreshToken();
    try {
      if (refreshToken) {
        await this.request<null>({ method: 'POST', path: '/auth/logout', body: { refresh_token: refreshToken } });
      }
    } catch {
      // Logging out locally must succeed even if the server is unreachable.
    } finally {
      this.resetMemory();
      await this.opts.store.clearSession();
    }
  }

  private async getAccessToken(): Promise<string> {
    if (this.accessToken && this.accessTokenExpiresAt - EXPIRY_SKEW_MS > this.now()) {
      return this.accessToken;
    }
    return this.refresh();
  }

  private async refreshAfterRejection(rejected: string): Promise<string> {
    // Another request already obtained a new token while this one was in flight.
    if (this.accessToken && this.accessToken !== rejected) return this.accessToken;
    return this.refresh();
  }

  /** Refreshes the access token. Concurrent callers share one in-flight request. */
  refresh(): Promise<string> {
    if (!this.refreshInFlight) {
      this.refreshInFlight = this.doRefresh().finally(() => {
        this.refreshInFlight = null;
      });
    }
    return this.refreshInFlight;
  }

  private async doRefresh(): Promise<string> {
    const refreshToken = await this.opts.store.getRefreshToken();
    if (!refreshToken) {
      this.resetMemory();
      throw new ApiError(401, CLIENT_ERROR.notLoggedIn, 'not logged in');
    }
    const req: ApiRequest = { method: 'POST', path: '/auth/refresh', body: { refresh_token: refreshToken }, auth: false };
    const res = await this.send(req, null);
    if (!res.ok) {
      const err = parseErrorBody(res.status, await safeText(res));
      // 4xx (other than rate limiting) means the refresh token is no longer valid.
      if (res.status >= 400 && res.status < 500 && res.status !== 429 && res.status !== 408) {
        this.resetMemory();
        await this.opts.store.clearSession();
        this.opts.onLoggedOut?.();
        throw new ApiError(401, CLIENT_ERROR.notLoggedIn, err.message || 'session expired');
      }
      throw err;
    }
    const tokens = await this.parseJson<TokenResponse>(res);
    await this.acceptTokens(tokens);
    return tokens.access_token;
  }

  private async acceptTokens(tokens: TokenResponse): Promise<void> {
    this.accessToken = tokens.access_token;
    const exp = Date.parse(tokens.access_token_expires_at);
    // If the expiry is unparsable assume a short lifetime; a 401 triggers a refresh anyway.
    this.accessTokenExpiresAt = Number.isFinite(exp) ? exp : this.now() + 60_000;
    await this.opts.store.saveSession(tokens);
  }

  private async send(req: ApiRequest, token: string | null): Promise<Response> {
    const serverUrl = await this.opts.getServerUrl();
    if (!serverUrl) throw new ApiError(0, CLIENT_ERROR.notConfigured, 'server URL is not configured');

    const headers: Record<string, string> = { Accept: req.responseType === 'text' ? '*/*' : 'application/json' };
    let body: string | undefined;
    if (req.rawBody !== undefined) {
      body = req.rawBody;
      headers['Content-Type'] = req.contentType ?? 'text/plain; charset=utf-8';
    } else if (req.body !== undefined) {
      body = JSON.stringify(req.body);
      headers['Content-Type'] = 'application/json; charset=utf-8';
    }
    if (token) headers.Authorization = `Bearer ${token}`;

    try {
      return await this.opts.fetch(buildUrl(serverUrl, req.path, req.query), {
        method: req.method,
        headers,
        body,
        credentials: 'omit',
        cache: 'no-store',
        redirect: 'error',
      });
    } catch (e) {
      throw new ApiError(0, CLIENT_ERROR.network, e instanceof Error ? e.message : 'network error');
    }
  }

  private async handleResponse<T>(req: ApiRequest, res: Response): Promise<T> {
    if (!res.ok) throw parseErrorBody(res.status, await safeText(res));
    if (res.status === 204) return null as T;
    if (req.responseType === 'text') return (await res.text()) as T;
    return this.parseJson<T>(res);
  }

  private async parseJson<T>(res: Response): Promise<T> {
    const text = await safeText(res);
    if (!text) return null as T;
    try {
      return JSON.parse(text) as T;
    } catch {
      throw new ApiError(res.status, CLIENT_ERROR.invalidResponse, 'invalid JSON response');
    }
  }
}

async function safeText(res: Response): Promise<string> {
  try {
    return await res.text();
  } catch {
    return '';
  }
}
