-- +goose Up
-- Initial schema. See docs/design.md 4.3.

CREATE TABLE users (
    id                      uuid PRIMARY KEY DEFAULT uuidv7(),
    email                   text NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash           text NOT NULL,
    is_admin                boolean NOT NULL DEFAULT false,
    failed_login_count      integer NOT NULL DEFAULT 0,
    locked_until            timestamptz,
    discovery_enabled       boolean NOT NULL DEFAULT true,
    external_search_enabled boolean NOT NULL DEFAULT false,
    mastodon_instance       text,
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE invites (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    code_hash  bytea NOT NULL UNIQUE,
    email      text,
    created_by uuid REFERENCES users (id) ON DELETE SET NULL,
    expires_at timestamptz NOT NULL,
    used_by    uuid REFERENCES users (id) ON DELETE SET NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE refresh_tokens (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    family_id  uuid NOT NULL,
    token_hash bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_user_id_idx ON refresh_tokens (user_id);
CREATE INDEX refresh_tokens_family_id_idx ON refresh_tokens (family_id);
CREATE INDEX refresh_tokens_expires_at_idx ON refresh_tokens (expires_at);

CREATE TABLE feeds (
    id                  uuid PRIMARY KEY DEFAULT uuidv7(),
    url                 text NOT NULL UNIQUE,
    title               text NOT NULL DEFAULT '',
    site_url            text,
    etag                text,
    last_modified       text,
    next_fetch_at       timestamptz NOT NULL DEFAULT now(),
    fetch_interval_sec  integer NOT NULL DEFAULT 1800,
    error_count         integer NOT NULL DEFAULT 0,
    last_error          text,
    last_fetched_at     timestamptz,
    blogroll_checked_at timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX feeds_next_fetch_at_idx ON feeds (next_fetch_at);

CREATE TABLE folders (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       text NOT NULL,
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, name)
);

CREATE TABLE subscriptions (
    id             uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    feed_id        uuid NOT NULL REFERENCES feeds (id) ON DELETE CASCADE,
    folder_id      uuid REFERENCES folders (id) ON DELETE SET NULL,
    title_override text,
    sort_order     integer NOT NULL DEFAULT 0,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, feed_id)
);
CREATE INDEX subscriptions_feed_id_idx ON subscriptions (feed_id);
CREATE INDEX subscriptions_user_folder_idx ON subscriptions (user_id, folder_id, sort_order);

CREATE TABLE entries (
    id           bigserial PRIMARY KEY,
    feed_id      uuid NOT NULL REFERENCES feeds (id) ON DELETE CASCADE,
    guid         text NOT NULL,
    url          text NOT NULL DEFAULT '',
    title        text NOT NULL DEFAULT '',
    author       text,
    content_html text,
    summary      text,
    -- Publication time, or the first fetch time when the feed has none.
    published_at timestamptz NOT NULL,
    -- Time the entry was ingested or last changed. GET /sync is based on it.
    fetched_at   timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (feed_id, guid)
);
-- Keyset pagination of GET /entries per feed and retention per feed.
CREATE INDEX entries_feed_published_idx ON entries (feed_id, published_at DESC, id DESC);
-- GET /sync (ingestion order) and retention by age.
CREATE INDEX entries_feed_fetched_idx ON entries (feed_id, fetched_at, id);
CREATE INDEX entries_published_at_idx ON entries (published_at);

CREATE TABLE entry_states (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    entry_id   bigint NOT NULL REFERENCES entries (id) ON DELETE CASCADE,
    read_at    timestamptz,
    starred_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, entry_id)
);
CREATE INDEX entry_states_user_updated_idx ON entry_states (user_id, updated_at);
CREATE INDEX entry_states_starred_idx ON entry_states (entry_id) WHERE starred_at IS NOT NULL;
CREATE INDEX entry_states_user_starred_idx ON entry_states (user_id) WHERE starred_at IS NOT NULL;

CREATE TABLE interest_terms (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    term       text NOT NULL,
    weight     double precision NOT NULL DEFAULT 0,
    mode       text NOT NULL DEFAULT 'auto' CHECK (mode IN ('auto', 'pinned', 'excluded')),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, term)
);

CREATE TABLE feed_candidates (
    id                 uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id            uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    feed_url           text NOT NULL,
    site_url           text NOT NULL DEFAULT '',
    site_key           text NOT NULL DEFAULT '',
    title              text NOT NULL DEFAULT '',
    description        text,
    score              double precision NOT NULL DEFAULT 0,
    sources            text[] NOT NULL DEFAULT '{}',
    linked_by_feed_ids uuid[] NOT NULL DEFAULT '{}',
    matched_terms      text[] NOT NULL DEFAULT '{}',
    sample_entries     jsonb NOT NULL DEFAULT '[]',
    status             text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'later', 'subscribed', 'dismissed')),
    discovered_at      timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, feed_url)
);
CREATE INDEX feed_candidates_user_status_idx ON feed_candidates (user_id, status, score DESC);

CREATE TABLE discovery_runs (
    id               uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at       timestamptz NOT NULL DEFAULT now(),
    started_at       timestamptz,
    finished_at      timestamptz,
    trigger          text NOT NULL CHECK (trigger IN ('schedule', 'manual')),
    queries          text[] NOT NULL DEFAULT '{}',
    external_calls   jsonb NOT NULL DEFAULT '{}',
    sites_examined   integer NOT NULL DEFAULT 0,
    candidates_found integer NOT NULL DEFAULT 0,
    status           text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    error            text
);
CREATE INDEX discovery_runs_user_created_idx ON discovery_runs (user_id, created_at DESC);
CREATE INDEX discovery_runs_queued_idx ON discovery_runs (created_at) WHERE status = 'queued';
CREATE INDEX discovery_runs_started_idx ON discovery_runs (started_at);

CREATE TABLE site_feed_cache (
    site_key   text PRIMARY KEY,
    feed_url   text,
    title      text NOT NULL DEFAULT '',
    checked_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE feed_blogrolls (
    feed_id    uuid NOT NULL REFERENCES feeds (id) ON DELETE CASCADE,
    site_key   text NOT NULL,
    url        text NOT NULL,
    -- true when url is a feed URL taken from an OPML blogroll.
    is_feed    boolean NOT NULL DEFAULT false,
    fetched_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (feed_id, site_key)
);

-- +goose Down
DROP TABLE feed_blogrolls;
DROP TABLE site_feed_cache;
DROP TABLE discovery_runs;
DROP TABLE feed_candidates;
DROP TABLE interest_terms;
DROP TABLE entry_states;
DROP TABLE entries;
DROP TABLE subscriptions;
DROP TABLE folders;
DROP TABLE feeds;
DROP TABLE refresh_tokens;
DROP TABLE invites;
DROP TABLE users;
