# ジャケット画像バッチ（image-batch）

通常曲と WORLD'S END の現行曲のジャケット画像（JPEG）を取得し、WebP に変換して R2 へアップロードするワンショットバッチです。
旧 [chunisupport-image-batch](https://github.com/chunisupport/chunisupport-image-batch) を移したもので、楽曲一覧は API を経由せず、`GET /internal/songs`・`GET /internal/worldsend-songs` と同じ取得処理で DB から読み込みます。削除済み楽曲とジャケット未設定の楽曲は対象外です。

## 実行方法

```bash
# 通常実行: R2 に存在しない画像だけを追加する
go run ./cmd/image-batch

# 通常実行の対象キーを表示する（R2 へ書き込まない）
go run ./cmd/image-batch --dry-run

# 既存の画像も取り直して上書きする
go run ./cmd/image-batch --refetch-existing [--dry-run]

# 既存の .webp に Cache-Control を付け直す（本体は再アップロードしない）
go run ./cmd/image-batch --backfill-cache-control [--dry-run]
```

| 引数 | 内容 |
| --- | --- |
| なし | R2 のキー一覧を取得し、存在しないキーの画像だけを取得・変換・アップロードします。既存の画像は上書きしません |
| `--dry-run` | R2 へ書き込まず、対象件数と対象キー（`new <key>` / `overwrite <key>`）を表示します。画像も取得しません |
| `--refetch-existing` | 既存キーも取得し直して上書きします。取得・変換に失敗した画像は上書きせず、既存のオブジェクトを残します |
| `--backfill-cache-control` | prefix 配下の既存 `.webp` のメタデータ（`Content-Type` と `Cache-Control`）を CopyObject で付け直します。DB と画像取得元には接続しません。`--refetch-existing` とは同時に指定できません |

1件の失敗で残りの処理は止めず、最後に失敗件数を表示して終了コード `1` で終了します。引数が不正な場合も終了コード `1` です。

`--dry-run` と `--backfill-cache-control` 以外では、多重起動を防ぐため DB のアドバイザリロック（`chunisupport:image-batch`）を取得します。別のインスタンスが実行中の場合は何もせず終了コード `0` で終了します。

SIGINT・SIGTERM を受け取ると新しい画像の処理を止め、実行中の処理の終了を待ってから、未処理分を失敗件数に含めて終了コード `1` で終了します。

本番環境では、API と同じアーティファクトに同梱される `chunisupport-image-batch-linux-<arch>` を API のディレクトリで実行します。引数は `go run` の場合と同じです。

## アップロードするオブジェクト

| 項目 | 値 |
| --- | --- |
| オブジェクトキー | `<R2_PREFIX><jacket>.webp`（`jacket` は楽曲の `jacket` 列） |
| 取得元 | `<IMAGE_BASE_URL><jacket>.jpg` |
| `Content-Type` | `image/webp` |
| `Cache-Control` | `R2_CACHE_CONTROL`。未設定なら `public, max-age=2592000`（30日）。キーが内容ハッシュではなく、同じキーを手で差し替えられるよう `immutable` は付けません |
| WebP 変換 | 品質 95、method 4 |

画像の取得は1件30秒でタイムアウトし、`5xx`・`429`・通信エラーのときは、5秒、10秒待って再試行し、合計3回まで取得します。`404` などのその他のステータス、10MiB を超える応答、幅・高さ 10000px 超または 2500万画素超の画像、JPEG として読めない応答は取得し直しません。
同時に取得・変換するのは4件までで、取得の開始は1秒ずつ間隔を空けます。

## 設定

実行モードに必要な設定は、R2 へ接続する前にすべて確認します。不足している場合は `missing env: <変数名>, ...` を表示して終了コード `1` で終了し、R2 へは読み書きしません。

| 環境変数 | 必須 | 内容 |
| --- | --- | --- |
| `IMAGE_BASE_URL` | `--backfill-cache-control` 以外で必須 | ジャケット画像の取得元ベースURL。末尾の `/` まで含めます |
| `R2_ENDPOINT` | 必須 | R2 の S3 互換エンドポイントのホスト名。スキームは付けません（例: `<ACCOUNT_ID>.r2.cloudflarestorage.com`）。HTTPS で接続します |
| `R2_BUCKET` | 必須 | アップロード先バケット名 |
| `R2_PREFIX` | 任意 | オブジェクトキーのプレフィックス（例: `jackets/`）。未設定ならバケット直下です |
| `R2_ACCESS_KEY` | 必須 | 対象バケットへ書き込める認証情報の Access Key ID |
| `R2_SECRET_KEY` | 必須 | 同じ認証情報の Secret Access Key |
| `R2_CACHE_CONTROL` | 任意 | アップロード・付け直しに使う `Cache-Control`。改行などの制御文字を含む値はエラーです |

画像を取得するモード（`--backfill-cache-control` 以外）は楽曲を DB から読むため、`config.LoadBatchConfig()` で `APP_ENV`、`.config/<APP_ENV>.settings.json`、`DB_NAME`・`DB_HOST`・`DB_PORT`・`DB_USER`・`DB_PASS` も読み込みます。API のディレクトリで実行してください。

API サーバーはこれらの画像バッチ用の環境変数を読みません。未設定でも API サーバーは起動します。R2 の認証情報は API サーバーと共有せず、画像バッチ専用の systemd EnvironmentFile（実行ユーザーだけが読める `0600`）などに置いてください。カレントディレクトリの `.env` も読み込みますが、既に設定されている環境変数は上書きしません。`.env` の使用はローカル開発に限定します。

変数名は旧 chunisupport-image-batch と同じです。旧バッチの次の変数は使いません。EnvironmentFile から削除して構いません。

- `CHUNISUPPORT_API_BASE`（楽曲一覧を DB から読むため）
- `R2_REGION`、`WEBP_QUALITY`（旧バッチでも値を使っていませんでした）

## 旧 chunisupport-image-batch からの切り替え

旧バッチと新バッチは同じキーへ書き込むため、旧 cron が有効な期間と新 cron が有効な期間を重ねないでください。通常実行は既存キーを上書きしないので、重なっても同じ画像を二重に取得するだけですが、`--refetch-existing` は互いに上書きし合います。

1. 新しい API をデプロイし、API のディレクトリに `chunisupport-image-batch-linux-<arch>` があることを確認する
2. 旧バッチの EnvironmentFile の値（上記の変数）を、画像バッチ専用の EnvironmentFile へ移す
3. ステージングで旧バッチと新バッチを `--dry-run` で実行し、`new` / `overwrite` の対象キーが一致することを確認する。新バッチはジャケット未設定の楽曲を `Skipping song without jacket: <曲名>` と表示して対象外にします（旧バッチではキー `<R2_PREFIX>.webp` として対象に出て、取得に失敗していました）
4. 旧バッチの cron 行を削除してから、新バッチの cron 行を登録する
5. 新バッチの次回実行が正常終了したことを確認してから、旧バッチのバイナリと設定（`/home/ubuntu/apps/chunisupport/imagebatch/`）を削除する

### cron の設定例

```cron
30 7 * * * cd /home/ubuntu/apps/chunisupport/api && set -a && . /etc/chunisupport/image-batch.env && set +a && ./chunisupport-image-batch-linux-amd64
```

スケジュールと EnvironmentFile のパスは運用に合わせて設定します。cron から読み込む場合、EnvironmentFile はシェルで読める `KEY=VALUE` 形式にしてください。cron はサーバーのタイムゾーンで動くため、時刻の換算は [サーバー構築手順](server_setup.md) の「cronの時刻の注意」を参照してください。

## 管理画面からの実行

管理画面からの実行と履歴はありません。追加する場合は、R2 の書き込み権限と画像変換の負荷をどのプロセスに持たせるかを検討し、画像バッチの設定がなくても API サーバーを起動できる条件を維持してください。
