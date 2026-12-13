# trackingfob Chrome 拡張 (Web 版)

trackingfob の Chrome 拡張です。サイドパネルで記事を読み、ポップアップで閲覧中のページのフィードを購読できます。
設計は `../docs/design.md` の 6 章、API は `../docs/api.md` に従います。

- WXT + Svelte 5 (runes) + TypeScript、Manifest V3 (Chrome のみ、Chrome 116 以降)
- 画面: サイドパネル (唯一のメイン UI) / ポップアップ / 設定ページ (options)
- 権限: `storage`, `alarms`, `sidePanel`, `activeTab`, `scripting` と `optional_host_permissions: ["https://*/*"]`。
  サーバーの origin へのアクセスは、設定ページで URL を保存した時にその origin だけを要求します。

## 必要なもの

- Node.js 22 以降 / npm

## ビルド

```sh
cd extension
npm ci            # postinstall で `wxt prepare` が走り .wxt/ に型が生成されます
npm run build     # .output/chrome-mv3/ に出力
npm run zip       # 配布用 zip を .output/ に作成
```

開発時は `npm run dev` で HMR 付きの Chrome が起動します (dev ビルドでは WXT が開発サーバー用の権限と CSP を一時的に追加します。本番ビルドには含まれません)。

## Chrome への読み込み (パッケージ化されていない拡張機能)

1. `npm run build` を実行する。
2. Chrome で `chrome://extensions` を開き、右上の「デベロッパー モード」を有効にする。
3. 「パッケージ化されていない拡張機能を読み込む」で `extension/.output/chrome-mv3` を選ぶ。
4. ツールバーのパズルアイコンから trackingfob をピン留めしておくと便利です。

## 初期設定

1. ツールバーの trackingfob アイコン → 「設定」(または拡張機能の詳細 → 拡張機能のオプション) を開く。
2. 「サーバー URL」に API サーバーの URL を入力して保存する (例: `https://rss.example.com`)。
   - https のみ受け付けます。末尾の `/api/v1` は不要です (付けても取り除きます)。
   - 保存時にブラウザがその origin へのアクセス許可を確認するので「許可」を選びます。
3. 「アカウント」でログインする。初めての場合は「招待コードで登録」タブで、管理者から受け取った招待コードを使って登録します。
4. ツールバーのアイコン → 「サイドパネルで読む」でサイドパネルを開きます。

サーバー URL を変更するとログイン状態は破棄されます (再ログインが必要です)。

## 使い方

- **サイドパネル**: 左メニュー (すべて / スター / おすすめ / フォルダ / 未分類 / 購読を追加 / 設定 / 招待管理) から選んで記事一覧 → 記事本文へ進みます。
  - パネル幅 480px 未満ではメニューは左上のボタンで開くオーバーレイ、480px 以上では常時表示 (下部のボタンで 56px に折りたたみ可)。
  - 記事を開くと既読になります。キーボード: `j` / `k` 次 / 前の記事、`s` スター、`m` 既読 / 未読、`v` 元記事を開く、`Esc` 一覧へ戻る。
  - メニュー下部の「編集」で編集モードになり、フォルダの作成・名前変更・削除、ドラッグ & ドロップでのフォルダ / 購読の並べ替えと購読のフォルダ移動ができます (矢印ボタンとフォルダ選択でキーボードからも操作できます)。
- **ポップアップ**: 未読数、閲覧中のページで見つかったフィード (`<link rel="alternate">`) と「購読」ボタン。
- **設定ページ**: サーバー URL、ログイン / ログアウト / 登録、おすすめと外部検索の設定、パスワード変更、OPML インポート / エクスポート、招待管理 (管理者のみ)。
- **バッジ**: 5 分毎に未読数を取得してアイコンに表示します (0 件は非表示、1000 件以上は `999+`)。

## セキュリティ上の設計

- refresh トークンのみ `chrome.storage.local` に保存し、access トークンは service worker のメモリにだけ置きます。
- API 呼び出しはすべて service worker 経由で、UI ページはトークンに触れません (`/auth/*` は UI からの汎用 API 呼び出しでは拒否)。
- 401 を受けたら refresh を 1 回だけ行って再試行します (同時に発生した refresh は 1 本にまとめます)。refresh が拒否されたらログアウト状態になります。
- 記事本文は sandbox ページ (`sandbox.html`、opaque origin、CSP `script-src 'self'`) の iframe 内でのみ描画し、拡張のページには直接挿入しません。

## 開発用コマンド

| コマンド | 内容 |
|---|---|
| `npm run dev` | 開発モード (HMR) |
| `npm run build` | 本番ビルド (`.output/chrome-mv3`) |
| `npm run zip` | 配布用 zip |
| `npm run typecheck` | `svelte-check` + `tsc --noEmit` |
| `npm run lint` | ESLint (typescript-eslint + eslint-plugin-svelte) |
| `npm test` | 単体テスト (Vitest) |
| `npm run e2e` | (任意) Playwright でビルド済み拡張をモック API に対して動かし、スクリーンショットを `test-results/` に保存 |

`npm run e2e` は Playwright (`playwright` パッケージと Chromium) が別途インストールされている環境でのみ動きます。先に `npm run build` を実行してください。
