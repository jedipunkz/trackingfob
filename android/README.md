# trackingfob Android アプリ

trackingfob (複数ユーザー対応 RSS リーダー) の Android クライアントです。
対象端末は Galaxy Z Fold8 (Android 17) のみで、minSdk / targetSdk / compileSdk はすべて 37 です
(docs/design.md 5.1)。

## 必要なもの

- Android Studio (Android Gradle Plugin 9.5 に対応する版) または JDK 17 以上 + Android SDK
- Android SDK Platform 37.2 (compileSdk。minSdk / targetSdk は 37 = Android 17)
- インターネット接続 (Google Maven / Maven Central から依存ライブラリを取得します)
- HTTPS で公開された trackingfob サーバー (平文 HTTP は使えません)

Gradle は同梱の Gradle Wrapper (`gradlew`) が自動で取得します。

## ビルドとインストール

```sh
cd android
# SDK の場所を指定 (Android Studio で開いた場合は自動で作られます)
echo "sdk.dir=$HOME/Android/Sdk" > local.properties

./gradlew assembleDebug                 # app/build/outputs/apk/debug/app-debug.apk
./gradlew installDebug                  # USB / ワイヤレスデバッグで接続した端末へインストール
./gradlew testDebugUnitTest             # JVM 単体テスト (core/network, core/data)
```

リリースビルド (`./gradlew assembleRelease`) は R8 による縮小を有効にしています。署名鍵は
リポジトリに含めないため、Android Studio の「Generate Signed App Bundle / APK」などで各自の鍵を指定してください。

## サーバー URL の設定

アプリを初めて起動するとログイン画面が表示されます。

1. 「サーバー URL」にサーバーのアドレスを入力します (例: `https://rss.example.com`)。
   - `https://` は省略できます。末尾に `/api/v1` を付けても構いません (自動で取り除きます)。
   - `http://` の URL は受け付けません (通信は HTTPS のみ。`network_security_config` で平文通信を禁止しています)。
2. 既存アカウントは「ログイン」、新規登録は「登録」タブで管理者から受け取った招待コードを入力します。

サーバー URL を変更するには、設定画面の「サーバー URL」からログアウトし、ログイン画面で新しい URL を入力します。
別のサーバーまたは別のユーザーでログインすると、端末に保存していた記事などのデータは削除されます。

## 構成

| モジュール | 内容 |
|---|---|
| `app` | エントリポイント、Navigation 3 のバックスタックと list-detail Scene、左メニューの配置 |
| `core/network` | 手書きの API クライアント (Retrofit + kotlinx.serialization)、トークン更新、Keystore によるトークン保存 |
| `core/database` | Room 3 (記事キャッシュ、左メニューのキャッシュ、未送信の既読・スター変更) |
| `core/data` | Repository、差分同期 (`/sync`)、オフライン時の変更キュー、WorkManager による定期同期 |
| `core/ui` | 共通の Compose 部品 |
| `feature/auth` | ログイン・登録 |
| `feature/feeds` | 左メニュー、フォルダ編集、購読追加 (共有メニューからの URL 受け取り) |
| `feature/reader` | 記事一覧・記事詳細 |
| `feature/recommendations` | おすすめ・関心ワード |
| `feature/settings` | 設定・招待管理 (管理者) |

## 補足

- access トークンはメモリのみに保持し、refresh トークンは Android Keystore の AES-GCM 鍵で暗号化して DataStore に保存します。
- 既読・スターの変更はまず端末に保存し、接続時に `PUT /entries/state` でまとめて送信します。
- バックグラウンド同期の間隔は設定画面で変更できます (既定 30 分、ネットワーク接続時のみ)。
