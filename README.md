# trackingfob

複数ユーザー対応の RSS リーダー。

- `api/` — Go API サーバーとフィード取得ワーカー
- `android/` — Android アプリ (Kotlin / Jetpack Compose)
- `extension/` — Web 版 (Chrome 拡張, Manifest V3)

設計: [docs/design.md](docs/design.md)

## ローカル起動 (api + postgres)

必要なもの: Docker (Compose v2)、Go 1.27 (テスト実行時のみ)。

1. `mkdir -m 700 secrets` で秘密値の置き場を作る (`secrets/` はコミットされない)。
2. `openssl rand -base64 32 | tr -d '\n' > secrets/db_password` で DB パスワードを作る。
3. `chmod 644 secrets/db_password` でコンテナ内の非 root ユーザーが読めるようにする (ホスト側は手順 1 のディレクトリ権限で保護)。
4. `docker compose -f compose.yaml -f compose.dev.yaml up -d --build` で起動する。
5. `curl -i http://127.0.0.1:8080/api/v1/healthz` で `200` と `{"status":"ok"}` が返ることを確認する。

停止: `docker compose -f compose.yaml -f compose.dev.yaml down` (DB データも消す場合は `-v` を付ける)。

テスト: `cd api && go test -race ./...`
