// UI-side bridge to the service worker. UI pages never see tokens; every API
// call is forwarded to the worker, which attaches the access token.

import type { ApiRequest } from '../api/client';
import { createApi } from '../api/endpoints';
import { ApiError, CLIENT_ERROR } from '../api/errors';
import type { User } from '../api/types';
import type { AuthState, WorkerRequest, WorkerResponse } from './messages';
import { STORAGE_KEYS } from './storageKeys';

export async function callWorker<T>(msg: WorkerRequest): Promise<T> {
  let res: WorkerResponse<T> | undefined;
  try {
    res = (await chrome.runtime.sendMessage(msg)) as WorkerResponse<T> | undefined;
  } catch (e) {
    throw new ApiError(0, CLIENT_ERROR.network, e instanceof Error ? e.message : 'service worker unavailable');
  }
  if (!res) throw new ApiError(0, CLIENT_ERROR.invalidResponse, 'no response from service worker');
  if (!res.ok) throw ApiError.from(res.error);
  return res.data;
}

export const api = createApi(<T>(request: ApiRequest) => callWorker<T>({ type: 'api', request }));

export const auth = {
  state: () => callWorker<AuthState>({ type: 'auth/state' }),
  login: (email: string, password: string) => callWorker<User>({ type: 'auth/login', email, password }),
  register: (email: string, password: string, inviteCode: string) =>
    callWorker<User>({ type: 'auth/register', email, password, inviteCode }),
  logout: () => callWorker<null>({ type: 'auth/logout' }),
  setServerUrl: (serverUrl: string) => callWorker<AuthState>({ type: 'config/setServerUrl', serverUrl }),
  refreshBadge: () => callWorker<null>({ type: 'badge/refresh' }),
};

/** Calls `fn` whenever the login state or server URL changes. Returns an unsubscribe function. */
export function onAuthChanged(fn: () => void): () => void {
  const listener = (changes: Record<string, chrome.storage.StorageChange>, area: string) => {
    if (area !== 'local') return;
    if (STORAGE_KEYS.user in changes || STORAGE_KEYS.serverUrl in changes) fn();
  };
  chrome.storage.onChanged.addListener(listener);
  return () => chrome.storage.onChanged.removeListener(listener);
}
