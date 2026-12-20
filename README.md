# chunisupport-api

`chunisupport-api`は、音楽ゲーム「CHUNITHM」のスコア管理などをサポートするアプリケーション `chunisupport` のためのバックエンドAPIサーバーです。

## 主な機能

- **内部API認証**: `/internal` エンドポイントでは Firebase ID トークンによる Bearer 認証を提供します。
- **APIトークン認証**: 外部クライアント向けに、1ユーザーあたり最大10個の名前付き永続APIキーで保護された `/v1` エンドポイントを提供します。
- **プロフィールコメント**: 最大100文字の一言コメントを設定できます。閲覧範囲はプロフィールと共通で、プレイヤー連携解除後も保持します。
- **プレイヤー情報**: ユーザーに紐づくプレイヤー情報を管理します。
- **楽曲データ**: CHUNITHMの公式楽曲データを元にしたデータベースを提供します。データは同梱の楽曲データ収集バッチ（`cmd/song-batch`）で構築し、ADMINは管理画面からも実行できます。
- **譜面統計**: ベスト枠平均レーティング帯ごとのランク・ランプ分布とベスト枠採用率を提供します。統計は同梱の譜面統計バッチ（`cmd/chart-stats-batch`）で再構築し、ADMINは管理画面からも実行できます。

## ドキュメント

- [API仕様書（内部/公開）](docs/API.md)
- [設定ファイル・環境変数](docs/configuration.md)
- [楽曲データ収集バッチ](docs/song_batch.md)
- [譜面統計バッチ](docs/chart_stats_batch.md)
- [譜面統計バッチの集計仕様](docs/chart_statistics_aggregation.md)
- [期間限定のお知らせの登録手順](docs/app_announcements.md)
- [アーキテクチャ概要](ARCHITECTURE.md)
- [logrotate設定手順](docs/logrotate.md)
- [サーバー新設手順](docs/server_setup.md)
- [日付の切り替わり](docs/chunithm_specs/date_boundary.md)

## 技術スタック

- **言語**: [Go](https://golang.org/) (1.27.0)
- **Webフレームワーク**: [Echo](https://echo.labstack.com/)
- **データベース**: [MySQL](https://www.mysql.com/)
- **O/Rマッパー**: [sqlx](https://github.com/jmoiron/sqlx)
- **設定管理**: `encoding/json` と 環境変数 (`.env`)
- **マイグレーション**: [golang-migrate](https://github.com/golang-migrate/migrate)

## 開発環境のセットアップ

### 手順

1. リポジトリをクローンする。
   ```bash
   git clone https://github.com/chunisupport/chunisupport-api.git
   cd chunisupport-api
   ```
2. 依存関係を取得する。
   ```bash
   go mod tidy
   ```
3. 設定ファイルを用意する（詳細は `docs/configuration.md` を参照）。
   ```bash
   mkdir -p .config
   ```
   ```bash
   # .env
    APP_ENV=develop
    FIREBASE_CREDENTIALS_FILE=path/to/service-account.json
    TURNSTILE_SECRET_KEY=<Cloudflare Turnstileのシークレットキー>
    X_API_KEY=<XアプリのAPI Key（OAuth 1.0aコンシューマーキー）>
    X_API_KEY_SECRET=<XアプリのAPI Key Secret>
    OPENAI_API_KEY=<OpenAIのAPIキー（profile_comment が有効な環境で必須。develop と staging）>
    CHART_CONSTANT_RESEARCH_URL=<譜面定数調査サイトのベスト枠提出APIのURL（任意。未設定なら送信しない）>
    CHART_CONSTANT_RESEARCH_TOKEN=<譜面定数調査サイトの管理者が発行したトークン（URLを設定する場合は必須）>
    DATA_TRANSFER_HMAC_SECRET=<Base64で表現した32バイト以上のランダム値>
    APP_HMAC_SECRET=<Base64で表現した32バイト以上のランダム値（DATA_TRANSFER_HMAC_SECRETとは別の値）>
    DB_NAME=chunisupport
   DB_HOST=localhost
   DB_PORT=3306
   DB_USER=your_user
   DB_PASS=your_password
   ```
   ```json
    {
       "app_port": 3000,
       "timezone": "Asia/Tokyo",
       "logging": {
         "level": "debug",
         "app_file": ".log/app.log",
         "access_file": ".log/access.log",
         "stdout": true
      },
      "shutdown_timeout_seconds": 20,
      "cors": {
         "allow_origins": [
               "http://localhost:3000",
               "http://localhost:5173"
         ],
          "allow_credentials": true,
          "max_age": 3600
       },
       "database": {
          "pool": {
             "max_open_conns": 25,
             "max_idle_conns": 25,
             "conn_max_lifetime_sec": 300,
             "conn_max_idle_time_sec": 60
          }
       }
    }
   ```
4. データベースを作成してマイグレーションする。
   ```bash
   mysql -u <DB_USER> -p -e "CREATE DATABASE IF NOT EXISTS <DB_NAME>;"
   ```
   ```bash
   go install -tags mysql github.com/golang-migrate/migrate/v4/cmd/migrate@latest
   migrate -database "mysql://<DB_USER>:<DB_PASS>@tcp(<DB_HOST>:<DB_PORT>)/<DB_NAME>" -path migration/mysql up
   ```

5. 起動する。
   ```bash
   APP_ENV=develop go run ./cmd/api
   ```

## プロジェクト構成

```
cmd/
├── api/          # APIサーバー用エントリポイント
│   └── main.go
├── recalculate-player-data/ # プレイヤーデータ再計算バッチ
│   └── main.go
├── export-static-data/ # 静的データ出力バッチ
│   └── main.go
├── song-batch/   # 楽曲データ収集バッチ
│   └── main.go
├── chart-stats-batch/ # 譜面統計バッチ
│   └── main.go
└── image-batch/  # ジャケット画像バッチ
    └── main.go
internal/         # 共通のドメインロジック・ユースケース・インフラ
└── ...
```

APIサーバーとバッチジョブは `internal/` 配下のドメイン層・ユースケース層を共有するマルチバイナリ構成です。
各バイナリは独立してビルド・実行できます。

| バイナリ | ビルドコマンド | 実行コマンド |
|---|---|---|
| APIサーバー | `go build -o _chunisupport-api ./cmd/api` | `go run ./cmd/api` |
| プレイヤーデータ再計算バッチ | `GOOS=linux GOARCH=amd64 go build -o _chunisupport-recalculate-player-data-linux-amd64 ./cmd/recalculate-player-data` | `go run ./cmd/recalculate-player-data` |
| 静的データ出力バッチ | `go build -o _chunisupport-export-static-data ./cmd/export-static-data` | `go run ./cmd/export-static-data` |
| 楽曲データ収集バッチ | `GOOS=linux GOARCH=amd64 go build -o _chunisupport-song-batch-linux-amd64 ./cmd/song-batch` | `go run ./cmd/song-batch` |
| 譜面統計バッチ | `GOOS=linux GOARCH=amd64 go build -o _chunisupport-chart-stats-batch-linux-amd64 ./cmd/chart-stats-batch` | `go run ./cmd/chart-stats-batch` |
| ジャケット画像バッチ | `GOOS=linux GOARCH=amd64 go build -o _chunisupport-image-batch-linux-amd64 ./cmd/image-batch` | `go run ./cmd/image-batch` |

## バッチ起動コマンド

いずれのバッチも `APP_ENV`（`.env` でも指定可）と `.config/<APP_ENV>.settings.json`、DB 接続用の環境変数を読み込むため、リポジトリのルート（デプロイ先では API のディレクトリ）で実行してください。

| バッチ | 起動コマンド | Task |
|---|---|---|
| 楽曲データ収集バッチ（通常実行） | `go run ./cmd/song-batch` | `task run-song-batch` |
| 楽曲データ収集バッチ（大型アップデート用） | `go run ./cmd/song-batch --major-update` | - |
| 楽曲データ収集バッチ（リリース日補完） | `go run ./cmd/song-batch --fill-missing-release-date` | - |
| 譜面統計バッチ | `go run ./cmd/chart-stats-batch` | `task run-chart-stats-batch` |
| プレイヤーデータ再計算バッチ | `go run ./cmd/recalculate-player-data` | `task run-recalculate-player-data` |
| 静的データ出力バッチ（楽曲などの静的データ） | `go run ./cmd/export-static-data` | - |
| 静的データ出力バッチ（難易度別譜面統計JSON） | `go run ./cmd/export-static-data --chart-stats` | - |
| ジャケット画像バッチ（不足画像の追加） | `go run ./cmd/image-batch` | `task run-image-batch` |

デプロイ先ではビルド済みバイナリを起動します。引数は `go run` の場合と同じです。

```bash
cd /home/ubuntu/apps/chunisupport/api && ./chunisupport-song-batch-linux-amd64
```

## 楽曲データ収集バッチ

`go run ./cmd/song-batch` は公式データ、追加楽曲シート、mainframe などの外部データソースを取得し、`songs` / `charts` / `worldsend_charts` / `courses` を更新します。

| 実行方法 | 内容 |
|---|---|
| `go run ./cmd/song-batch` | 通常実行（cron から定期実行） |
| `go run ./cmd/song-batch --major-update` | 大型アップデート用。公式データと、有効な場合は追加楽曲で更新し、譜面定数の更新ルールを適用 |
| `go run ./cmd/song-batch --fill-missing-release-date` | 日付が得られない新規楽曲に実行日（JST）をリリース日として補完 |
| 管理画面 `/admin/batch`（楽曲バッチタブ） | ADMINが上記と同じ処理を任意のタイミングで実行（API プロセス内でバックグラウンド実行） |

- CLI と管理画面は同じ MySQL アドバイザリロックを使うため、同時に実行される楽曲バッチは常に1つです。
- 大型アップデートで mainframe のスプレッドシートを切り替えるまでの間は、管理画面から CLI の定期実行（通常実行・リリース日補完）を停止できます（[定期実行の停止](docs/song_batch.md#定期実行の停止)）。
- 実行結果は `song_batch_jobs` テーブルに記録され、管理画面で確認できます。保持するのは最新50件までです。
- データソースごとの利用有無と取得先（URL・スプレッドシート ID）は DB で管理し、管理画面から変更します（[データソース設定](docs/song_batch.md#データソース設定)）。Google Sheets API のキーなどは `CHUNISUPPORT_BATCH_*` 環境変数で指定し、API サーバーと CLI の両方の実行環境に設定してください（[設定ファイル・環境変数](docs/configuration.md#楽曲データ収集バッチ)）。

処理の流れ、必須・補完データソース、実行履歴の状態は [楽曲データ収集バッチ](docs/song_batch.md) を参照してください。

## 譜面統計バッチ

`go run ./cmd/chart-stats-batch` はプレイヤーの譜面別記録をベスト枠平均レーティング帯ごとに集計し、`chart_stats_by_rating_band` / `worldsend_chart_stats_by_rating_band` / `chart_best_slot_stats_by_rating_band` / `course_stats_by_rating_band` を再構築します。

| 実行方法 | 内容 |
|---|---|
| `go run ./cmd/chart-stats-batch` | 通常実行（cron から定期実行）。引数はありません |
| 管理画面 `/admin/batch/chart-stats`（譜面統計バッチタブ） | ADMINが同じ処理を任意のタイミングで実行（API プロセス内でバックグラウンド実行） |

- CLI と管理画面は同じ MySQL アドバイザリロックを使うため、同時に実行される譜面統計バッチは常に1つです。
- 4つの統計テーブルは集計後に単一トランザクションで入れ替えるため、実行中や失敗時も直前の統計が参照されます。
- 実行結果は `chart_stats_batch_jobs` テーブルに記録され、管理画面で確認できます。保持するのは最新50件までです。

旧 stat-batch からの切り替え手順と実行履歴の状態は [譜面統計バッチ](docs/chart_stats_batch.md)、集計規則は [譜面統計バッチの集計仕様](docs/chart_statistics_aggregation.md) を参照してください。

## ジャケット画像バッチ

`go run ./cmd/image-batch` は削除済みを除く通常曲と WORLD'S END の楽曲を DB から読み、R2 に存在しないジャケット画像を取得して WebP に変換し、アップロードします。既存の画像は上書きしません。`--dry-run`・`--refetch-existing`・`--backfill-cache-control` を指定できます。R2 の接続設定と画像の取得先は画像バッチ専用の環境変数で渡し、API サーバーには設定しません。

実行モード、環境変数、旧 chunisupport-image-batch からの切り替え手順は [ジャケット画像バッチ](docs/image_batch.md) を参照してください。

## プレイヤーデータ再計算バッチ

`go run ./cmd/recalculate-player-data` は最新マスタに基づいて全プレイヤーのRatingとOVER POWERを再計算します。MySQLアドバイザリロックで多重起動を防ぎ、プレイヤー単位のトランザクションで処理します。運用ではJST 07:00（UTC 22:00）前後を避け、cronまたはsystemd timerから1日1回起動してください。管理画面（`POST /internal/admin/player-data-batch/jobs`）からも実行でき、CLI・管理画面のどちらの実行も履歴に記録します。楽曲を削除・復活したときは、再計算バッチの完了後に譜面統計バッチを実行すると、OVER POWER・順位・統計のレーティング帯が新しい状態に揃います。続けて静的データ出力バッチを引数なしと `--chart-stats` 付きで1回ずつ実行すると、公開静的JSON（楽曲・譜面統計）も新しい状態に揃います。次の出力が成功するまで以前のJSONが配信されるため、削除・復活はメンテナンス中に行い、メンテナンス明けまでにこれらを終えてください。cronと、`OnCalendar=` にタイムゾーンを書かないsystemd timerはサーバーのタイムゾーンで動くため、UTCのサーバーではUTCに換算した時刻を指定します。`OnCalendar=` に `Asia/Tokyo` を書いた場合はJSTの時刻をそのまま指定します（[サーバー構築手順](docs/server_setup.md) の「cronの時刻の注意」を参照）。

バッチは開始時に、計算に使うマスタ項目（バージョン、楽曲の配信日・削除・WORLD'S END・`official_idx`、譜面の楽曲・難易度名・譜面定数、枠ID）と `info.PlayerRecalculationLogicVersion` からSHA-256のフィンガープリントを求めます。マスタ項目と処理対象のプレイヤーID上限は読み取り専用の単一 REPEATABLE READ トランザクションでまとめて取得するため、取得中にマスタ編集がコミットされても1回の実行で異なる世代のマスタは混在しません。再計算に成功したプレイヤーには `players.recalculated_master_fingerprint` へその値を記録し、次回以降は記録が一致するプレイヤーを処理対象から除外します。登録と未解禁曲の更新は計算値を変更する際に記録を `NULL` に戻し、楽曲削除に伴う未解禁登録の一括削除も影響するプレイヤーの記録を `NULL` に戻すため、次回のバッチで再計算されます。データ引き継ぎで作成したプレイヤーは記録が `NULL` のまま作成されます。Rating・OVER POWER・枠構築の計算結果が変わる修正をした場合は、`info.PlayerRecalculationLogicVersion` の値を上げて全プレイヤーを再計算させてください。緊急時は `UPDATE players SET recalculated_master_fingerprint = NULL` でも全員を再計算対象に戻せます。mysql CLI などで手作業の SQL を実行する場合は、最初にセッションのタイムゾーンを UTC にしてください（[手作業SQLのタイムゾーン](docs/configuration.md#手作業sqlのタイムゾーン)）。

APIとバッチは `players.recalculated_master_fingerprint` を読み書きするため、マイグレーション `000055` を適用してから新しいバイナリをデプロイしてください。適用直後はすべての記録が `NULL` のため、初回のバッチは全プレイヤーを再計算します。

枠を再構築するときは、現在の枠との差分（外す譜面と、枠または順位が変わる譜面）だけを更新し、変更のない成績行には書き込みません。終了ログの `slots_unchanged` は、再構築したが枠が変わらなかった件数です。

現行バージョンのプレイヤーの正常な公式本枠は保持します。対象となる通常譜面の記録があるのに `best` / `new` 本枠が両方とも空の場合、本枠に削除済み楽曲の記録がある場合、または本枠の件数超過、`slot_order` の未設定・範囲外・重複を検出した場合は、旧バージョンのプレイヤーと同様に対象となる通常譜面のスコアから枠を再構築し、RatingとOVER POWERを更新します。この修復はバッチ失敗として扱わず、再構築した推定枠は次回のプレイヤーデータ登録時に公式枠へ置き換わります。候補枠だけの不正では再構築しません。

Playerの既存データは、同一トランザクション内で更新用検索により集約全体をロックし、集約メソッドで変更して `PlayerRepository.Save` で保存します。関連する成績・未解禁曲の読み書きもPlayerロック取得後に行い、コミットまで保持します。ユーザー行も変更する通常登録は「ユーザー → Player → 関連レコード」の順にロックし、バッチと未解禁曲更新はPlayerから開始してユーザー行をロックしません。

`Save` はプロフィール、公式指標、計算レーティング3項目、OVER POWER値、取得日時、更新日時、再計算済みフィンガープリントを保存します。ID・所有ユーザー・作成日時は作成後に変更せず、OVER POWER割合は永続化しない派生値です。公式指標と取得日時は通常登録が変更し、公式指標の履歴も同じトランザクションで保存します。再計算は計算レーティングとOVER POWER値、未解禁曲更新はOVER POWER値を変更し、それ以外はロック後の最新値を維持します。再計算と未解禁曲更新では取得日時・更新日時を変更しません。

バッチは一覧取得時とPlayerロック取得後の `data_collected_at` を比較し、異なる場合は競合、行がない場合は削除済みとしてスキップします。取得日時を変えない未解禁曲更新は競合扱いにせず、Playerロック取得後の最新状態で再計算します。再計算値が保存済みの値と同じ場合も成功とし、スロットの変更とPlayer保存は一緒にコミットまたはロールバックします。

## テスト

全テストの実行には MySQL 8.4 が必要です。Docker が使えるローカル環境では、次のコマンドで MySQL 8.4 を一時起動できます。

```bash
docker run --rm -d --name chunisupport-test-mysql -e MYSQL_ROOT_PASSWORD=local-ci-test-only -e MYSQL_ROOT_HOST=% --tmpfs /var/lib/mysql -p 127.0.0.1:3307:3306 mysql:8.4
```

起動を待ってから、接続先を `TEST_MYSQL_DSN` に指定して全テストを実行します。稼働済みの MySQL 8.4 を使う場合も同じです。終わったら `docker rm -f chunisupport-test-mysql` でコンテナを削除します。

```bash
TEST_MYSQL_DSN='root:local-ci-test-only@tcp(127.0.0.1:3307)/' go test -count=1 -timeout=20m ./...
```

テストごとに専用データベースを作り、`migration/mysql` の全 up マイグレーションを適用します。終了時には作成したデータベースを削除します。接続ユーザーにはデータベースの作成・削除、マイグレーションの適用（EVENT を含む）、並行更新テスト用の `performance_schema.data_lock_waits` / `data_locks` の参照権限が必要です。CI も専用の MySQL 8.4 サービスで全テストを実行します。

`TEST_MYSQL_DSN` を設定せずに `go test ./...` を実行すると、MySQL 結合テストはスキップされます。従来の `PLAYER_PERSISTENCE_MYSQL_DSN` と `COURSE_CONCURRENCY_MYSQL_DSN` も、それぞれプレイヤーとコースの並行更新テストで引き続き利用できます。`TEST_MYSQL_DSN` が設定されている場合はそちらを優先します。

## 楽曲名順フォルダの所属設定

`songs.name_folder_id` は NOT NULL で、初期値は「数字」フォルダです。通常の楽曲バッチが全楽曲の読みから所属を再判定し、正しい所属へ設定・補正します。読み・曲名に変更がない楽曲、削除済み楽曲、WORLD'S ENDも対象です。API起動時には補完しません。

既存データがある環境では、APIと定期実行中の楽曲バッチを停止して、次の順に実行してください。`<DATABASE_URL>` は対象DBのMySQL接続URL、`<APP_ENV>` は対象環境です。マイグレーションの接続URLと、楽曲バッチが使用するDB設定が同じDBを指すことを確認してください。

```bash
migrate -database "<DATABASE_URL>" -path migration/mysql up
APP_ENV="<APP_ENV>" go run ./cmd/song-batch
```

楽曲バッチには対象環境の通常実行オプションを指定してください。マイグレーション適用直後からバッチが完了するまでは、既存楽曲の所属が初期値の「数字」になります。バッチ実行後にAPIと定期実行を再開し、楽曲JSONを配信する静的データも再生成してください。
