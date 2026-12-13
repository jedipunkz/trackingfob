# trackingfob

複数ユーザー対応の RSS リーダー。

- `api/` — Go API サーバーとフィード取得ワーカー
- `android/` — Android アプリ (Kotlin / Jetpack Compose)
- `extension/` — Web 版 (Chrome 拡張, Manifest V3)

設計: [docs/design.md](docs/design.md)

## make

よく使う操作は `Makefile` にまとめてある。`make` で一覧を表示する。

| 目的 | コマンド |
|---|---|
| 秘密値の作成 (既存ファイルは残す) | `make secrets` |
| ローカル起動 / 停止 / 確認 | `make dev-up` / `make dev-down` / `make dev-health` |
| ローカルの管理者作成 | `make dev-admin EMAIL=<email>` |
| 本番起動 / 停止 / 確認 | `make up` / `make down` / `make health` |
| 本番の管理者作成 | `make admin EMAIL=<email>` |
| バックアップを今すぐ取る | `make backup` |
| バックアップから復元 (DB を上書き。確認あり) | `make restore FILE=<dump>` |
| テスト | `make test-api` (一時的な postgres:19 を起動して統合テストまで実行) / `make test-extension` |

## ローカル起動 (postgres + api + fetcher)

必要なもの: Docker (Compose v2)、OpenSSL、Go 1.27 (テスト実行時のみ)。

1. `mkdir -m 700 secrets` で秘密値の置き場を作る (`secrets/` はコミットされない)。
2. `openssl rand -base64 32 | tr -d '\n' > secrets/db_password` で DB パスワードを作る。
3. `openssl genpkey -algorithm ed25519 -out secrets/jwt_signing_key.pem` で JWT 署名鍵を作る。
4. `chmod 644 secrets/db_password secrets/jwt_signing_key.pem` でコンテナ内の非 root ユーザーが読めるようにする (ホスト側は手順 1 のディレクトリ権限で保護)。
5. `docker compose -f compose.yaml -f compose.dev.yaml up -d --build` で起動する (caddy と backup は起動しない)。
6. `curl -i http://127.0.0.1:8080/api/v1/healthz` で `200` と `{"status":"ok"}` が返ることを確認する。
7. `docker compose -f compose.yaml -f compose.dev.yaml exec api trackingfob-server admin create --email <email>` で管理者を作る (パスワードは 12 文字以上、入力は表示されない)。

停止: `docker compose -f compose.yaml -f compose.dev.yaml down` (DB データも消す場合は `-v` を付ける)。

テスト: `cd api && go test -race ./...` (DB を使う統合テストは `TEST_DATABASE_URL` 設定時のみ実行。詳細は `api/README.md`)。

## 本番起動 (自宅サーバー)

1. ローカル起動の手順 1〜4 で `secrets/` を作る。
2. `.env` を作り、次の値を書く (`.env` はコミットされない)。

   | 変数 | 必須 | 内容 |
   |---|---|---|
   | `PUBLIC_HOSTNAME` | 必須 | 公開ドメイン名 |
   | `ACME_EMAIL` | 必須 | Let's Encrypt の通知先メールアドレス |
   | `CORS_ALLOWED_ORIGINS` | Chrome 拡張を使う場合 | `chrome-extension://<拡張 ID>` (複数はカンマ区切り) |
   | `BACKUP_DIR` | 推奨 | バックアップ出力先。別ディスクを指定する。既定 `./backups` |
   | `BACKUP_TIME` | 任意 | バックアップ時刻 (JST)。既定 `03:30` |
   | `BACKUP_KEEP` | 任意 | バックアップ保持世代数。既定 `14` |
   | `EDGE_SUBNET` | 任意 | caddy–api 間ネットワークのサブネット。既定 `10.213.47.0/24`。`Pool overlaps` で起動できない場合や LAN と重なる場合に変更 |

3. ルーターで 80/tcp, 443/tcp, 443/udp をサーバーへ転送する。
4. `docker compose up -d --build` で起動する。
5. `curl -I https://<PUBLIC_HOSTNAME>/api/v1/healthz` で 200 と有効な証明書を確認する。
6. `docker compose exec api trackingfob-server admin create --email <email>` で初代管理者を作る。

バックアップからの復元: `docker compose exec -T postgres pg_restore -U trackingfob -d trackingfob --clean --if-exists < <BACKUP_DIR>/trackingfob-<日時>.dump`
