// Messages exchanged between UI pages (side panel, popup, options) and the
// service worker. Tokens never appear in these messages.

import type { ApiRequest } from '../api/client';
import type { ApiErrorData } from '../api/errors';
import type { User } from '../api/types';

export type WorkerRequest =
  | { type: 'api'; request: ApiRequest }
  | { type: 'auth/state' }
  | { type: 'auth/login'; email: string; password: string }
  | { type: 'auth/register'; email: string; password: string; inviteCode: string }
  | { type: 'auth/logout' }
  | { type: 'config/setServerUrl'; serverUrl: string }
  | { type: 'badge/refresh' };

export interface AuthState {
  serverUrl: string | null;
  user: User | null;
}

export type WorkerResponse<T = unknown> = { ok: true; data: T } | { ok: false; error: ApiErrorData };

export function isWorkerRequest(v: unknown): v is WorkerRequest {
  if (typeof v !== 'object' || v === null) return false;
  const type = (v as { type?: unknown }).type;
  return (
    type === 'api' ||
    type === 'auth/state' ||
    type === 'auth/login' ||
    type === 'auth/register' ||
    type === 'auth/logout' ||
    type === 'config/setServerUrl' ||
    type === 'badge/refresh'
  );
}
