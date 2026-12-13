# trackingfob API 契約 (v1)

`docs/design.md` 4.4 のエンドポイントの入出力を定義する。サーバー (Go)・Android・Chrome 拡張はこの文書に従う。食い違いがあればこの文書を正とし、変更する場合はこの文書を先に直す。

## 1. 共通

| 項目 | 仕様 |
|---|---|
| ベース URL | `https://<host>/api/v1` |
| 形式 | リクエスト・レスポンスとも `application/json; charset=utf-8` (OPML のみ例外) |
| 認証 | `Authorization: Bearer <access_token>`。下表「認証」列が ○ / 管理者 のもの |
| ID | ユーザー・購読・フォルダ・フィード・招待・候補は UUID 文字列。記事 (entry) のみ整数 (JSON number, 64bit。JS の安全整数範囲内で運用) |
| 時刻 | RFC 3339 UTC 文字列 (例 `2026-12-13T05:14:36Z`) |
| null | 値が無いフィールドは `null` を返す (フィールド自体は省略しない) |
| ページング | `cursor` は不透明文字列。次ページが無ければ `next_cursor: null` |
| 部分更新 (PATCH) | フィールド省略 = 変更しない。文字列フィールドの空文字 `""` = 値を消す (null にする) |

### 1.1 エラー

```json
{"error": {"code": "unauthorized", "message": "invalid or expired token", "details": ["..."]}}
```

`details` は検証エラー時と、POST /subscriptions で複数フィードを検出した 409 の時のみ (それ以外は省略)。`code` は HTTP ステータス名の snake_case。

| ステータス | code | 主な発生条件 |
|---|---|---|
| 400 | `bad_request` | JSON 不正、不正なカーソル |
| 401 | `unauthorized` | トークン無し・不正・期限切れ、ログイン失敗 |
| 403 | `forbidden` | 管理者専用 API を一般ユーザーが呼んだ |
| 404 | `not_found` | 対象が存在しない、または他ユーザーのもの |
| 409 | `conflict` | 購読済み、フォルダ名重複、招待コード使用済み、複数フィード検出 |
| 413 | `request_entity_too_large` | OPML が 2 MiB 超 |
| 422 | `unprocessable_entity` | 入力値の検証エラー、フィードとして解析できない URL、現在のパスワード誤り、招待コードの不正・期限切れ・メール不一致 |
| 423 | `locked` | ログイン連続失敗によるアカウントロック中 |
| 429 | `too_many_requests` | レート制限、おすすめ手動更新の 1 時間制限 |
| 503 | `service_unavailable` | DB 接続不可 |

例外: 存在しないメソッドへのリクエスト (405) は JSON ではなく本文がプレーンテキストになる。

## 2. 型

### User
```json
{"id": "uuid", "email": "a@example.com", "is_admin": false,
 "discovery_enabled": true, "external_search_enabled": false, "mastodon_instance": null,
 "created_at": "..."}
```

### TokenResponse
```json
{"access_token": "jwt", "access_token_expires_at": "...",
 "refresh_token": "opaque", "refresh_token_expires_at": "...",
 "user": User}
```

### Folder
```json
{"id": "uuid", "name": "Tech", "sort_order": 0, "unread_count": 12}
```

### Subscription
```json
{"id": "uuid", "feed_id": "uuid", "feed_url": "https://.../feed", "site_url": "https://...",
 "title": "表示名 (title_override があればそれ、無ければフィードのタイトル)",
 "title_override": null, "folder_id": "uuid or null", "sort_order": 0,
 "unread_count": 3, "last_fetched_at": "... or null", "last_error": "string or null",
 "created_at": "..."}
```
`site_url` はフィードにサイト URL が無い場合 null (MenuSubscription も同じ)。

### Entry (一覧用)
```json
{"id": 123, "feed_id": "uuid", "subscription_id": "uuid", "feed_title": "購読の表示名",
 "url": "https://...", "title": "...", "author": "string or null", "summary": "プレーンテキスト or null",
 "published_at": "...", "is_read": false, "is_starred": false}
```

### EntryDetail
Entry の全フィールド + `"content_html": "サニタイズ済み HTML or null"`

### EntryState
```json
{"entry_id": 123, "is_read": true, "is_starred": false, "updated_at": "..."}
```

### Invite
```json
{"id": "uuid", "email": "string or null", "status": "active | used | expired",
 "created_at": "...", "expires_at": "...", "used_at": "... or null", "used_by_email": "string or null"}
```

### Candidate (おすすめ候補)
```json
{"id": "uuid", "feed_url": "...", "site_url": "...", "title": "...", "description": "string or null",
 "score": 0.73, "sources": ["link", "blogroll", "hn", "mastodon", "hatena"],
 "linked_by": [{"subscription_id": "uuid", "title": "..."}],
 "matched_terms": ["機械学習", "rust"],
 "sample_entries": [{"title": "...", "url": "...", "published_at": "..."}],
 "status": "new | later", "discovered_at": "..."}
```
`linked_by` は最大 3 件 (総数は返さない)。`site_url` は常に文字列。ブログロールの取得元フィード名と Mastodon のタグ名は返さない (`sources` のみ)。

### InterestTerm
```json
{"term": "機械学習", "weight": 0.42, "mode": "auto | pinned | excluded"}
```

## 3. エンドポイント

### 3.1 認証・ユーザー

| メソッド | パス | 認証 | リクエスト | 成功レスポンス |
|---|---|---|---|---|
| POST | /auth/register | - | `{"email","password","invite_code"}` | 201 TokenResponse |
| POST | /auth/login | - | `{"email","password"}` | 200 TokenResponse |
| POST | /auth/refresh | - | `{"refresh_token"}` | 200 TokenResponse (refresh_token は新しいものに置き換わる) |
| POST | /auth/logout | ○ | `{"refresh_token"}` | 204 |
| GET | /me | ○ | - | 200 User |
| PATCH | /me | ○ | `{"discovery_enabled"?, "external_search_enabled"?, "mastodon_instance"?}` (`""` で解除。ホスト名のみ) | 200 User |
| PUT | /me/password | ○ | `{"current_password","new_password"}` | 204 (全 refresh トークン失効) |

パスワードは 12〜128 文字。メールは小文字に正規化。

エラー:
- POST /auth/register: 招待コード不正・期限切れ・メール不一致は 422、使用済みは 409、メール登録済みは 409。
- PUT /me/password: 現在のパスワード誤りは 422 (401 ではない。理由: 401 はクライアントにトークン失効と解釈されるため)。
- PATCH /me: `mastodon_instance` がホスト名でなければ 422。

### 3.2 左メニュー・フォルダ・購読

| メソッド | パス | 認証 | リクエスト | 成功レスポンス |
|---|---|---|---|---|
| GET | /menu | ○ | - | 200 Menu (下記) |
| GET | /folders | ○ | - | 200 `{"items": [Folder]}` (sort_order 順) |
| POST | /folders | ○ | `{"name"}` (前後の空白を除いて 1〜100 文字。重複は 409) | 201 Folder (末尾に追加) |
| PATCH | /folders/{id} | ○ | `{"name"}` | 200 Folder |
| DELETE | /folders/{id} | ○ | - | 204 (中の購読は未分類へ) |
| PUT | /folders/order | ○ | `{"folder_ids": ["uuid", ...]}` (ユーザーの全フォルダを過不足なく) | 204 |
| PUT | /folders/{id}/subscriptions/order | ○ | `{"subscription_ids": [...]}` (そのフォルダの全購読を過不足なく)。`{id}` に `none` で未分類 | 204 |
| GET | /subscriptions | ○ | - | 200 `{"items": [Subscription]}` |
| POST | /subscriptions | ○ | `{"url", "folder_id"?, "title_override"?}` | 201 Subscription |
| PATCH | /subscriptions/{id} | ○ | `{"title_override"?, "folder_id"?}` (`folder_id: ""` で未分類へ。移動先では末尾に並ぶ) | 200 Subscription |
| DELETE | /subscriptions/{id} | ○ | - | 204 |

Menu:
```json
{"all_unread": 120, "starred_count": 8, "recommendations_new": 3,
 "folders": [{"id": "uuid", "name": "Tech", "sort_order": 0, "unread_count": 50,
              "subscriptions": [MenuSubscription]}],
 "unfiled": {"unread_count": 10, "subscriptions": [MenuSubscription]}}
```
MenuSubscription: `{"id", "feed_id", "title", "site_url", "unread_count", "has_error": bool}` (sort_order 順)

POST /subscriptions の挙動:
1. `url` を取得。フィードとして解析できればそれを購読。
2. HTML なら `<link rel="alternate">` からフィードを探す。1 件ならそれを購読。複数なら 409 で `details` にフィード URL 一覧を返す (クライアントは 1 つ選んで再送)。0 件なら 422。
3. 購読時に初回取得を行い、記事を保存してから返す (タイムアウト 30 秒)。
4. 購読済みなら 409 (`details` なし)。

409 の区別: `details` があれば複数フィード検出、無ければ購読済み。

### 3.3 記事

| メソッド | パス | 認証 | リクエスト | 成功レスポンス |
|---|---|---|---|---|
| GET | /entries | ○ | クエリ下記 | 200 `{"items": [Entry], "next_cursor": "string or null"}` |
| GET | /entries/{id} | ○ | - | 200 EntryDetail |
| PUT | /entries/state | ○ | `{"items": [{"entry_id", "is_read"?, "is_starred"?}]}` (最大 500 件) | 204 |
| POST | /entries/mark-all-read | ○ | `{"feed_id"?, "folder_id"?, "before"}` (`folder_id: "none"` で未分類。両方省略で全件。`published_at` が `before` 以下の記事が対象) | 200 `{"updated": 42}` |
| GET | /unread-count | ○ | - | 200 `{"unread": 120}` |

GET /entries のクエリ: `status=unread|starred|all` (既定 unread)、`feed_id`、`folder_id` (`none` で未分類)、`cursor`、`limit` (1〜100、既定 50)。並び順は `published_at` 降順、同時刻は `id` 降順。

### 3.4 同期

GET /sync?since=<RFC3339> (省略時は初回同期)

```json
{"server_time": "...",
 "folders": [Folder], "subscriptions": [Subscription],
 "entries": [Entry], "states": [EntryState], "has_more": false, "next_cursor": null}
```

| フィールド | 内容 |
|---|---|
| folders / subscriptions | 常に全件 (件数が少ないため) |
| entries | `since` 以降に取り込まれた記事 (初回は直近 14 日)。最大 1000 件、取り込み時刻の昇順 |
| states | `since` 以降に変更された既読・スター状態 |
| has_more / next_cursor | entries が 1000 件を超える場合 `has_more: true` と `next_cursor` を返す (それ以外は `next_cursor: null`)。クライアントは同じ `since` に `cursor=<next_cursor>` を付けて続きを取る |

クライアントは `has_more: false` を受け取った時の `server_time` を次回の `since` に保存する。`server_time` は応答時刻の 30 秒前を返す (処理中のトランザクションで書かれた行を取りこぼさないため)。そのため同じ記事・状態を 2 回受け取ることがあり、クライアントは upsert する。

### 3.5 OPML

| メソッド | パス | 認証 | リクエスト | 成功レスポンス |
|---|---|---|---|---|
| POST | /opml/import | ○ | 本文に OPML XML (`Content-Type: text/x-opml` または `application/xml`、最大 2 MiB) | 200 `{"imported": 10, "skipped": 2, "errors": ["url: reason"]}` |
| GET | /opml/export | ○ | - | 200 `text/x-opml` (フォルダを outline 階層で出力) |

インポートはフィードの初回取得を待たない (fetcher が後で取得)。OPML の outline 1 階層目のうち子を持つものをフォルダとして扱う。

### 3.6 おすすめ

| メソッド | パス | 認証 | リクエスト | 成功レスポンス |
|---|---|---|---|---|
| GET | /recommendations | ○ | クエリ `status=new|later` (既定 new) | 200 `{"items": [Candidate], "last_run_at": "... or null"}` (score 降順) |
| POST | /recommendations/{id}/subscribe | ○ | `{"folder_id"?}` | 201 Subscription |
| POST | /recommendations/{id}/dismiss | ○ | - | 204 |
| POST | /recommendations/{id}/later | ○ | - | 204 |
| POST | /recommendations/refresh | ○ | - | 202 `{"queued": true}`。直近 1 時間に実行が要求されていた (定期実行を含む) か、未完了の実行があれば 429 |
| GET | /interests | ○ | - | 200 `{"items": [InterestTerm]}` (mode=pinned → auto (weight 降順) → excluded) |
| PUT | /interests/{term} | ○ | `{"mode"}` (`{term}` は URL エンコード) | 200 InterestTerm |

手動更新は `discovery_runs` に `status=queued` の行を作るだけで、fetcher が 1 分毎に拾って実行する。

Mastodon インスタンスが 404 等を返した場合の警告は API では返さない (`discovery_runs.error` に記録するのみ)。

### 3.7 管理者

| メソッド | パス | 認証 | リクエスト | 成功レスポンス |
|---|---|---|---|---|
| GET | /admin/invites | 管理者 | - | 200 `{"items": [Invite]}` (新しい順) |
| POST | /admin/invites | 管理者 | `{"email"?}` | 201 `{"invite": Invite, "code": "平文コード (この応答でのみ返す)"}` |
| DELETE | /admin/invites/{id} | 管理者 | - | 204 (未使用のみ。使用済みは 409) |

### 3.8 その他

| メソッド | パス | 認証 | 成功レスポンス |
|---|---|---|---|
| GET | /healthz | - | 200 `{"status": "ok"}` / 503 |
| GET | /openapi.json | - | 200 OpenAPI 3.1 |
