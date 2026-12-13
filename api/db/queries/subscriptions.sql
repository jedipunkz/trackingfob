-- name: ListFolders :many
SELECT * FROM folders WHERE user_id = @user_id ORDER BY sort_order, created_at, id;

-- name: GetFolder :one
SELECT * FROM folders WHERE id = @id AND user_id = @user_id;

-- name: CreateFolder :one
INSERT INTO folders (user_id, name, sort_order)
VALUES (@user_id, @name, (SELECT COALESCE(max(f.sort_order) + 1, 0) FROM folders f WHERE f.user_id = @user_id))
RETURNING *;

-- name: RenameFolder :one
UPDATE folders SET name = @name, updated_at = now()
WHERE id = @id AND user_id = @user_id
RETURNING *;

-- name: DeleteFolder :execrows
DELETE FROM folders WHERE id = @id AND user_id = @user_id;

-- name: SetFolderSortOrder :exec
UPDATE folders SET sort_order = @sort_order, updated_at = now()
WHERE id = @id AND user_id = @user_id;

-- name: ListSubscriptions :many
SELECT s.id, s.feed_id, s.folder_id, s.title_override, s.sort_order, s.created_at, s.updated_at,
       f.url AS feed_url, f.site_url, f.title AS feed_title, f.last_fetched_at, f.last_error, f.error_count
FROM subscriptions s
JOIN feeds f ON f.id = s.feed_id
LEFT JOIN folders fo ON fo.id = s.folder_id
WHERE s.user_id = @user_id
ORDER BY fo.sort_order NULLS LAST, s.folder_id, s.sort_order, s.created_at, s.id;

-- name: GetSubscription :one
SELECT s.id, s.feed_id, s.folder_id, s.title_override, s.sort_order, s.created_at, s.updated_at,
       f.url AS feed_url, f.site_url, f.title AS feed_title, f.last_fetched_at, f.last_error, f.error_count
FROM subscriptions s
JOIN feeds f ON f.id = s.feed_id
WHERE s.id = @id AND s.user_id = @user_id;

-- name: GetSubscriptionByFeed :one
SELECT id FROM subscriptions WHERE user_id = @user_id AND feed_id = @feed_id;

-- name: CreateSubscription :one
INSERT INTO subscriptions (user_id, feed_id, folder_id, title_override, sort_order)
VALUES (@user_id, @feed_id, sqlc.narg(folder_id), sqlc.narg(title_override),
        (SELECT COALESCE(max(s.sort_order) + 1, 0) FROM subscriptions s
         WHERE s.user_id = @user_id AND s.folder_id IS NOT DISTINCT FROM sqlc.narg(folder_id)))
ON CONFLICT (user_id, feed_id) DO NOTHING
RETURNING id;

-- name: UpdateSubscriptionTitle :exec
UPDATE subscriptions SET title_override = sqlc.narg(title_override), updated_at = now()
WHERE id = @id AND user_id = @user_id;

-- name: MoveSubscription :exec
-- Moves a subscription to the end of a folder (NULL = unfiled).
UPDATE subscriptions SET
    folder_id = sqlc.narg(folder_id),
    sort_order = (SELECT COALESCE(max(s.sort_order) + 1, 0) FROM subscriptions s
                  WHERE s.user_id = @user_id AND s.folder_id IS NOT DISTINCT FROM sqlc.narg(folder_id) AND s.id <> @id),
    updated_at = now()
WHERE id = @id AND user_id = @user_id;

-- name: DeleteSubscription :execrows
DELETE FROM subscriptions WHERE id = @id AND user_id = @user_id;

-- name: ListSubscriptionIDsInFolder :many
SELECT id FROM subscriptions
WHERE user_id = @user_id AND folder_id IS NOT DISTINCT FROM sqlc.narg(folder_id)
ORDER BY sort_order, created_at, id;

-- name: SetSubscriptionSortOrder :exec
UPDATE subscriptions SET sort_order = @sort_order, updated_at = now()
WHERE id = @id AND user_id = @user_id;

-- name: SubscriptionUnreadCounts :many
SELECT s.id AS subscription_id, count(e.id)::bigint AS unread
FROM subscriptions s
JOIN entries e ON e.feed_id = s.feed_id
WHERE s.user_id = @user_id
  AND NOT EXISTS (
      SELECT 1 FROM entry_states st
      WHERE st.user_id = s.user_id AND st.entry_id = e.id AND st.read_at IS NOT NULL)
GROUP BY s.id;

-- name: TotalUnreadCount :one
SELECT count(*)::bigint
FROM subscriptions s
JOIN entries e ON e.feed_id = s.feed_id
WHERE s.user_id = @user_id
  AND NOT EXISTS (
      SELECT 1 FROM entry_states st
      WHERE st.user_id = s.user_id AND st.entry_id = e.id AND st.read_at IS NOT NULL);

-- name: StarredCount :one
SELECT count(*)::bigint
FROM entry_states st
JOIN entries e ON e.id = st.entry_id
JOIN subscriptions s ON s.feed_id = e.feed_id AND s.user_id = st.user_id
WHERE st.user_id = @user_id AND st.starred_at IS NOT NULL;

-- name: ListUserFeedSites :many
-- Feeds of a user's subscriptions, used by the discovery job.
SELECT s.id AS subscription_id, f.id AS feed_id, f.url, f.site_url, COALESCE(s.title_override, NULLIF(f.title, ''), f.url)::text AS title,
       f.blogroll_checked_at
FROM subscriptions s
JOIN feeds f ON f.id = s.feed_id
WHERE s.user_id = @user_id;
