-- name: ListEntries :many
-- Keyset pagination ordered by published_at DESC, id DESC.
SELECT e.id, e.feed_id, s.id AS subscription_id,
       COALESCE(s.title_override, NULLIF(f.title, ''), f.url)::text AS feed_title,
       e.url, e.title, e.author, e.summary, e.published_at,
       (st.read_at IS NOT NULL)::boolean AS is_read,
       (st.starred_at IS NOT NULL)::boolean AS is_starred
FROM entries e
JOIN subscriptions s ON s.feed_id = e.feed_id AND s.user_id = @user_id
JOIN feeds f ON f.id = e.feed_id
LEFT JOIN entry_states st ON st.user_id = @user_id AND st.entry_id = e.id
WHERE (sqlc.narg(feed_id)::uuid IS NULL OR e.feed_id = sqlc.narg(feed_id)::uuid)
  AND (sqlc.narg(folder_id)::uuid IS NULL OR s.folder_id = sqlc.narg(folder_id)::uuid)
  AND (NOT @unfiled::boolean OR s.folder_id IS NULL)
  AND (@status::text = 'all'
       OR (@status::text = 'unread' AND st.read_at IS NULL)
       OR (@status::text = 'starred' AND st.starred_at IS NOT NULL))
  AND (sqlc.narg(cursor_published_at)::timestamptz IS NULL
       OR (e.published_at, e.id) < (sqlc.narg(cursor_published_at)::timestamptz, @cursor_id::bigint))
ORDER BY e.published_at DESC, e.id DESC
LIMIT @lim;

-- name: GetEntry :one
SELECT e.id, e.feed_id, s.id AS subscription_id,
       COALESCE(s.title_override, NULLIF(f.title, ''), f.url)::text AS feed_title,
       e.url, e.title, e.author, e.summary, e.content_html, e.published_at,
       (st.read_at IS NOT NULL)::boolean AS is_read,
       (st.starred_at IS NOT NULL)::boolean AS is_starred
FROM entries e
JOIN subscriptions s ON s.feed_id = e.feed_id AND s.user_id = @user_id
JOIN feeds f ON f.id = e.feed_id
LEFT JOIN entry_states st ON st.user_id = @user_id AND st.entry_id = e.id
WHERE e.id = @id;

-- name: UpsertEntryState :execrows
-- NULL for is_read / is_starred leaves that flag unchanged. Entries of feeds
-- the user does not subscribe to are ignored.
INSERT INTO entry_states (user_id, entry_id, read_at, starred_at, updated_at)
SELECT @user_id, e.id,
       CASE WHEN sqlc.narg(is_read)::boolean THEN now() END,
       CASE WHEN sqlc.narg(is_starred)::boolean THEN now() END,
       now()
FROM entries e
JOIN subscriptions s ON s.feed_id = e.feed_id AND s.user_id = @user_id
WHERE e.id = @entry_id
ON CONFLICT (user_id, entry_id) DO UPDATE SET
    read_at = CASE
        WHEN sqlc.narg(is_read)::boolean IS NULL THEN entry_states.read_at
        WHEN sqlc.narg(is_read)::boolean THEN COALESCE(entry_states.read_at, now())
        ELSE NULL END,
    starred_at = CASE
        WHEN sqlc.narg(is_starred)::boolean IS NULL THEN entry_states.starred_at
        WHEN sqlc.narg(is_starred)::boolean THEN COALESCE(entry_states.starred_at, now())
        ELSE NULL END,
    updated_at = now();

-- name: MarkAllRead :execrows
INSERT INTO entry_states (user_id, entry_id, read_at, updated_at)
SELECT @user_id, e.id, now(), now()
FROM entries e
JOIN subscriptions s ON s.feed_id = e.feed_id AND s.user_id = @user_id
WHERE e.published_at <= @before
  AND (sqlc.narg(feed_id)::uuid IS NULL OR e.feed_id = sqlc.narg(feed_id)::uuid)
  AND (sqlc.narg(folder_id)::uuid IS NULL OR s.folder_id = sqlc.narg(folder_id)::uuid)
  AND (NOT @unfiled::boolean OR s.folder_id IS NULL)
  AND NOT EXISTS (
      SELECT 1 FROM entry_states st
      WHERE st.user_id = @user_id AND st.entry_id = e.id AND st.read_at IS NOT NULL)
ON CONFLICT (user_id, entry_id) DO UPDATE SET read_at = now(), updated_at = now();

-- name: SyncEntries :many
-- Entries ingested at or after @since, in ingestion order.
SELECT e.id, e.feed_id, s.id AS subscription_id,
       COALESCE(s.title_override, NULLIF(f.title, ''), f.url)::text AS feed_title,
       e.url, e.title, e.author, e.summary, e.published_at, e.fetched_at,
       (st.read_at IS NOT NULL)::boolean AS is_read,
       (st.starred_at IS NOT NULL)::boolean AS is_starred
FROM entries e
JOIN subscriptions s ON s.feed_id = e.feed_id AND s.user_id = @user_id
JOIN feeds f ON f.id = e.feed_id
LEFT JOIN entry_states st ON st.user_id = @user_id AND st.entry_id = e.id
WHERE e.fetched_at >= @since
  AND (sqlc.narg(cursor_fetched_at)::timestamptz IS NULL
       OR (e.fetched_at, e.id) > (sqlc.narg(cursor_fetched_at)::timestamptz, @cursor_id::bigint))
ORDER BY e.fetched_at, e.id
LIMIT @lim;

-- name: SyncStates :many
SELECT st.entry_id, (st.read_at IS NOT NULL)::boolean AS is_read,
       (st.starred_at IS NOT NULL)::boolean AS is_starred, st.updated_at
FROM entry_states st
WHERE st.user_id = @user_id AND st.updated_at >= @since
ORDER BY st.updated_at, st.entry_id;

-- name: SyncStatesForRecentEntries :many
-- Initial sync: states of entries ingested since @since plus every starred entry.
SELECT st.entry_id, (st.read_at IS NOT NULL)::boolean AS is_read,
       (st.starred_at IS NOT NULL)::boolean AS is_starred, st.updated_at
FROM entry_states st
JOIN entries e ON e.id = st.entry_id
WHERE st.user_id = @user_id AND (e.fetched_at >= @since OR st.starred_at IS NOT NULL)
ORDER BY st.updated_at, st.entry_id;
