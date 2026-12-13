# trackingfob 設計書

複数ユーザー対応の RSS リーダー。Rust 製 API サーバーを中心に、Android アプリ (Kotlin) と Web 版 (Chrome 拡張) をクライアントとする。

- ステータス: Draft
- 最終更新: 2026-12-13

## 1. 目的とスコープ

### 1.1 目的

- RSS / Atom / JSON Feed を購読し、既読・スター状態を全端末で同期する。
- Android と Chrome のどちらからでも同じ購読リスト・未読状態で読める。

### 1.2 スコープ内 (MVP)

| 機能 | API | Android | Chrome 拡張 |
|---|---|---|---|
| ユーザー登録・ログイン | ○ | ○ | ○ |
| フィード購読 (URL 指定) | ○ | ○ | ○ |
| 閲覧中ページのフィード自動検出・購読 | - | - | ○ |
| フォルダ分類 | ○ | ○ | ○ |
| 記事一覧・本文表示 | ○ | ○ | ○ (サイドパネル) |
| 既読 / 未読 / スター | ○ | ○ | ○ |
| 未読数バッジ | ○ | - | ○ |
| オフライン閲覧 | - | ○ | - |
| OPML インポート / エクスポート | ○ | - | ○ |

### 1.3 スコープ外 (MVP 後に検討)

- 全文抽出 (Readability 相当)
- プッシュ通知 (FCM)
- 全文検索
- ソーシャル機能 (共有・コメント)
- iOS / Firefox 対応

## 2. 全体構成

```mermaid
flowchart LR
  subgraph Clients
    A[Android app<br/>Kotlin / Compose]
    C[Chrome extension<br/>MV3 / TypeScript]
  end
  subgraph Server
    API[api<br/>Rust / axum]
    W[fetcher worker<br/>Rust / tokio]
    DB[(PostgreSQL)]
  end
  F[(外部フィード)]

  A -- HTTPS / JSON --> API
  C -- HTTPS / JSON --> API
  API --> DB
  W --> DB
  W -- HTTP GET --> F
```

- API と fetcher は同一 Cargo workspace の別バイナリ。DB を介してのみ連携し、直接通信しない。
- フィード取得はサーバー側のみで行う。クライアントは外部フィードに直接アクセスしない (理由: 取得の重複排除、クライアントの権限最小化、既読同期の一元化)。

## 3. リポジトリ構成 (monorepo)

```
trackingfob/
├── api/                 # Rust Cargo workspace
│   ├── crates/
│   │   ├── core/        # ドメインモデル・DB アクセス (sqlx)
│   │   ├── server/      # HTTP API (axum) バイナリ
│   │   └── fetcher/     # フィード取得ワーカー バイナリ
│   ├── migrations/      # sqlx migrations
│   └── Cargo.toml
├── android/             # Gradle プロジェクト
├── extension/           # Chrome 拡張 (Vite + TypeScript)
├── openapi/             # 生成された openapi.json
├── docs/
│   └── design.md
└── compose.yaml         # ローカル開発用 (postgres + api + fetcher)
```

monorepo を選んだ理由: API スキーマ変更とクライアント修正を 1 PR で扱えるため。

## 4. API サーバー (Rust)

### 4.1 技術選定

| 用途 | 採用 | 理由 |
|---|---|---|
| HTTP フレームワーク | axum | tokio/tower エコシステムとの統合、ミドルウェアの再利用性 |
| 非同期ランタイム | tokio | axum / reqwest / sqlx の前提 |
| DB | PostgreSQL 16 | 複数ユーザー・並行書き込み・JSONB |
| DB アクセス | sqlx (コンパイル時クエリ検査) | ORM を挟まず SQL を明示できる |
| マイグレーション | sqlx migrate | sqlx と同一ツールで完結 |
| フィード解析 | feed-rs | RSS 0.9x/1.0/2.0, Atom, JSON Feed を 1 つで扱える |
| HTTP クライアント | reqwest (rustls) | OpenSSL 依存を避ける |
| HTML サニタイズ | ammonia | 記事本文の XSS 対策 |
| パスワードハッシュ | argon2 (argon2id) | 現行推奨アルゴリズム |
| JWT | jsonwebtoken | アクセストークン発行・検証 |
| OpenAPI | utoipa | ハンドラ定義からスキーマ生成、クライアント生成に利用 |
| ログ / トレース | tracing + tracing-subscriber | 構造化ログ |
| 設定 | 環境変数 (envy または figment) | 12-factor。秘密値をファイルに置かない |

### 4.2 認証

複数ユーザー前提のため、メールアドレス + パスワード認証とトークン方式を採る。

| 項目 | 仕様 |
|---|---|
| パスワード保存 | argon2id ハッシュ |
| アクセストークン | JWT (HS256 または EdDSA)、有効期限 15 分、`sub` = user_id |
| リフレッシュトークン | ランダム 256bit、DB には SHA-256 ハッシュのみ保存、有効期限 30 日、使用ごとにローテーション |
| リフレッシュトークン再利用検知 | 失効済みトークンが使われたら同一 family を全失効 |
| 署名鍵 | 環境変数 `JWT_SECRET` から読む。リポジトリに含めない |
| レート制限 | `/auth/*` に IP 単位の制限 (tower_governor) |

OAuth (Google ログイン等) は MVP 外。追加時は `user_identities` テーブルで拡張する。

### 4.3 データモデル

```mermaid
erDiagram
  users ||--o{ subscriptions : has
  users ||--o{ folders : has
  users ||--o{ entry_states : has
  users ||--o{ refresh_tokens : has
  feeds ||--o{ subscriptions : "subscribed by"
  feeds ||--o{ entries : has
  folders ||--o{ subscriptions : groups
  entries ||--o{ entry_states : "state of"
```

| テーブル | 主なカラム | 備考 |
|---|---|---|
| users | id (uuid), email (unique), password_hash, created_at | |
| refresh_tokens | id, user_id, family_id, token_hash, expires_at, revoked_at | |
| feeds | id, url (unique, 正規化済み), title, site_url, etag, last_modified, next_fetch_at, fetch_interval_sec, error_count, last_error | 全ユーザー共有。同一 URL は 1 行 |
| folders | id, user_id, name | (user_id, name) unique |
| subscriptions | id, user_id, feed_id, folder_id (nullable), title_override, created_at | (user_id, feed_id) unique |
| entries | id (bigserial), feed_id, guid, url, title, author, content_html (サニタイズ済み), summary, published_at, fetched_at | (feed_id, guid) unique |
| entry_states | user_id, entry_id, read_at, starred_at, updated_at | PK (user_id, entry_id)。行が無い = 未読・非スター |

設計判断:

- `feeds` / `entries` をユーザー間で共有する。理由: 同じフィードを複数人が購読しても取得は 1 回で済む。
- 既読状態は「既読にした行だけ持つ」方式。理由: 新着記事ごとに全購読者分の行を作らずに済む。
- 未読数は `entries` と `entry_states` の差分で計算する。性能問題が出たら `subscriptions.unread_count` のキャッシュ列を追加する (要検証)。
- 古い記事の削除: 公開から 180 日超かつスター無しの記事を日次バッチで削除 (保持期間は設定値)。

### 4.4 エンドポイント

ベースパス `/api/v1`。認証必須のものは `Authorization: Bearer <access_token>`。

| メソッド | パス | 認証 | 説明 |
|---|---|---|---|
| POST | /auth/register | - | ユーザー登録 |
| POST | /auth/login | - | ログイン。access / refresh を返す |
| POST | /auth/refresh | - | refresh トークンでローテーション |
| POST | /auth/logout | ○ | refresh トークン失効 |
| GET | /me | ○ | 自ユーザー情報 |
| GET | /subscriptions | ○ | 購読一覧 (未読数付き) |
| POST | /subscriptions | ○ | URL を購読。HTML ページ URL ならフィードを自動検出 |
| PATCH | /subscriptions/{id} | ○ | タイトル・フォルダ変更 |
| DELETE | /subscriptions/{id} | ○ | 購読解除 |
| GET | /folders | ○ | フォルダ一覧 |
| POST | /folders | ○ | フォルダ作成 |
| PATCH | /folders/{id} | ○ | フォルダ名変更 |
| DELETE | /folders/{id} | ○ | フォルダ削除 (中の購読はフォルダ無しへ) |
| GET | /entries | ○ | 記事一覧。クエリ: `feed_id`, `folder_id`, `status=unread\|starred\|all`, `cursor`, `limit` |
| GET | /entries/{id} | ○ | 記事詳細 (本文含む) |
| PUT | /entries/state | ○ | 既読・スターの一括更新 `[{entry_id, read, starred}]` |
| POST | /entries/mark-all-read | ○ | feed / folder 単位の一括既読 (`before` 時刻指定) |
| GET | /sync | ○ | `since` 以降の差分 (購読・記事・状態) を返す |
| GET | /unread-count | ○ | 合計未読数 (拡張のバッジ用、軽量) |
| POST | /opml/import | ○ | OPML 取り込み |
| GET | /opml/export | ○ | OPML 出力 |
| GET | /healthz | - | ヘルスチェック |

共通仕様:

- ページングは keyset (cursor = `published_at` + `id` を base64 化)。理由: 新着追加でページがずれない。
- エラーは `{"error": {"code": "string", "message": "string"}}` 形式。
- 時刻は RFC 3339 (UTC)。

### 4.5 同期方式

- `GET /sync?since=<server_time>` でサーバー時刻基準の差分を返し、レスポンスに次回用の `server_time` を含める。
- 状態更新の競合は `updated_at` の新しい方を採用 (last-write-wins)。理由: 既読・スターは競合しても損失が小さい。
- Android はオフライン中の操作をローカルキューに積み、復帰時に `PUT /entries/state` で送る。

### 4.6 フィード取得ワーカー (fetcher)

1. `next_fetch_at <= now()` のフィードを `SELECT ... FOR UPDATE SKIP LOCKED` で N 件取得 (複数ワーカーで並行可能にするため)。
2. 条件付き GET (`If-None-Match` / `If-Modified-Since`)。304 なら `next_fetch_at` のみ更新。
3. feed-rs で解析し、`(feed_id, guid)` で upsert。guid が無い記事は URL、URL も無ければ title+published のハッシュを guid とする。
4. 本文を ammonia でサニタイズして保存。
5. 失敗時は `error_count` を加算し、指数バックオフ (上限 24 時間)。
6. 購読者が 0 になったフィードは取得対象から外す。

取得間隔: 既定 30 分。フィードの `ttl` / 更新頻度に応じて 15 分〜6 時間で調整。

取得時の安全対策:

| 対策 | 内容 |
|---|---|
| SSRF 防止 | 名前解決後の IP がプライベート / ループバック / リンクローカル / メタデータ (169.254.169.254) なら拒否。リダイレクト先にも適用 |
| サイズ上限 | レスポンス 10 MiB で打ち切り |
| タイムアウト | 接続 10 秒 / 全体 30 秒 |
| リダイレクト | 最大 5 回。301 の場合は `feeds.url` を更新 |
| 並行数 | 全体 32、同一ホスト 2 |
| User-Agent | `trackingfob/<version> (+<プロジェクトURL>)` |

## 5. Android アプリ (Kotlin)

### 5.1 技術選定

| 用途 | 採用 | 理由 |
|---|---|---|
| UI | Jetpack Compose + Material 3 | 現行標準 |
| アーキテクチャ | MVVM + 単方向データフロー (UiState) | Compose と相性が良い |
| DI | Hilt | Android 公式推奨 |
| HTTP | Retrofit + OkHttp + kotlinx.serialization | 実績。Authenticator でトークン更新を一元化 |
| ローカル DB | Room | オフライン閲覧・未読管理 |
| ページング | Paging 3 (RemoteMediator) | Room をキャッシュにした一覧表示 |
| バックグラウンド同期 | WorkManager (PeriodicWork 30 分、ネットワーク接続時のみ) | OS の制約に従った定期実行 |
| トークン保存 | DataStore + Android Keystore で暗号化 | 平文保存を避ける |
| 本文表示 | WebView (JavaScript 無効) | サニタイズ済み HTML を表示 |
| minSdk | 26 (Android 8.0) | 要検討 |

### 5.2 モジュール構成

```
android/
├── app/                 # エントリポイント・ナビゲーション
├── core/network/        # API クライアント・認証 Interceptor
├── core/database/       # Room
├── core/data/           # Repository (network + database 統合)
├── feature/auth/        # ログイン・登録
├── feature/feeds/       # 購読一覧・フォルダ・購読追加
└── feature/reader/      # 記事一覧・記事詳細
```

### 5.3 画面

| 画面 | 内容 |
|---|---|
| ログイン / 登録 | メール・パスワード |
| 購読一覧 | フォルダ別ツリー、未読数表示 |
| 記事一覧 | 未読 / スター / すべて切替、スワイプで既読・スター |
| 記事詳細 | 本文表示、元記事をブラウザ (Custom Tabs) で開く |
| 購読追加 | URL 入力。Android の共有メニューからの URL 受け取りにも対応 |
| 設定 | 同期間隔、ログアウト、サーバー URL |

## 6. Web 版 (Chrome 拡張)

### 6.1 技術選定

| 用途 | 採用 | 理由 |
|---|---|---|
| マニフェスト | Manifest V3 | Chrome の必須要件 |
| 言語 / ビルド | TypeScript + Vite (CRXJS プラグイン) | HMR と MV3 ビルドの両立 |
| UI | Preact または React | サイドパネルの一覧 UI (要決定) |
| 状態保存 | chrome.storage.local | 拡張内で永続化 |

### 6.2 構成要素

| 要素 | 役割 |
|---|---|
| service worker | API 通信、トークン更新、`chrome.alarms` で 5 分毎に `/unread-count` を取得しバッジ更新 |
| side panel | メイン UI。購読一覧・記事一覧・記事本文 |
| popup | 未読数、閲覧中ページのフィード検出結果と「購読」ボタン |
| content script | 閲覧中ページの `<link rel="alternate" type="application/rss+xml\|atom+xml\|feed+json">` を抽出して service worker へ送る |
| options page | サーバー URL 設定、ログイン、OPML インポート / エクスポート |

### 6.3 権限

| 権限 | 用途 |
|---|---|
| `storage` | トークン・設定保存 |
| `alarms` | 未読数の定期取得 |
| `sidePanel` | サイドパネル表示 |
| `activeTab` + `scripting` | ユーザー操作時のみ閲覧中ページのフィード検出 (常駐 content script を使わない) |
| host_permissions: API サーバーの origin のみ | API 通信 |

`<all_urls>` は要求しない。理由: 権限最小化とストア審査対策。

### 6.4 セキュリティ上の注意

- `chrome.storage.local` は暗号化されない。保存するのは refresh トークンのみとし、access トークンはメモリ (service worker 変数) に置く。service worker 停止時は refresh で再取得する。
- 記事本文はサーバーでサニタイズ済みだが、拡張側でも sandbox 化した iframe で表示し、拡張の CSP で `script-src 'self'` を維持する。
- API 側の CORS は `chrome-extension://<拡張ID>` のみ許可する。

## 7. 横断的事項

### 7.1 API スキーマ共有

- utoipa で `openapi/openapi.json` を生成してコミットする。
- Android: openapi-generator (kotlin, retrofit2 + kotlinx.serialization) で生成するか手書きにするかは要決定。
- Chrome 拡張: openapi-typescript で型のみ生成。

### 7.2 セキュリティ要件まとめ

| 項目 | 対応 |
|---|---|
| XSS | 本文をサーバーで ammonia サニタイズ。クライアントでも JS 無効表示 |
| SSRF | 4.6 の IP 制限 |
| 認証情報 | 秘密値は環境変数。リポジトリにコミットしない |
| 通信 | 本番は HTTPS 必須。Android は cleartext 無効 |
| 認可 | すべてのクエリに `user_id` 条件を付け、他ユーザーのデータにアクセス不可 |
| ブルートフォース | `/auth/*` レート制限 |

### 7.3 デプロイ

- API / fetcher を同一 Dockerfile (multi-stage, distroless) で 2 バイナリをビルド。
- ローカル開発は `compose.yaml` で postgres + api + fetcher を起動。
- 本番ホスティング先は未決定 (候補: Fly.io, Cloud Run + Cloud SQL, VPS)。

### 7.4 テスト・CI (GitHub Actions)

| 対象 | ジョブ |
|---|---|
| api | `cargo fmt --check`, `cargo clippy -- -D warnings`, `cargo test` (postgres サービスコンテナ使用) |
| android | `./gradlew lint test` |
| extension | `npm run lint`, `npm run typecheck`, `npm test` (vitest) |

パスフィルタで変更のあったディレクトリのジョブのみ実行する。

## 8. マイルストーン

| # | 内容 | 完了条件 |
|---|---|---|
| M1 | API 基盤: 認証・購読・fetcher・記事一覧 | curl で登録 → 購読 → 記事取得 → 既読化ができる |
| M2 | Chrome 拡張 MVP | サイドパネルで記事を読み既読化、バッジに未読数表示、閲覧中ページから購読 |
| M3 | Android MVP | ログイン、一覧・詳細表示、既読・スター、オフライン閲覧 |
| M4 | 同期・OPML | `/sync` による差分同期、OPML 入出力 |
| M5 | 運用 | 本番デプロイ、記事保持期間バッチ、監視 |

## 9. 未決定事項

| # | 項目 | 候補 |
|---|---|---|
| 1 | 本番ホスティング | Fly.io / Cloud Run + Cloud SQL / VPS |
| 2 | 拡張の UI ライブラリ | Preact / React |
| 3 | Android API クライアント | openapi-generator / 手書き Retrofit |
| 4 | Android minSdk | 26 / 28 |
| 5 | 新規ユーザー登録の公開範囲 | 誰でも登録可 / 招待制 |
| 6 | 記事保持期間 | 180 日 (仮) |
| 7 | JWT 署名方式 | HS256 / EdDSA |
