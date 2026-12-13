# trackingfob 設計書

複数ユーザー対応の RSS リーダー。Go 製 API サーバーを中心に、Android アプリ (Kotlin) と Web 版 (Chrome 拡張) をクライアントとする。

- ステータス: Draft
- 最終更新: 2026-12-13 (v5: 技術調査に基づきバージョン・ライブラリを更新)

## 1. 目的とスコープ

### 1.1 目的

- RSS / Atom / JSON Feed を購読し、既読・スター状態を全端末で同期する。
- Android と Chrome のどちらからでも同じ購読リスト・未読状態で読める。

### 1.2 スコープ内 (MVP)

| 機能 | API | Android | Chrome 拡張 |
|---|---|---|---|
| ユーザー登録 (招待制)・ログイン | ○ | ○ | ○ |
| 招待コード発行 (管理者) | ○ | - | ○ |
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
  subgraph Server[自宅サーバー / docker compose]
    API[api<br/>Go / net/http + huma]
    P[caddy<br/>TLS 終端]
    W[fetcher worker<br/>Go]
    DB[(PostgreSQL)]
  end
  F[(外部フィード)]

  A -- HTTPS / JSON --> P
  C -- HTTPS / JSON --> P
  P -- HTTP --> API
  API --> DB
  W --> DB
  W -- HTTP GET --> F
```

- API と fetcher は同一 Go モジュールの別バイナリ。DB を介してのみ連携し、直接通信しない。
- 本番は自宅サーバー上の docker compose で caddy / api / fetcher / postgres を管理する (7.3)。
- フィード取得はサーバー側のみで行う。クライアントは外部フィードに直接アクセスしない (理由: 取得の重複排除、クライアントの権限最小化、既読同期の一元化)。

## 3. リポジトリ構成 (monorepo)

```
trackingfob/
├── api/                 # Go モジュール
│   ├── cmd/
│   │   ├── server/      # HTTP API バイナリ (trackingfob-server)
│   │   └── fetcher/     # フィード取得ワーカー バイナリ (trackingfob-fetcher)
│   ├── internal/
│   │   ├── auth/        # パスワード・JWT・招待コード
│   │   ├── config/      # 環境変数・secrets 読み込み
│   │   ├── db/          # sqlc 生成コード
│   │   ├── httpapi/     # huma ハンドラ・ミドルウェア
│   │   ├── feed/        # 取得・解析・サニタイズ
│   │   └── retention/   # 記事保持バッチ
│   ├── db/
│   │   ├── migrations/  # goose SQL マイグレーション (バイナリに embed)
│   │   └── queries/     # sqlc 用 SQL
│   ├── sqlc.yaml
│   └── go.mod
├── android/             # Gradle プロジェクト
├── extension/           # Chrome 拡張 (WXT + Svelte 5 + TypeScript)
├── openapi/             # 生成された openapi.json
├── docs/
│   └── design.md
├── compose.yaml         # 本番 (自宅サーバー): postgres + api + fetcher
├── compose.dev.yaml     # ローカル開発用の差分 (ポート公開・ログレベル等)
├── deploy/
│   └── Caddyfile        # TLS 終端・リバースプロキシ設定
└── secrets/             # Docker secrets 実体置き場。.gitignore 対象、コミットしない
```

monorepo を選んだ理由: API スキーマ変更とクライアント修正を 1 PR で扱えるため。

## 4. API サーバー (Go)

### 4.1 技術選定

| 用途 | 採用 | 理由 |
|---|---|---|
| Go バージョン | 1.27 (`go.mod` の `go` / `toolchain` で固定) | ビルド環境差をなくす。1.27 で標準入りした `encoding/json/v2` と `uuid` を使い外部依存を減らす |
| JSON | 標準 `encoding/json/v2` | 1.27 で正式化。v1 より厳密で高速 |
| HTTP サーバー | 標準 `net/http` (ServeMux のパスパターン) | 外部フレームワーク不要。依存を減らす |
| API 定義 / OpenAPI | huma v2 (net/http アダプタ) | Go の型からリクエスト検証と OpenAPI 3.1 を生成できる (コード起点) |
| DB | PostgreSQL 19 | 複数ユーザー・並行書き込み・JSONB。メジャー更新には dump/restore が必要なため、開始時点で最新にして将来の移行回数を減らす |
| DB ドライバ | pgx v5 (pgxpool) | PostgreSQL 専用で高機能・高速 |
| クエリ | sqlc | SQL を書いて型付き Go コードを生成。ORM を挟まず、SQL の誤りを生成時に検出 |
| マイグレーション | goose (SQL ファイルを `embed` でバイナリに同梱) | 起動時に適用でき、イメージに SQL ファイルを別途置かなくて済む |
| フィード解析 | gofeed | RSS 0.9x/1.0/2.0, Atom, JSON Feed を 1 つで扱える |
| HTTP クライアント | 標準 `net/http` + `net.Dialer.Control` で接続先 IP 検査 | SSRF 対策を接続時点で行える (4.6) |
| HTML サニタイズ | bluemonday (UGCPolicy を基に調整) | 記事本文の XSS 対策 |
| パスワードハッシュ | `golang.org/x/crypto/argon2` (argon2id) | 現行推奨アルゴリズム |
| JWT | golang-jwt/jwt v5 (EdDSA / Ed25519) | アクセストークン発行・検証 |
| レート制限 | `golang.org/x/time/rate` (IP・アカウント単位のトークンバケット) | 単一プロセスで足りるため外部ストア不要 |
| ログ | 標準 `log/slog` (JSON 出力) | 標準ライブラリで構造化ログ |
| 静的解析 | golangci-lint (govet, staticcheck, errcheck, gosec 等) | 型の弱さを解析で補う |
| 設定 | 環境変数 (caarlos0/env) | 通常設定は環境変数。秘密値は Docker secrets のファイルを `*_FILE` 環境変数でパス指定して読む (環境変数に秘密値を直接入れない: `docker inspect` で見えるため) |

### 4.2 認証

複数ユーザー前提のため、メールアドレス + パスワード認証とトークン方式を採る。登録は招待制 (4.2.1)。

| 項目 | 仕様 |
|---|---|
| パスワード保存 | argon2id (m=19 MiB, t=2, p=1 以上。OWASP 推奨値) |
| パスワード要件 | 12 文字以上。上限 128 文字 (argon2 への巨大入力による DoS 防止) |
| アクセストークン | JWT、署名 EdDSA (Ed25519)、有効期限 15 分、claims: `sub`=user_id, `iat`, `exp`, `jti`, `kid` |
| 署名方式の選定理由 | EdDSA を採用。HS256 は共有秘密が弱いとオフライン総当たりで破られる。Ed25519 は鍵長が固定で強度が鍵の作り方に依存せず、`alg` 取り違え攻撃も `alg` 固定検証で防ぐ |
| 署名鍵 | Ed25519 秘密鍵 (PEM) を Docker secret `jwt_signing_key` で渡す。`kid` で複数鍵を併存させ、鍵ローテーション時は旧鍵を検証専用で 15 分残す |
| 検証 | `alg=EdDSA` 以外は拒否、`exp` 必須、時刻ずれ許容 30 秒 |
| リフレッシュトークン | ランダム 256bit (OS 乱数)、DB には SHA-256 ハッシュのみ保存、有効期限 30 日、使用ごとにローテーション |
| リフレッシュトークン再利用検知 | 失効済みトークンが使われたら同一 family を全失効 (盗用検知) |
| パスワード変更時 | そのユーザーの refresh トークンを全失効 |
| ログイン失敗時の応答 | メール不存在とパスワード誤りを同じエラー・同等の処理時間で返す (ユーザー列挙防止) |
| レート制限 | `/auth/*` に IP 単位 (10 回/分) + アカウント単位 (連続 10 回失敗で 15 分ロック) |
| クライアント IP の判定 | caddy が付与する `X-Forwarded-For` の右端を使う。接続元が caddy コンテナ以外なら `X-Forwarded-For` を無視する (偽装ヘッダでレート制限を回避させないため) |

OAuth (Google ログイン等) は MVP 外。追加時は `user_identities` テーブルで拡張する。

#### 4.2.1 招待制

| 項目 | 仕様 |
|---|---|
| 発行者 | `users.is_admin = true` のユーザーのみ |
| 初代管理者 | サーバー CLI で作成: `docker compose exec api trackingfob-server admin create --email <email>` (パスワードは対話入力) |
| 招待コード | ランダム 128bit を base32 化。DB には SHA-256 ハッシュのみ保存 |
| 有効期限 | 発行から 7 日 |
| 利用回数 | 1 回 (使用時に `used_by`, `used_at` を記録) |
| メール拘束 | 発行時に email を指定した場合、その email でのみ登録可 (任意) |
| 失効 | 管理者が未使用コードを削除可能 |
| 登録時の検証 | 招待コードの検証とユーザー作成を同一トランザクションで行い、同一コードの二重使用を防ぐ (`SELECT ... FOR UPDATE`) |

### 4.3 データモデル

```mermaid
erDiagram
  users ||--o{ subscriptions : has
  users ||--o{ folders : has
  users ||--o{ entry_states : has
  users ||--o{ refresh_tokens : has
  users ||--o{ invites : issues
  feeds ||--o{ subscriptions : "subscribed by"
  feeds ||--o{ entries : has
  folders ||--o{ subscriptions : groups
  entries ||--o{ entry_states : "state of"
```

| テーブル | 主なカラム | 備考 |
|---|---|---|
| users | id (uuid), email (unique, 小文字正規化), password_hash, is_admin, failed_login_count, locked_until, created_at | |
| invites | id, code_hash (unique), email (nullable), created_by, expires_at, used_by (nullable), used_at (nullable), created_at | |
| refresh_tokens | id, user_id, family_id, token_hash, expires_at, revoked_at | |
| feeds | id, url (unique, 正規化済み), title, site_url, etag, last_modified, next_fetch_at, fetch_interval_sec, error_count, last_error | 全ユーザー共有。同一 URL は 1 行 |
| folders | id, user_id, name | (user_id, name) unique |
| subscriptions | id, user_id, feed_id, folder_id (nullable), title_override, created_at | (user_id, feed_id) unique |
| entries | id (bigserial), feed_id, guid, url, title, author, content_html (サニタイズ済み), summary, published_at, fetched_at | (feed_id, guid) unique |
| entry_states | user_id, entry_id, read_at, starred_at, updated_at | PK (user_id, entry_id)。行が無い = 未読・非スター |

設計判断:

- `entries` 以外の id は UUIDv7 を DB 側で生成する (`DEFAULT uuidv7()`、PostgreSQL 18 以降)。理由: 時刻順に並ぶため B-tree インデックスの断片化が少ない。`entries` は keyset ページングの tie-breaker に使うため bigserial のまま。
- `feeds` / `entries` をユーザー間で共有する。理由: 同じフィードを複数人が購読しても取得は 1 回で済む。
- 既読状態は「既読にした行だけ持つ」方式。理由: 新着記事ごとに全購読者分の行を作らずに済む。
- 未読数は `entries` と `entry_states` の差分で計算する。性能問題が出たら `subscriptions.unread_count` のキャッシュ列を追加する (要検証)。
- 古い記事の削除: 4.3.1 の保持ポリシーに従い日次バッチで削除。

#### 4.3.1 記事保持ポリシー

| 条件 | 扱い |
|---|---|
| いずれかのユーザーがスター | 無期限保持 |
| 公開日時 (無ければ取得日時) から 180 日超 | 削除 (未読でも削除) |
| 同一フィード内で新しい順 2,000 件より後 | 削除 |
| 取り込み時に公開日時が 180 日より前 | 保存しない (削除済み記事がフィード XML に残っていても未読として復活させないため) |

選定理由:

- 180 日: 半年以上前の未読は読まれない前提。自宅サーバーのディスク使用量を抑える。
- 2,000 件上限: 1 日数百件出す高頻度フィードで 180 日分が溜まるのを防ぐ。
- 値は環境変数 `RETENTION_DAYS`, `RETENTION_MAX_PER_FEED` で変更可能にする。
- バッチは fetcher 内で 1 日 1 回 (03:00 JST) 実行。

### 4.4 エンドポイント

ベースパス `/api/v1`。認証必須のものは `Authorization: Bearer <access_token>`。

| メソッド | パス | 認証 | 説明 |
|---|---|---|---|
| POST | /auth/register | - | ユーザー登録。`invite_code` 必須 |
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
| GET | /admin/invites | 管理者 | 招待コード一覧 (コード本体は返さない) |
| POST | /admin/invites | 管理者 | 招待コード発行。平文コードはこの応答でのみ返す |
| DELETE | /admin/invites/{id} | 管理者 | 未使用コードの失効 |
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
3. gofeed で解析し、`(feed_id, guid)` で upsert。guid が無い記事は URL、URL も無ければ title+published のハッシュを guid とする。
4. 本文を bluemonday でサニタイズして保存。
5. 失敗時は `error_count` を加算し、指数バックオフ (上限 24 時間)。
6. 購読者が 0 になったフィードは取得対象から外す。

取得間隔: 既定 30 分。フィードの `ttl` / 更新頻度に応じて 15 分〜6 時間で調整。

取得時の安全対策:

| 対策 | 内容 |
|---|---|
| SSRF 防止 | `net.Dialer.Control` で接続直前の IP を検査し、プライベート / ループバック / リンクローカル / メタデータ (169.254.169.254) なら拒否。接続時点で検査するため DNS 再バインドとリダイレクト先にも効く |
| サイズ上限 | レスポンス 10 MiB で打ち切り |
| タイムアウト | 接続 10 秒 / 全体 30 秒 |
| リダイレクト | 最大 5 回。301 の場合は `feeds.url` を更新 |
| 並行数 | 全体 32、同一ホスト 2 (goroutine + セマフォ) |
| User-Agent | `trackingfob/<version> (+<プロジェクトURL>)` |

## 5. Android アプリ (Kotlin)

### 5.1 技術選定

| 用途 | 採用 | 理由 |
|---|---|---|
| UI | Jetpack Compose + Material 3 | 現行標準 |
| アーキテクチャ | MVVM + 単方向データフロー (UiState) | Compose と相性が良い |
| DI | Hilt | Android 公式推奨 |
| HTTP | Retrofit + OkHttp + kotlinx.serialization | 実績。API クライアントは手書き (5.4) |
| ローカル DB | Room 3 (`androidx.room3`) | オフライン閲覧・未読管理。Room 2 は保守モードのため新規は 3 系 |
| ページング | Paging 3 (RemoteMediator) | Room をキャッシュにした一覧表示。Room 3 との連携方法は要検証 (M3 着手時に確認) |
| バックグラウンド同期 | WorkManager (PeriodicWork 30 分、ネットワーク接続時のみ) | OS の制約に従った定期実行 |
| トークン保存 | DataStore + Android Keystore で暗号化 | 平文保存を避ける |
| 本文表示 | WebView (JavaScript 無効) | サニタイズ済み HTML を表示 |
| minSdk / targetSdk / compileSdk | 37 / 37 / 37 (Android 17) | 対象端末 Galaxy Z Fold8 のみのため古い OS 対応を切る。Fold8 は Android 17 (One UI 9) で出荷 |
| ビルド | Kotlin 2.4.20 + Android Gradle Plugin 9 | AGP 9 は Kotlin コンパイルを内蔵し、Kotlin Android プラグインの設定が不要 |
| 画面遷移 | Navigation 3 (1.1 以降) | 2025-11 に stable。Scenes API で 1 ペイン / 2 ペインを同じバックスタックで扱える。Google が Navigation Compose からの移行を推奨 |
| 大画面対応 | Navigation 3 の list-detail Scene + Material 3 Adaptive (`WindowSizeClass`) | 折りたたみ時 1 ペイン、展開時 2 ペイン。targetSdk 37 では幅 600dp 以上で画面向き・リサイズ制限のオプトアウトが無くなるため最初から可変レイアウトにする |

### 5.2 モジュール構成

```
android/
├── app/                 # エントリポイント・Navigation 3 のバックスタックと Scene 定義
├── core/network/        # API クライアント (手書き)・認証 Interceptor / Authenticator
├── core/database/       # Room 3
├── core/data/           # Repository (network + database 統合)
├── feature/auth/        # ログイン・登録
├── feature/feeds/       # 購読一覧・フォルダ・購読追加
└── feature/reader/      # 記事一覧・記事詳細
```

### 5.3 画面

| 画面 | 内容 |
|---|---|
| ログイン / 登録 | メール・パスワード。登録時は招待コード入力 |
| 購読一覧 | フォルダ別ツリー、未読数表示 |
| 記事一覧 | 未読 / スター / すべて切替、スワイプで既読・スター |
| 記事詳細 | 本文表示、元記事をブラウザ (Custom Tabs) で開く |
| 購読追加 | URL 入力。Android の共有メニューからの URL 受け取りにも対応 |
| 設定 | 同期間隔、ログアウト、サーバー URL |
| 招待管理 (管理者のみ) | 招待コード発行・一覧・失効 |

画面配置 (Fold8):

| 状態 | レイアウト |
|---|---|
| 折りたたみ (カバー画面) | 1 ペイン: 購読一覧 → 記事一覧 → 記事詳細 を画面遷移 |
| 展開 (メイン画面) | 2 ペイン: 左に記事一覧 (上部に購読・フォルダ選択)、右に記事詳細 |
| 開閉時 | 選択中の記事とスクロール位置を保持 (`rememberSaveable` + ViewModel) |

### 5.4 API クライアント (手書き)

openapi-generator を使わず手書きする。理由: 生成コードは依存が多く読みにくい。エンドポイント数が 20 程度で手書きの負担が小さい。

構成:

| ファイル (core/network) | 役割 |
|---|---|
| `TrackingfobApi.kt` | Retrofit interface。全エンドポイントを `suspend fun` で定義 |
| `dto/*.kt` | `@Serializable` のリクエスト / レスポンス DTO。`openapi/openapi.json` を参照して手で書く |
| `AuthInterceptor.kt` | access トークンを `Authorization` ヘッダに付与 |
| `TokenAuthenticator.kt` | 401 受信時に `/auth/refresh` を呼び再試行。`Mutex` で同時更新を 1 回にまとめる。refresh 失敗時はログアウト状態へ遷移 |
| `TokenStore.kt` | DataStore + Keystore (AES-GCM) で refresh トークン保存。access トークンはメモリのみ |
| `ApiResult.kt` | `sealed interface ApiResult<T> { Success, HttpError(code, errorBody), NetworkError }`。例外を Repository 層に漏らさない |
| `NetworkModule.kt` | Hilt で OkHttp / Retrofit / Json を提供。ベース URL は設定画面の値を使用 |

interface の例:

```kotlin
interface TrackingfobApi {
    @POST("api/v1/auth/login")
    suspend fun login(@Body body: LoginRequest): TokenResponse

    @GET("api/v1/entries")
    suspend fun entries(
        @Query("status") status: EntryStatus,
        @Query("feed_id") feedId: String? = null,
        @Query("folder_id") folderId: String? = null,
        @Query("cursor") cursor: String? = null,
        @Query("limit") limit: Int = 50,
    ): EntryPage

    @PUT("api/v1/entries/state")
    suspend fun updateStates(@Body body: List<EntryStateUpdate>)
}
```

OkHttp 設定:

| 項目 | 値 |
|---|---|
| タイムアウト | 接続 10 秒 / 読み取り 30 秒 |
| TLS | システムの CA を使用。`network_security_config` で cleartext 禁止 |
| ログ | debug ビルドのみ HttpLoggingInterceptor (Authorization ヘッダは redact) |

テスト: MockWebServer で各エンドポイントのシリアライズ、401 → refresh → 再試行、refresh 同時発生時に 1 回だけ呼ばれることを検証する。DTO と API の乖離は、api 側の統合テストで生成した実レスポンス JSON を fixture として Android の単体テストでデシリアライズして検出する。

## 6. Web 版 (Chrome 拡張)

### 6.1 技術選定

| 用途 | 採用 | 理由 |
|---|---|---|
| マニフェスト | Manifest V3 | Chrome の必須要件 |
| 言語 / ビルド | TypeScript + WXT (Vite ベース) | MV3 マニフェスト生成・HMR・エントリポイント (service worker / side panel / popup / options) のファイル規約を標準で持つ。CRXJS は保守継続が不透明なため不採用 |
| UI | Svelte 5 (runes) | コンパイル時に最適化され実行時ライブラリが小さい。拡張は起動回数が多く初期表示の軽さが効く。runes で状態管理が標準機能だけで書ける |
| ビルド補助 | @wxt-dev/module-svelte | WXT と Svelte ビルドの統合 |
| 状態保存 | chrome.storage.local | 拡張内で永続化 |

### 6.2 構成要素

| 要素 | 役割 |
|---|---|
| service worker | API 通信、トークン更新、`chrome.alarms` で 5 分毎に `/unread-count` を取得しバッジ更新 |
| side panel | メイン UI。購読一覧・記事一覧・記事本文 |
| popup | 未読数、閲覧中ページのフィード検出結果と「購読」ボタン |
| content script | 閲覧中ページの `<link rel="alternate" type="application/rss+xml\|atom+xml\|feed+json">` を抽出して service worker へ送る |
| options page | サーバー URL 設定、ログイン、招待コードによる登録、OPML インポート / エクスポート、招待コード管理 (管理者のみ) |

### 6.3 権限

| 権限 | 用途 |
|---|---|
| `storage` | トークン・設定保存 |
| `alarms` | 未読数の定期取得 |
| `sidePanel` | サイドパネル表示 |
| `activeTab` + `scripting` | ユーザー操作時のみ閲覧中ページのフィード検出 (常駐 content script を使わない) |
| optional_host_permissions: `https://*/*` | 宣言のみ。実際の許可は options page でサーバー URL を保存した時に `chrome.permissions.request` でその origin だけ要求する |

`<all_urls>` は要求しない。理由: 権限最小化とストア審査対策。

API の origin を manifest に直書きしない理由: リポジトリが public のため自宅サーバーのドメインをコミットしない。また URL 変更時に再ビルドを不要にする。

### 6.4 セキュリティ上の注意

- `chrome.storage.local` は暗号化されない。保存するのは refresh トークンのみとし、access トークンはメモリ (service worker 変数) に置く。service worker 停止時は refresh で再取得する。
- 記事本文はサーバーでサニタイズ済みだが、拡張側でも sandbox 化した iframe で表示し、拡張の CSP で `script-src 'self'` を維持する。
- API 側の CORS は `chrome-extension://<拡張ID>` のみ許可する。

## 7. 横断的事項

### 7.1 API スキーマ共有

- huma で `openapi/openapi.json` を生成してコミットする (`trackingfob-server openapi > ../openapi/openapi.json`)。CI で生成結果とコミット内容の差分が無いことを検査する。
- Android: 手書き (5.4)。`openapi.json` は DTO を書く際の参照元。
- Chrome 拡張: openapi-typescript で型のみ生成。

### 7.2 セキュリティ要件まとめ

| 項目 | 対応 |
|---|---|
| XSS | 本文をサーバーで bluemonday サニタイズ。クライアントでも JS 無効表示 |
| SSRF | 4.6 の IP 制限 |
| 認証情報 | 秘密値 (DB パスワード・JWT 署名鍵) は Docker secrets。`secrets/` は .gitignore 対象でコミットしない |
| 招待制 | 招待コードはハッシュ保存・1 回限り・7 日失効 (4.2.1) |
| 通信 | 本番は HTTPS 必須。Android は cleartext 無効。TLS 終端は caddy (7.3.2) |
| ドメイン秘匿 | 自宅サーバーのドメイン名・IP はリポジトリにコミットしない。`.env` (gitignore 対象) の `PUBLIC_HOSTNAME` で渡す |
| DB 露出 | postgres は compose 内部ネットワークのみ。ホストにポート公開しない |
| 認可 | すべてのクエリに `user_id` 条件を付け、他ユーザーのデータにアクセス不可 |
| ブルートフォース | `/auth/*` レート制限 |

### 7.3 デプロイ

本番は自宅サーバー上の docker compose で運用する。

#### 7.3.1 compose 構成

| サービス | イメージ | 公開ポート | ボリューム | 備考 |
|---|---|---|---|---|
| postgres | postgres:19 | なし (内部ネットワークのみ) | `pgdata` | パスワードは secret `db_password` |
| caddy | caddy:2 | 80/tcp, 443/tcp, 443/udp | `caddy_data` (証明書), `caddy_config` | 7.3.2 |
| api | 自前ビルド (`trackingfob-server`) | なし (caddy からのみ到達) | なし | 起動時に goose で未適用マイグレーションを適用。secrets: `db_password`, `jwt_signing_key` |
| fetcher | 自前ビルド (`trackingfob-fetcher`) | なし | なし | 外向き通信のみ。secret: `db_password` |

- API / fetcher は同一 Dockerfile (multi-stage、`CGO_ENABLED=0` の静的バイナリ、実行イメージは distroless/static、非 root ユーザー) で 2 バイナリをビルドし、`docker compose up -d --build` でサーバー上でビルドする。
- 全サービス `restart: unless-stopped`、postgres に healthcheck を設定し api / fetcher は `depends_on: condition: service_healthy`。
- ネットワークを 2 つに分ける: `edge` (caddy, api) と `backend` (api, fetcher, postgres)。理由: caddy から postgres に到達できないようにする。fetcher は外向き通信のため `backend` に加えデフォルトの外向き経路を持つ。
- ローカル開発は `compose.yaml` + `compose.dev.yaml` を重ねて起動 (postgres のポート公開等)。
- 初期セットアップ手順 (予定):
  1. `secrets/db_password` にランダム文字列を書く。
  2. `openssl genpkey -algorithm ed25519 -out secrets/jwt_signing_key.pem` で署名鍵を作る。
  3. `.env` に `PUBLIC_HOSTNAME=<自宅サーバーのドメイン>` と `ACME_EMAIL=<証明書通知用メール>` を書く。
  4. ルーターで 80/tcp, 443/tcp, 443/udp をサーバーへ転送する。
  5. `docker compose up -d --build` で起動する。
  6. `curl -I https://<PUBLIC_HOSTNAME>/api/v1/healthz` で 200 と有効な証明書を確認する。
  7. `docker compose exec api trackingfob-server admin create --email <email>` で初代管理者を作る。

#### 7.3.2 外部公開

Caddy + ポート開放で公開する。

選定理由: グローバル IP があり、ドメインの名前解決も済んでいるため追加サービス無しで成立する。Cloudflare Tunnel はドメインを Cloudflare 管理に移す必要があり、Tailscale は全クライアント端末に Tailscale が必要になる。

| 項目 | 仕様 |
|---|---|
| 証明書 | Let's Encrypt を Caddy が自動取得・更新 (HTTP-01 / TLS-ALPN-01)。80/tcp は ACME と HTTPS へのリダイレクトのみに使う |
| ルーター転送 | 80/tcp, 443/tcp, 443/udp (HTTP/3) → 自宅サーバー |
| 転送先 | `/api/*` のみ `api:8080` へ reverse_proxy。それ以外は 404 |
| `/admin/*` | 公開側でも到達可能 (管理者は外出先の Chrome 拡張から招待コードを発行するため)。認可は API 側の `is_admin` で行う |
| レスポンスヘッダ | `Strict-Transport-Security: max-age=31536000`、`X-Content-Type-Options: nosniff`、`Server` ヘッダ削除 |
| リクエストサイズ | 本文 2 MiB 上限 (OPML インポートを考慮) |
| アクセスログ | JSON で stdout へ。`Authorization` ヘッダはログに出さない (Caddy 既定で redact) |
| 設定ファイル | `deploy/Caddyfile` をコミット。ホスト名は `{$PUBLIC_HOSTNAME}` で `.env` から読む |

Caddyfile の想定:

```
{
	email {$ACME_EMAIL}
}

{$PUBLIC_HOSTNAME} {
	encode zstd gzip
	header {
		Strict-Transport-Security "max-age=31536000"
		X-Content-Type-Options "nosniff"
		-Server
	}
	request_body {
		max_size 2MB
	}
	handle /api/* {
		reverse_proxy api:8080
	}
	handle {
		respond 404
	}
	log {
		output stdout
		format json
	}
}
```

注意点:

- グローバル IP が動的な場合、IP 変更時に DNS レコードを更新する仕組み (DDNS) が必要。現在の名前解決が DDNS か固定 IP かは未確認。
- 80/443 を開放するため、サーバー上で caddy 以外のサービスを 80/443 で待ち受けない。

#### 7.3.3 バックアップ

自宅サーバーはディスク障害時の復旧手段が無いため追加する。

- 日次で `pg_dump -Fc` を別ディスク (またはサーバー外) に出力、14 世代保持。
- 実行方式 (ホストの cron / compose 内のバックアップコンテナ) は実装時に決める。

### 7.4 テスト・CI (GitHub Actions)

| 対象 | ジョブ |
|---|---|
| api | `gofmt -l` 差分なし, `golangci-lint run`, `sqlc diff`, `go test -race ./...` (postgres サービスコンテナ使用), openapi.json の差分検査 |
| android | `./gradlew lint test` |
| extension | `npm run lint`, `npm run typecheck`, `npm test` (vitest) |

パスフィルタで変更のあったディレクトリのジョブのみ実行する。

## 8. マイルストーン

| # | 内容 | 完了条件 |
|---|---|---|
| M1 | API 基盤: 認証・招待・購読・fetcher・記事一覧 | curl で管理者作成 → 招待コード発行 → 登録 → 購読 → 記事取得 → 既読化ができる |
| M2 | Chrome 拡張 MVP | サイドパネルで記事を読み既読化、バッジに未読数表示、閲覧中ページから購読 |
| M3 | Android MVP | ログイン、一覧・詳細表示、既読・スター、オフライン閲覧、Fold8 の開閉で 1 / 2 ペイン切替 |
| M4 | 同期・OPML | `/sync` による差分同期、OPML 入出力 |
| M5 | 運用 | 自宅サーバーへデプロイ、外部公開、記事保持期間バッチ、日次バックアップ |

## 9. 決定事項と未決定事項

### 9.1 決定事項 (2026-12-13)

| # | 項目 | 決定 | 詳細 |
|---|---|---|---|
| 1 | 本番ホスティング | 自宅サーバー、docker compose で api / fetcher / postgres を管理 | 7.3 |
| 2 | 拡張の UI ライブラリ | Svelte 5 | 6.1 |
| 3 | Android API クライアント | 手書き (Retrofit) | 5.4 |
| 4 | Android minSdk | 37 (Android 17)。Galaxy Z Fold8 前提 | 5.1 |
| 5 | 新規ユーザー登録 | 招待制 | 4.2.1 |
| 6 | 記事保持期間 | 180 日 + フィード毎 2,000 件上限、スター付きは無期限 | 4.3.1 |
| 7 | JWT 署名方式 | EdDSA (Ed25519) | 4.2 |
| 8 | 外部公開方式 | Caddy + ポート開放 (Let's Encrypt) | 7.3.2 |
| 9 | 公開用ドメイン | 取得・名前解決済みのドメインを使う。リポジトリには書かず `.env` で渡す | 7.3.2 |
| 10 | API / fetcher の実装言語 | Go (当初案の Rust から変更) | 4.1 |
| 11 | Go バージョン | 1.27 (`encoding/json/v2`, 標準 `uuid` を使用) | 4.1 |
| 12 | PostgreSQL | 19、ID は UUIDv7 | 4.1, 4.3 |
| 13 | Android 画面遷移 | Navigation 3 (list-detail Scene) | 5.1 |
| 14 | Android ローカル DB | Room 3 | 5.1 |
| 15 | Android ビルド | Kotlin 2.4.20 + AGP 9 | 5.1 |
| 16 | 拡張のビルド | WXT (CRXJS から変更) | 6.1 |

#### 9.1.1 MVP 後に検討

| 項目 | 内容 | 懸念 |
|---|---|---|
| パスキー (WebAuthn) | go-webauthn + Android Credential Manager | Chrome 拡張画面からのパスキー利用可否が未確認 |
| DI を Metro へ | Hilt の代替。コンパイラプラグイン方式でビルドが速い | ViewModel 連携の成熟度が未確認 |

### 9.2 未決定事項

| # | 項目 | 候補 |
|---|---|---|
なし。
