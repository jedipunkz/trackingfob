-- name: CreateUser :one
INSERT INTO users (email, password_hash, is_admin)
VALUES (@email, @password_hash, @is_admin)
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = @id;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = @email;

-- name: RecordLoginFailure :one
-- Increments the failure counter and locks the account once it reaches the
-- threshold. The counter restarts after a lock.
UPDATE users SET
    failed_login_count = CASE WHEN failed_login_count + 1 >= @max_failures::int THEN 0 ELSE failed_login_count + 1 END,
    locked_until = CASE WHEN failed_login_count + 1 >= @max_failures::int THEN now() + make_interval(secs => @lock_seconds::int) ELSE locked_until END,
    updated_at = now()
WHERE id = @id
RETURNING failed_login_count, locked_until;

-- name: ResetLoginFailures :exec
UPDATE users SET failed_login_count = 0, locked_until = NULL, updated_at = now()
WHERE id = @id AND (failed_login_count <> 0 OR locked_until IS NOT NULL);

-- name: UpdateUserSettings :one
UPDATE users SET
    discovery_enabled = COALESCE(sqlc.narg(discovery_enabled)::boolean, discovery_enabled),
    external_search_enabled = COALESCE(sqlc.narg(external_search_enabled)::boolean, external_search_enabled),
    mastodon_instance = CASE
        WHEN NOT @set_mastodon_instance::boolean THEN mastodon_instance
        ELSE sqlc.narg(mastodon_instance)::text
    END,
    updated_at = now()
WHERE id = @id
RETURNING *;

-- name: UpdateUserPassword :exec
UPDATE users SET password_hash = @password_hash, updated_at = now() WHERE id = @id;

-- name: CountUsers :one
SELECT count(*) FROM users;

-- name: ListDiscoveryUsers :many
SELECT id FROM users WHERE discovery_enabled ORDER BY id;

-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (user_id, family_id, token_hash, expires_at)
VALUES (@user_id, @family_id, @token_hash, @expires_at)
RETURNING *;

-- name: GetRefreshTokenForUpdate :one
SELECT * FROM refresh_tokens WHERE token_hash = @token_hash FOR UPDATE;

-- name: RevokeRefreshToken :exec
UPDATE refresh_tokens SET revoked_at = now() WHERE id = @id AND revoked_at IS NULL;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens SET revoked_at = now() WHERE family_id = @family_id AND revoked_at IS NULL;

-- name: RevokeUserRefreshTokenFamilyByHash :exec
UPDATE refresh_tokens SET revoked_at = now()
WHERE revoked_at IS NULL
  AND family_id = (SELECT rt.family_id FROM refresh_tokens rt WHERE rt.token_hash = @token_hash AND rt.user_id = @user_id);

-- name: RevokeAllUserRefreshTokens :exec
UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = @user_id AND revoked_at IS NULL;

-- name: DeleteExpiredRefreshTokens :execrows
DELETE FROM refresh_tokens WHERE expires_at < now() - interval '1 day';

-- name: CreateInvite :one
INSERT INTO invites (code_hash, email, created_by, expires_at)
VALUES (@code_hash, sqlc.narg(email), @created_by, @expires_at)
RETURNING *;

-- name: GetInviteByHashForUpdate :one
SELECT * FROM invites WHERE code_hash = @code_hash FOR UPDATE;

-- name: MarkInviteUsed :exec
UPDATE invites SET used_by = @used_by, used_at = now() WHERE id = @id;

-- name: ListInvites :many
SELECT i.id, i.email, i.expires_at, i.used_at, i.created_at, u.email AS used_by_email
FROM invites i
LEFT JOIN users u ON u.id = i.used_by
ORDER BY i.created_at DESC, i.id DESC;

-- name: GetInvite :one
SELECT i.id, i.email, i.expires_at, i.used_at, i.created_at, u.email AS used_by_email
FROM invites i
LEFT JOIN users u ON u.id = i.used_by
WHERE i.id = @id;

-- name: GetInviteForUpdate :one
SELECT * FROM invites WHERE id = @id FOR UPDATE;

-- name: DeleteInvite :exec
DELETE FROM invites WHERE id = @id;

-- name: GetUserByIDForUpdate :one
SELECT id FROM users WHERE id = @id FOR UPDATE;
