-- name: GetFeedByURL :one
SELECT * FROM feeds WHERE url = @url;

-- name: GetFeed :one
SELECT * FROM feeds WHERE id = @id;

-- name: InsertFeed :one
-- Creates the feed row if missing and returns it either way.
WITH ins AS (
    INSERT INTO feeds (url, title, site_url)
    VALUES (@url, @title, sqlc.narg(site_url))
    ON CONFLICT (url) DO NOTHING
    RETURNING *
)
SELECT * FROM ins
UNION ALL
SELECT * FROM feeds WHERE url = @url AND NOT EXISTS (SELECT 1 FROM ins);

-- name: ClaimDueFeeds :many
-- Leases due feeds that have at least one subscriber. The lease pushes
-- next_fetch_at forward so that other workers skip them while they are fetched.
UPDATE feeds SET next_fetch_at = now() + make_interval(secs => @lease_seconds::int)
WHERE id IN (
    SELECT f.id FROM feeds f
    WHERE f.next_fetch_at <= now()
      AND EXISTS (SELECT 1 FROM subscriptions s WHERE s.feed_id = f.id)
    ORDER BY f.next_fetch_at
    LIMIT @lim
    FOR UPDATE SKIP LOCKED)
RETURNING *;

-- name: UpdateFeedFetched :exec
UPDATE feeds SET
    title = CASE WHEN @title::text <> '' THEN @title::text ELSE title END,
    site_url = COALESCE(sqlc.narg(site_url)::text, site_url),
    etag = sqlc.narg(etag),
    last_modified = sqlc.narg(last_modified),
    fetch_interval_sec = @fetch_interval_sec,
    next_fetch_at = @next_fetch_at,
    error_count = 0,
    last_error = NULL,
    last_fetched_at = now()
WHERE id = @id;

-- name: UpdateFeedNotModified :exec
UPDATE feeds SET
    next_fetch_at = @next_fetch_at,
    error_count = 0,
    last_error = NULL,
    last_fetched_at = now()
WHERE id = @id;

-- name: UpdateFeedError :exec
UPDATE feeds SET
    error_count = error_count + 1,
    last_error = @last_error,
    next_fetch_at = @next_fetch_at
WHERE id = @id;

-- name: UpdateFeedURL :execrows
-- Applies a permanent redirect unless another feed already has the new URL.
UPDATE feeds SET url = @new_url
WHERE feeds.id = @id AND NOT EXISTS (SELECT 1 FROM feeds f2 WHERE f2.url = @new_url);

-- name: UpsertEntry :execrows
INSERT INTO entries (feed_id, guid, url, title, author, content_html, summary, published_at)
VALUES (@feed_id, @guid, @url, @title, sqlc.narg(author), sqlc.narg(content_html), sqlc.narg(summary), @published_at)
ON CONFLICT (feed_id, guid) DO UPDATE SET
    url = EXCLUDED.url,
    title = EXCLUDED.title,
    author = EXCLUDED.author,
    content_html = EXCLUDED.content_html,
    summary = EXCLUDED.summary,
    fetched_at = clock_timestamp()
WHERE (entries.url, entries.title, entries.author, entries.content_html, entries.summary)
      IS DISTINCT FROM (EXCLUDED.url, EXCLUDED.title, EXCLUDED.author, EXCLUDED.content_html, EXCLUDED.summary);

-- name: DeleteOldEntries :execrows
-- Retention: drops entries older than the cutoff unless someone starred them.
DELETE FROM entries e
WHERE e.published_at < @cutoff
  AND NOT EXISTS (SELECT 1 FROM entry_states st WHERE st.entry_id = e.id AND st.starred_at IS NOT NULL);

-- name: DeleteExcessEntries :execrows
-- Retention: keeps the newest @max_per_feed entries of every feed (starred kept).
DELETE FROM entries e
USING (
    SELECT id FROM (
        SELECT x.id, row_number() OVER (PARTITION BY x.feed_id ORDER BY x.published_at DESC, x.id DESC) AS rn
        FROM entries x
    ) ranked
    WHERE ranked.rn > @max_per_feed::int
) old
WHERE e.id = old.id
  AND NOT EXISTS (SELECT 1 FROM entry_states st WHERE st.entry_id = e.id AND st.starred_at IS NOT NULL);
