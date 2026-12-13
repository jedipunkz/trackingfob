// Hand-written types for the trackingfob API v1 (see docs/api.md).
// Fields that the server may return as null are typed `T | null`.

/** RFC 3339 UTC timestamp string, e.g. "2026-12-13T05:14:36Z". */
export type Timestamp = string;
/** UUID string. */
export type Uuid = string;
/** Entry IDs are 64-bit integers kept within the JS safe integer range. */
export type EntryId = number;

export interface ApiErrorBody {
  error: {
    code: string;
    message: string;
    details?: string[] | null;
  };
}

// ---- Users / auth ----

export interface User {
  id: Uuid;
  email: string;
  is_admin: boolean;
  discovery_enabled: boolean;
  external_search_enabled: boolean;
  mastodon_instance: string | null;
  created_at: Timestamp;
}

export interface TokenResponse {
  access_token: string;
  access_token_expires_at: Timestamp;
  refresh_token: string;
  refresh_token_expires_at: Timestamp;
  user: User;
}

export interface RegisterRequest {
  email: string;
  password: string;
  invite_code: string;
}

export interface LoginRequest {
  email: string;
  password: string;
}

export interface RefreshRequest {
  refresh_token: string;
}

/** PATCH /me. Omitted = unchanged. mastodon_instance "" clears the value. */
export interface UpdateMeRequest {
  discovery_enabled?: boolean;
  external_search_enabled?: boolean;
  mastodon_instance?: string;
}

export interface ChangePasswordRequest {
  current_password: string;
  new_password: string;
}

export const PASSWORD_MIN_LENGTH = 12;
export const PASSWORD_MAX_LENGTH = 128;

// ---- Folders / subscriptions / menu ----

export interface Folder {
  id: Uuid;
  name: string;
  sort_order: number;
  unread_count: number;
}

export interface Subscription {
  id: Uuid;
  feed_id: Uuid;
  feed_url: string;
  site_url: string | null;
  title: string;
  title_override: string | null;
  folder_id: Uuid | null;
  sort_order: number;
  unread_count: number;
  last_fetched_at: Timestamp | null;
  last_error: string | null;
  created_at: Timestamp;
}

export interface MenuSubscription {
  id: Uuid;
  feed_id: Uuid;
  title: string;
  site_url: string | null;
  unread_count: number;
  has_error: boolean;
}

export interface MenuFolder {
  id: Uuid;
  name: string;
  sort_order: number;
  unread_count: number;
  subscriptions: MenuSubscription[];
}

export interface Menu {
  all_unread: number;
  starred_count: number;
  recommendations_new: number;
  folders: MenuFolder[];
  unfiled: {
    unread_count: number;
    subscriptions: MenuSubscription[];
  };
}

export interface CreateFolderRequest {
  name: string;
}

export interface FolderOrderRequest {
  folder_ids: Uuid[];
}

export interface SubscriptionOrderRequest {
  subscription_ids: Uuid[];
}

export interface CreateSubscriptionRequest {
  url: string;
  folder_id?: Uuid;
  title_override?: string;
}

/** PATCH /subscriptions/{id}. folder_id "" moves to unfiled; title_override "" clears it. */
export interface UpdateSubscriptionRequest {
  title_override?: string;
  folder_id?: string;
}

export interface ItemsResponse<T> {
  items: T[];
}

// ---- Entries ----

export type EntryStatusFilter = 'unread' | 'starred' | 'all';

export interface Entry {
  id: EntryId;
  feed_id: Uuid;
  subscription_id: Uuid;
  feed_title: string;
  url: string;
  title: string;
  author: string | null;
  summary: string | null;
  published_at: Timestamp;
  is_read: boolean;
  is_starred: boolean;
}

export interface EntryDetail extends Entry {
  content_html: string | null;
}

export interface EntryState {
  entry_id: EntryId;
  is_read: boolean;
  is_starred: boolean;
  updated_at: Timestamp;
}

export interface EntriesQuery {
  status?: EntryStatusFilter;
  feed_id?: Uuid;
  /** A folder UUID or "none" for unfiled. */
  folder_id?: string;
  cursor?: string;
  limit?: number;
}

export interface Page<T> {
  items: T[];
  next_cursor: string | null;
}

export interface EntryStateUpdate {
  entry_id: EntryId;
  is_read?: boolean;
  is_starred?: boolean;
}

export interface UpdateEntryStatesRequest {
  items: EntryStateUpdate[];
}

export const ENTRY_STATE_BATCH_MAX = 500;

export interface MarkAllReadRequest {
  feed_id?: Uuid;
  /** A folder UUID or "none" for unfiled. */
  folder_id?: string;
  before: Timestamp;
}

export interface MarkAllReadResponse {
  updated: number;
}

export interface UnreadCountResponse {
  unread: number;
}

// ---- OPML ----

export interface OpmlImportResponse {
  imported: number;
  skipped: number;
  errors: string[];
}

export const OPML_MAX_BYTES = 2 * 1024 * 1024;

// ---- Recommendations ----

export type CandidateSource = 'link' | 'blogroll' | 'hn' | 'mastodon' | 'hatena';
export type CandidateStatus = 'new' | 'later';

export interface CandidateSampleEntry {
  title: string;
  url: string;
  published_at: Timestamp;
}

export interface Candidate {
  id: Uuid;
  feed_url: string;
  site_url: string;
  title: string;
  description: string | null;
  score: number;
  sources: CandidateSource[];
  linked_by: { subscription_id: Uuid; title: string }[];
  matched_terms: string[];
  sample_entries: CandidateSampleEntry[];
  status: CandidateStatus;
  discovered_at: Timestamp;
}

export interface RecommendationsResponse {
  items: Candidate[];
  last_run_at: Timestamp | null;
}

export interface SubscribeCandidateRequest {
  folder_id?: Uuid;
}

export type InterestMode = 'auto' | 'pinned' | 'excluded';

export interface InterestTerm {
  term: string;
  weight: number;
  mode: InterestMode;
}

// ---- Admin ----

export type InviteStatus = 'active' | 'used' | 'expired';

export interface Invite {
  id: Uuid;
  email: string | null;
  status: InviteStatus;
  created_at: Timestamp;
  expires_at: Timestamp;
  used_at: Timestamp | null;
  used_by_email: string | null;
}

export interface CreateInviteRequest {
  email?: string;
}

export interface CreateInviteResponse {
  invite: Invite;
  code: string;
}
