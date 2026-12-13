-- name: ListUserRecentEntries :many
-- Entries of the user's subscriptions since @since with the user's state.
SELECT e.id, e.feed_id, e.url, e.title, e.summary, e.content_html, e.published_at,
       (st.read_at IS NOT NULL)::boolean AS is_read,
       (st.starred_at IS NOT NULL)::boolean AS is_starred
FROM entries e
JOIN subscriptions s ON s.feed_id = e.feed_id AND s.user_id = @user_id
LEFT JOIN entry_states st ON st.user_id = @user_id AND st.entry_id = e.id
WHERE e.published_at >= @since
ORDER BY e.published_at DESC, e.id DESC
LIMIT @lim;

-- name: ListRecentEntryTexts :many
-- Corpus for IDF: every feed's entries since @since.
SELECT e.id, e.title, e.summary
FROM entries e
WHERE e.published_at >= @since
ORDER BY e.id DESC
LIMIT @lim;

-- name: ListInterestTerms :many
SELECT * FROM interest_terms WHERE user_id = @user_id
ORDER BY CASE mode WHEN 'pinned' THEN 0 WHEN 'auto' THEN 1 ELSE 2 END, weight DESC, term;

-- name: GetInterestTerm :one
SELECT * FROM interest_terms WHERE user_id = @user_id AND term = @term;

-- name: DeleteAutoInterestTerms :exec
DELETE FROM interest_terms WHERE user_id = @user_id AND mode = 'auto';

-- name: InsertAutoInterestTerm :exec
-- Adds an extracted term. Pinned terms get the new weight; excluded terms stay.
INSERT INTO interest_terms (user_id, term, weight, mode)
VALUES (@user_id, @term, @weight, 'auto')
ON CONFLICT (user_id, term) DO UPDATE SET weight = EXCLUDED.weight, updated_at = now()
WHERE interest_terms.mode = 'pinned';

-- name: UpsertInterestTermMode :one
INSERT INTO interest_terms (user_id, term, weight, mode)
VALUES (@user_id, @term, 0, @mode)
ON CONFLICT (user_id, term) DO UPDATE SET mode = EXCLUDED.mode, updated_at = now()
RETURNING *;

-- name: ListCandidates :many
SELECT * FROM feed_candidates
WHERE user_id = @user_id AND status = @status
ORDER BY score DESC, discovered_at DESC, id;

-- name: GetCandidate :one
SELECT * FROM feed_candidates WHERE id = @id AND user_id = @user_id;

-- name: SetCandidateStatus :execrows
UPDATE feed_candidates SET status = @status, updated_at = now()
WHERE id = @id AND user_id = @user_id;

-- name: CountNewCandidates :one
SELECT count(*)::bigint FROM feed_candidates WHERE user_id = @user_id AND status = 'new';

-- name: ListCandidateExclusions :many
-- Candidates the user dismissed or already subscribed to are never proposed again.
SELECT feed_url, site_key, status FROM feed_candidates
WHERE user_id = @user_id AND status IN ('dismissed', 'subscribed');

-- name: UpsertCandidate :exec
INSERT INTO feed_candidates (user_id, feed_url, site_url, site_key, title, description, score, sources,
                             linked_by_feed_ids, matched_terms, sample_entries, status)
VALUES (@user_id, @feed_url, @site_url, @site_key, @title, sqlc.narg(description), @score, @sources,
        @linked_by_feed_ids, @matched_terms, @sample_entries, 'new')
ON CONFLICT (user_id, feed_url) DO UPDATE SET
    site_url = EXCLUDED.site_url,
    site_key = EXCLUDED.site_key,
    title = EXCLUDED.title,
    description = EXCLUDED.description,
    score = EXCLUDED.score,
    sources = EXCLUDED.sources,
    linked_by_feed_ids = EXCLUDED.linked_by_feed_ids,
    matched_terms = EXCLUDED.matched_terms,
    sample_entries = EXCLUDED.sample_entries,
    updated_at = now()
WHERE feed_candidates.status IN ('new', 'later');

-- name: CreateDiscoveryRun :one
INSERT INTO discovery_runs (user_id, trigger, status)
VALUES (@user_id, @trigger, 'queued')
RETURNING *;

-- name: RecentDiscoveryRunExists :one
-- True when a run was requested within @since or is still pending.
SELECT EXISTS (
    SELECT 1 FROM discovery_runs
    WHERE user_id = @user_id AND (created_at >= @since OR status IN ('queued', 'running'))
)::boolean;

-- name: ScheduledRunExistsSince :one
SELECT EXISTS (
    SELECT 1 FROM discovery_runs
    WHERE user_id = @user_id AND trigger = 'schedule' AND created_at >= @since
)::boolean;

-- name: ClaimQueuedDiscoveryRun :one
UPDATE discovery_runs SET status = 'running', started_at = now()
WHERE id = (
    SELECT r.id FROM discovery_runs r
    WHERE r.status = 'queued'
    ORDER BY r.created_at
    LIMIT 1
    FOR UPDATE SKIP LOCKED)
RETURNING *;

-- name: UpdateDiscoveryRunProgress :exec
UPDATE discovery_runs SET queries = @queries, external_calls = @external_calls WHERE id = @id;

-- name: FinishDiscoveryRun :exec
UPDATE discovery_runs SET
    status = @status,
    finished_at = now(),
    queries = @queries,
    external_calls = @external_calls,
    sites_examined = @sites_examined,
    candidates_found = @candidates_found,
    error = sqlc.narg(error)
WHERE id = @id;

-- name: FailStaleDiscoveryRuns :execrows
UPDATE discovery_runs SET status = 'failed', finished_at = now(), error = 'interrupted'
WHERE status = 'running';

-- name: LastDiscoveryRunAt :one
SELECT finished_at FROM discovery_runs WHERE user_id = @user_id AND finished_at IS NOT NULL
ORDER BY finished_at DESC LIMIT 1;

-- name: ExternalCallsSince :many
SELECT external_calls FROM discovery_runs WHERE started_at >= @since;

-- name: GetSiteFeedCache :one
SELECT * FROM site_feed_cache WHERE site_key = @site_key AND checked_at >= @fresh_since;

-- name: UpsertSiteFeedCache :exec
INSERT INTO site_feed_cache (site_key, feed_url, title, checked_at)
VALUES (@site_key, sqlc.narg(feed_url), @title, now())
ON CONFLICT (site_key) DO UPDATE SET feed_url = EXCLUDED.feed_url, title = EXCLUDED.title, checked_at = now();

-- name: ListBlogrolls :many
SELECT * FROM feed_blogrolls WHERE feed_id = ANY(@feed_ids::uuid[]);

-- name: DeleteBlogroll :exec
DELETE FROM feed_blogrolls WHERE feed_id = @feed_id;

-- name: InsertBlogrollLink :exec
INSERT INTO feed_blogrolls (feed_id, site_key, url, is_feed)
VALUES (@feed_id, @site_key, @url, @is_feed)
ON CONFLICT (feed_id, site_key) DO NOTHING;

-- name: SetFeedBlogrollChecked :exec
UPDATE feeds SET blogroll_checked_at = now() WHERE id = @id;
