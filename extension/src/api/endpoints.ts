// Typed endpoint wrappers. They only describe requests; the transport decides
// how to execute them (in UI pages it forwards to the service worker).

import type { ApiRequest } from './client';
import type {
  CandidateStatus,
  ChangePasswordRequest,
  CreateInviteResponse,
  CreateSubscriptionRequest,
  EntriesQuery,
  Entry,
  EntryDetail,
  EntryId,
  EntryStateUpdate,
  Folder,
  InterestMode,
  InterestTerm,
  Invite,
  ItemsResponse,
  MarkAllReadRequest,
  MarkAllReadResponse,
  Menu,
  OpmlImportResponse,
  Page,
  RecommendationsResponse,
  Subscription,
  UnreadCountResponse,
  UpdateMeRequest,
  UpdateSubscriptionRequest,
  User,
  Uuid,
} from './types';

export type Transport = <T>(req: ApiRequest) => Promise<T>;

const seg = (s: string): string => encodeURIComponent(s);

export function createApi(t: Transport) {
  return {
    // Users
    me: () => t<User>({ method: 'GET', path: '/me' }),
    updateMe: (body: UpdateMeRequest) => t<User>({ method: 'PATCH', path: '/me', body }),
    changePassword: (body: ChangePasswordRequest) => t<null>({ method: 'PUT', path: '/me/password', body }),

    // Menu / folders / subscriptions
    menu: () => t<Menu>({ method: 'GET', path: '/menu' }),
    folders: () => t<ItemsResponse<Folder>>({ method: 'GET', path: '/folders' }),
    createFolder: (name: string) => t<Folder>({ method: 'POST', path: '/folders', body: { name } }),
    renameFolder: (id: Uuid, name: string) => t<Folder>({ method: 'PATCH', path: `/folders/${seg(id)}`, body: { name } }),
    deleteFolder: (id: Uuid) => t<null>({ method: 'DELETE', path: `/folders/${seg(id)}` }),
    reorderFolders: (folderIds: Uuid[]) =>
      t<null>({ method: 'PUT', path: '/folders/order', body: { folder_ids: folderIds } }),
    /** folderId null = unfiled ("none"). */
    reorderSubscriptions: (folderId: Uuid | null, subscriptionIds: Uuid[]) =>
      t<null>({
        method: 'PUT',
        path: `/folders/${folderId === null ? 'none' : seg(folderId)}/subscriptions/order`,
        body: { subscription_ids: subscriptionIds },
      }),
    subscriptions: () => t<ItemsResponse<Subscription>>({ method: 'GET', path: '/subscriptions' }),
    subscribe: (body: CreateSubscriptionRequest) => t<Subscription>({ method: 'POST', path: '/subscriptions', body }),
    updateSubscription: (id: Uuid, body: UpdateSubscriptionRequest) =>
      t<Subscription>({ method: 'PATCH', path: `/subscriptions/${seg(id)}`, body }),
    unsubscribe: (id: Uuid) => t<null>({ method: 'DELETE', path: `/subscriptions/${seg(id)}` }),

    // Entries
    entries: (q: EntriesQuery) =>
      t<Page<Entry>>({
        method: 'GET',
        path: '/entries',
        query: { status: q.status, feed_id: q.feed_id, folder_id: q.folder_id, cursor: q.cursor, limit: q.limit },
      }),
    entry: (id: EntryId) => t<EntryDetail>({ method: 'GET', path: `/entries/${id}` }),
    updateEntryStates: (items: EntryStateUpdate[]) => t<null>({ method: 'PUT', path: '/entries/state', body: { items } }),
    markAllRead: (body: MarkAllReadRequest) =>
      t<MarkAllReadResponse>({ method: 'POST', path: '/entries/mark-all-read', body }),
    unreadCount: () => t<UnreadCountResponse>({ method: 'GET', path: '/unread-count' }),

    // OPML
    importOpml: (xml: string) =>
      t<OpmlImportResponse>({ method: 'POST', path: '/opml/import', rawBody: xml, contentType: 'text/x-opml' }),
    exportOpml: () => t<string>({ method: 'GET', path: '/opml/export', responseType: 'text' }),

    // Recommendations
    recommendations: (status: CandidateStatus) =>
      t<RecommendationsResponse>({ method: 'GET', path: '/recommendations', query: { status } }),
    subscribeCandidate: (id: Uuid, folderId: Uuid | null) =>
      t<Subscription>({
        method: 'POST',
        path: `/recommendations/${seg(id)}/subscribe`,
        body: folderId ? { folder_id: folderId } : {},
      }),
    dismissCandidate: (id: Uuid) => t<null>({ method: 'POST', path: `/recommendations/${seg(id)}/dismiss` }),
    laterCandidate: (id: Uuid) => t<null>({ method: 'POST', path: `/recommendations/${seg(id)}/later` }),
    refreshRecommendations: () => t<{ queued: boolean }>({ method: 'POST', path: '/recommendations/refresh' }),
    interests: () => t<ItemsResponse<InterestTerm>>({ method: 'GET', path: '/interests' }),
    setInterestMode: (term: string, mode: InterestMode) =>
      t<InterestTerm>({ method: 'PUT', path: `/interests/${seg(term)}`, body: { mode } }),

    // Admin
    invites: () => t<ItemsResponse<Invite>>({ method: 'GET', path: '/admin/invites' }),
    createInvite: (email: string | null) =>
      t<CreateInviteResponse>({ method: 'POST', path: '/admin/invites', body: email ? { email } : {} }),
    revokeInvite: (id: Uuid) => t<null>({ method: 'DELETE', path: `/admin/invites/${seg(id)}` }),
  };
}

export type Api = ReturnType<typeof createApi>;
