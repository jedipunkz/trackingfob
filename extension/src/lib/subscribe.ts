// Interprets POST /subscriptions results (docs/api.md 3.2).

import type { Api } from '../api/endpoints';
import { ApiError, describeError } from '../api/errors';
import type { Subscription } from '../api/types';

export type SubscribeOutcome =
  | { kind: 'subscribed'; subscription: Subscription }
  | { kind: 'choose'; candidates: string[] }
  | { kind: 'already' }
  | { kind: 'notFeed'; message: string }
  | { kind: 'error'; message: string };

/** Detail entries of a 409 that look like feed URLs (multiple feeds found). */
export function feedCandidatesFromConflict(err: ApiError): string[] {
  return err.details.filter((d) => /^https?:\/\//i.test(d.trim())).map((d) => d.trim());
}

export async function subscribeUrl(api: Pick<Api, 'subscribe'>, url: string, folderId: string | null): Promise<SubscribeOutcome> {
  try {
    const subscription = await api.subscribe(folderId ? { url, folder_id: folderId } : { url });
    return { kind: 'subscribed', subscription };
  } catch (e) {
    if (e instanceof ApiError) {
      if (e.status === 409) {
        const candidates = feedCandidatesFromConflict(e);
        return candidates.length > 0 ? { kind: 'choose', candidates } : { kind: 'already' };
      }
      if (e.status === 422) {
        return { kind: 'notFeed', message: e.message ? `フィードが見つかりません: ${e.message}` : 'フィードが見つかりません。' };
      }
    }
    return { kind: 'error', message: describeError(e) };
  }
}
