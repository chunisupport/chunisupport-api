# chunisupport-api API仕様書

このドキュメントは `chunisupport-api` が提供する内部API(`/internal` プレフィックス)、公開API(`/v1` プレフィックス)、chunirec互換API(`/compat/chunirec/2.0` プレフィックス)、reiwa互換API(`/compat/reiwa/1` プレフィックス)の仕様をまとめたものです。


## ベースURLと環境

アプリケーションは `.config/<APP_ENV>.settings.json` の `app_port` で待ち受けポートを決定します。`APP_ENV=<name> go run ./cmd/api` で環境を切り替えます。APIレスポンスの日時は同設定の `timezone` で指定したIANAタイムゾーンへ変換され、内部処理とDB保存ではUTCを使用します。日時はRFC3339で返され、UTC固定の`Z`ではなく設定に応じたオフセット（例: `+09:00`）になります。

ローカル開発の例: `.config/<APP_ENV>.settings.json` で `app_port: 3002` を指定している場合、`http://localhost:3002`

主要なパス構成:

- 監視用API: `http://localhost:<app_port>/`
- 内部向けAPI: `http://localhost:<app_port>/internal`
- 公開API (APIトークン認証): `http://localhost:<app_port>/v1`
- chunirec互換API (APIトークン認証): `http://localhost:<app_port>/compat/chunirec/2.0`
- reiwa互換API (APIトークン認証): `http://localhost:<app_port>/compat/reiwa/1`

## CORS

すべてのエンドポイントでCORSが有効です。基本設定は `cors.*` を参照してください（設定方法は `docs/configuration.md` を参照）。
ただし `GET /healthz`、`OPTIONS /healthz`、`POST /internal/player-data/temp`、`OPTIONS /internal/player-data/temp`、`GET /internal/player-data/missing-notes-charts`、`OPTIONS /internal/player-data/missing-notes-charts`、`GET /internal/system/status`、`OPTIONS /internal/system/status` は、設定された許可オリジンに加えて `https://new.chunithm-net.com` も常に許可します。

メンテナンス中の待機時間をブラウザから参照できるよう、CORSの公開レスポンスヘッダーには `Retry-After` を含みます。
ブラウザから相関IDを送受信できるよう、`X-Request-ID` を許可リクエストヘッダーおよび公開レスポンスヘッダーに含みます。

## 認証

### 内部API (`/internal`)

- 認証必須エンドポイントでは `Authorization: Bearer <Firebase ID Token>` を送信します。
- 認証必須エンドポイントでは Firebase ID トークンを検証し、ユーザー情報をリクエストコンテキストに格納します。
- Bearer 任意のエンドポイントでは、未認証時にレートリミットが適用されます。
- `token` Cookie や独自セッションは使用しません。

### 公開API (`/v1`, `/compat/chunirec/2.0`, `/compat/reiwa/1`)

- `Authorization: Bearer <token>` ヘッダーで API トークンを送信します。
- `/v1`、`/compat/chunirec/2.0`、`/compat/reiwa/1` はすべて API トークン認証です。
- トークンは `/internal/auth/api-tokens` で1ユーザーあたり最大10個まで発行できます。権限は `read`（参照系APIのみ）または `read_write`（参照系・更新系API）です。発行済みトークンに有効期限はありません。
- `read_write` の新規発行はEDITORまたはADMINに限られます。PLAYERやEXTDEVは `read` のみ発行できます。
- `read_write` はユーザーのアカウント権限を拡張しません。更新系APIはAPIトークンの権限とユーザーのEDITOR以上のロールの両方が必要です。

## レートリミット（現行実装値）

ルーター実装（`internal/app/routes.go`、`internal/app/routes_internal.go`）および定数定義（`internal/info/info.go`）に基づく主要なレートリミットは以下です。

- `/internal/auth/login`: **1分あたり10回/IP**
- `/internal/auth/signup`: **1分あたり5回/IP**
- `PUT /internal/me/x-account`: **1分あたり10回/ユーザー**
- `PUT /internal/me/comment`: **1分あたり10回/ユーザー**
- `POST /internal/songs/:id/reports`、`POST /internal/worldsend-songs/:id/reports`: **2つのエンドポイント合計で1分あたり10回/ユーザー**
- `/internal/friends` のフレンド操作（申請・承認・拒否・取り消し・解除）: **5つのエンドポイント合計で1分あたり30回/ユーザー**
- `/internal/player-data/missing-notes-charts`: **1分あたり60回/IP**（認証不要のため常にIP単位。公開参照系の匿名IP枠と共有）
- `/internal/player-data/temp`: **1分あたり30回/IP**
- `/internal/player-data/commit`: **30秒あたり1回/ユーザー**（本人確認を求める `409 confirmation_required` は数えません）。確認要求も含めた試行回数は **30秒あたり10回/ユーザー** までです
- `/internal/users/*`、`/internal/songs/*`、`/internal/worldsend-songs/*`、`/internal/courses` の公開参照系、および `/internal/best-slot-rankings`（Firebase Bearer任意）: **未認証時のみ1分あたり60回/IP**
- 内部APIの認証済み参照系（`GET /internal/me/*`、`GET /internal/app-announcements`、`GET /internal/friends/*`、`/internal/friend-rankings/*`、`/internal/friend-comparisons/*`、`GET /internal/users/:username/record/play-history`、および上記の公開参照系を認証済みで呼んだ場合）: **全エンドポイント合計で1分あたり300回/ユーザー**
- `/v1/*`: **15分あたり150回（PLAYER） / 3,000回（EDITOR/EXTDEV） / 150,000回（ADMIN）**
- `/compat/chunirec/2.0/*`: **`/v1` と同一**
- `/compat/reiwa/1/*`: **`/v1` と同一**

IP単位の制限では、IPv4はアドレスごと、IPv6は `/64` ごとに1つの送信元として数えます。

重い参照処理には、回数制限に加えて同時実行数の上限があります。対象は `/internal/friend-rankings/*`、`/internal/friend-comparisons/*`、`GET /internal/users/:username`、`GET /internal/users/:username/record`、`GET /internal/best-slot-rankings`、`GET /v1/users/:username`、`GET /compat/chunirec/2.0/records/showall` です。上限は内部API・外部APIを合わせた共通の枠です。処理中のリクエストが **1送信元あたり2本**（認証済みはユーザー単位、未認証はIP単位）または **全体で12本** に達している間は、待機せずに `429 too_many_requests` を返します。

回数制限と同時実行数の上限は、どちらもAPIプロセスのメモリ上で数えます。「全体」「共通の枠」は1つのAPIプロセス内での上限です。APIを複数プロセスで起動すると、サービス全体の上限はプロセス数に比例して増えます。

実際の制限値を変更した場合は、`internal/info/info.go` と本ドキュメントの両方を更新してください。

## 共通リクエスト仕様

JSONボディを受け取るエンドポイントは、原則として `BindStrictJSON` でデコードします。

- `Content-Type` は `application/json` が必須です（`; charset=utf-8` などのパラメータ付きも可）。欠落や不一致は 400 です。
- 未知フィールドは拒否します。
- 先頭のJSON値の後に別のJSON値が続く場合は拒否します。
- 構文不正なJSONは 400 です。

例外:

- `POST /internal/player-data/temp`: 受付時はJSONをデコードしないため、構文不正でも 201 を返します。デコードは `POST /internal/player-data/commit` の実行時に行い、公式エクスポートJSONの前方互換のため未知フィールドは無視してフィールド名を警告ログに記録し、構文不正は 400 です。
- `DELETE /internal/me/locked-songs/:id`: JSONボディではなく path / query をバインドします。

## 共通レスポンス仕様

- コンテンツタイプは `application/json`。
- すべてのHTTPレスポンスに相関ID `X-Request-ID` を付けます。クライアントが妥当な `X-Request-ID`（先頭は英数字、以降は英数字・`.`・`_`・`-`、128文字以内）を送った場合はその値を使い、未指定または形式・長さが不正な場合はサーバーがUUIDを生成して置き換えます。同じ値をアクセスログと、リクエストコンテキスト付きのアプリケーションログの `request_id` に記録します。
- すべてのHTTPレスポンスに `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Content-Security-Policy: default-src 'none'; frame-ancestors 'none'`、`Referrer-Policy: no-referrer` を付けます。`Strict-Transport-Security` はCloudflareが付けます。付与元と確認手順は[サーバー新設手順](server_setup.md#6-セキュリティヘッダー)を参照してください。
- カスタムエラーハンドラーは以下形式を返します。

```json
{
  "error": {
    "status": 401,
    "code": "invalid_token",
    "message": "...",
    "details": [
      {
        "field": "username",
        "message": "5〜50文字の小文字英数字とアンダーバーで、英数字を1文字以上含めて入力してください。"
      }
    ]
  }
}
```

`error` オブジェクト内の `code` フィールドには機械処理しやすいスネークケースのエラーコードが入ります。`status` フィールドにはHTTPステータスコードが入ります。`validation_failed` の場合のみ、入力フォーマット修正のための安全な `message` と `details` を返すことがあります（認証成否や内部状態などの機微情報は含みません）。

## エラーコード一覧（主要）

主要なエラーコードは以下の通りです。全一覧は `internal/app/apierror/codes.go` を参照してください。

| エラーコード | 説明 |
| --- | --- |
| `bad_request` | リクエスト形式不正（JSONパースエラーなど） |
| `validation_failed` | 入力バリデーション失敗 |
| `unauthorized` | 認証が必要 |
| `invalid_token` | トークンが不正 |
| `invalid_turnstile_token` | Turnstile トークンが不正、または hostname / action が一致しない |
| `missing_token` | トークン未指定 |
| `forbidden` | 権限不足 |
| `invalid_credentials` | 認証情報不正 |
| `firebase_uid_already_linked` | Firebase UID が他ユーザーまたは削除済みユーザーに連携済み |
| `firebase_account_unchanged` | ログイン用アカウントの変更先が現在と同じ |
| `last_admin_cannot_delete_account` | 最後の ADMIN は退会できない |
| `invalid_api_token_permission` | APIトークン権限が不正 |
| `username_empty` | ユーザー名が空 |
| `username_too_short` | ユーザー名が短すぎる |
| `username_too_long` | ユーザー名が長すぎる |
| `username_invalid_char` | ユーザー名に使用できない文字が含まれる |
| `comment_too_long` | プロフィールコメントが100コードポイントを超えている |
| `comment_invalid_char` | プロフィールコメントに制御文字などの不正な文字を含む |
| `comment_inappropriate` | プロフィールコメントが内容判定で不適切とされた |
| `comment_moderation_unavailable` | OpenAI Moderation API の障害などでプロフィールコメントの内容を判定できない |
| `not_found` | エンドポイントが見つからない |
| `too_many_requests` | レートリミット超過、または同時実行数の上限超過 |
| `service_unavailable` | サービス利用不可（DB接続失敗など） |
| `maintenance_mode` | APIメンテナンス中の利用制限 |
| `internal_error` | 予期しないサーバーエラー |
| `friendship_limit_exceeded` | フレンド枠の上限超過 |
| `friendship_conflict` | 既に申請中またはフレンド成立済み |
| `confirmation_required` | 一時保存したプレイヤーデータの確定前に本人確認が必要 |
| `friend_request_not_found` | 対象のフレンド申請が見つからない（対象ユーザーが存在しない場合を含む） |
| `friend_not_found` | 承認済み双方向フレンドではない |
| `friend_score_comparison_unavailable` | 承認済みフレンドだが自分または相手がプレイヤー未連携 |
| `x_account_not_linked` | ログイン中の Firebase ユーザーに X が連携されていない |
| `invalid_x_credentials` | X のアクセストークンが拒否された、または連携中とは別の X アカウントのトークン |
| `x_api_unavailable` | X API の障害・回数制限などで本人情報を取得できない |

## メンテナンスモード

メンテナンスモード全体の振る舞いと運用上の規則は、[メンテナンスモード仕様](maintenance_mode.md) を参照してください。本節では、API利用者向けのアクセス制御とレスポンス形式を示します。

### メンテナンス中のアクセス制御

| 利用者 | 通常のエンドポイント | 状態変更 |
| --- | --- | --- |
| ADMIN | 利用可 | 利用可 |
| EDITOR | 利用可 | 不可 |
| PLAYER | `503 Service Unavailable` | 不可 |
| EXTDEV | `503 Service Unavailable` | 不可 |
| 未認証・不正な認証情報 | `503 Service Unavailable` | 不可 |

ADMIN / EDITORの判定は、`/internal` と `/` ではFirebase IDトークン、`/v1`、`/compat`、`/version` ではAPIトークンを使用します。スタッフとしてメンテナンスゲートを通過しても、各エンドポイントに既存の権限要件がある場合は、その認可を引き続き適用します。

次のリクエストはメンテナンスゲートの例外です。

- すべての `OPTIONS` リクエスト
- `GET /healthz`
- `GET /internal/system/status`
- `GET /internal/songs/updated-at`
- `POST /internal/auth/login`

`POST /internal/auth/signup` は例外ではなく、メンテナンス中はスタッフ以外に `503 maintenance_mode` を返します。未登録パスはメンテナンス中も `404 not_found` を返します。

ログインでは既存のレートリミット、Turnstile検証、Firebase認証を維持します。認証に成功したADMIN / EDITORはログインでき、PLAYER / EXTDEVは `503 maintenance_mode` になります。認証に失敗した場合は、メンテナンス状態にかかわらず従来の認証エラーを返します。

### 標準APIのメンテナンス応答

互換API以外のメンテナンス中の利用制限では、次のレスポンスを返します。コメントはこのレスポンスに含めず、`GET /internal/system/status` から取得してください。

```http
HTTP/1.1 503 Service Unavailable
Retry-After: 60
Cache-Control: no-store
Content-Type: application/json
```

```json
{
  "error": {
    "status": 503,
    "code": "maintenance_mode"
  }
}
```

### 互換APIのエラー応答

`/compat/chunirec/2.0` と `/compat/reiwa/1` は、互換元の仕様に合わせて次の形式でエラーを返します。本文にエラーコード文字列（`missing_token` など）は含めません。

```json
{
  "error": {
    "code": 404,
    "message": "not found.",
    "additional_message": ""
  }
}
```

| HTTPステータス | `message` | 主な発生条件 |
| ---- | ---- | ---- |
| 400 | `bad request.` | 互換元仕様との対応のため定義（入力検証エラーは422扱いで503になるため、現行では通常発生しない） |
| 403 | `invalid token.` | APIトークン未指定・無効 |
| 404 | `not found.` | 対象の楽曲・ユーザーが存在しない、未登録パス、登録済みパスへのメソッド不一致 |
| 405 | `the requested method is not allowed.` | 互換元仕様との対応のため定義（現行ルーティングではメソッド不一致も404） |
| 429 | `too many requests.` | レートリミット超過、または同時実行数の上限超過 |
| 503 | `service unavailable.` | メンテナンス中、および上記以外のすべてのエラー |

互換元の仕様は上記6種類のステータスだけを定義しています。APIトークン未指定・無効（標準APIの401）は、互換元と同じ `403 invalid token.` で返します。クエリパラメータの入力検証エラー（422）、サーバー内部エラー（500）など、それ以外は `503 service unavailable.` に変換します。

未登録パスとメソッド不一致は、APIトークン認証・メンテナンス判定より前に `404 not found.` を返します。クライアント切断時は応答が届かないため、互換形式へ変換せずHTTP 499として記録します。

### 互換APIのメンテナンス応答

`/compat/chunirec/2.0` と `/compat/reiwa/1` は、それぞれの既存互換エラー形式を維持します。`Retry-After: 60` と `Cache-Control: no-store` は標準APIと同様に付与します。

```json
{
  "error": {
    "code": 503,
    "message": "service unavailable.",
    "additional_message": ""
  }
}
```

## マスターデータ概要

主なマスタ定義は `migration/mysql/000001_init_schema.up.sql` に記載されています。

## エンドポイント一覧

| パス | メソッド | 認証 | 概要 |
| ---- | -------- | ---- | ---- |
| `/` | GET | 通常時不要 | アプリケーション名とビルド日を返します。メンテナンス中はFirebase認証済みのADMIN / EDITORのみ利用可 |
| `/healthz` | GET | 不要 | 外部監視向けの軽量な死活チェック |
| `/badges/users/:username/rating` | GET | 不要 | Shields.io向けの公式RATINGバッジ情報 |
| `/badges/users/:username/rating-calculated` | GET | 不要 | Shields.io向けの計算RATING（小数4桁）バッジ情報 |
| `/badges/users/:username/overpower` | GET | 不要 | Shields.io向けの公式OVER POWER絶対値バッジ情報 |
| `/badges/users/:username/overpower-percent` | GET | 不要 | Shields.io向けの公式OVER POWER割合バッジ情報 |
| `/version` | GET | APIトークン(ADMIN) | APIのバージョン識別子取得（`read` / `read_write`いずれも可） |
| `/internal/system/status` | GET | 不要 | APIの運用状態とメンテナンスコメントを取得 |
| `/internal/app-announcements` | GET | Firebase Bearer | 配信中の期間限定のお知らせを取得 |
| `/internal/auth/login` | POST | Firebase Bearer + Turnstile | Firebase IDトークンとTurnstileでログイン検証 |
| `/internal/auth/signup` | POST | Firebase Bearer + Turnstile | Firebase IDトークンで初回ユーザー登録 |
| `/internal/auth/api-tokens` | GET | Firebase Bearer | APIトークン一覧取得 |
| `/internal/auth/api-tokens` | POST | Firebase Bearer | 名前付きAPIトークン発行 |
| `/internal/auth/api-tokens/:id` | PATCH | Firebase Bearer | APIトークン名変更 |
| `/internal/auth/api-tokens/:id` | DELETE | Firebase Bearer | APIトークン削除 |
| `/internal/admin/build-info` | GET | Firebase Bearer (ADMIN+) | 管理者画面向けAPIビルド情報取得 |
| `/internal/admin/user-stats` | GET | Firebase Bearer (ADMIN+) | 管理者画面向けユーザー集計取得 |
| `/internal/admin/versions` | GET / POST | Firebase Bearer (ADMIN+) | バージョン全件一覧・追加 |
| `/internal/admin/versions/:id` | PUT / DELETE | Firebase Bearer (ADMIN+) | バージョン改名・削除 |
| `/internal/admin/chart-rankings/songs/:id/charts/:difficulty` | GET | Firebase Bearer (ADMIN+) | 通常譜面の全ユーザーランキング上位100件取得 |
| `/internal/admin/chart-rankings/worldsend-songs/:id` | GET | Firebase Bearer (ADMIN+) | WORLD'S END譜面の全ユーザーランキング上位100件取得 |
| `/internal/admin/course-rankings/:id` | GET | Firebase Bearer (ADMIN+) | コースの全ユーザーランキング上位100件取得 |
| `/internal/admin/rating-rankings` | GET | Firebase Bearer (ADMIN+) | 計算レートの全ユーザーランキング上位100件取得 |
| `/internal/admin/overpower-rankings` | GET | Firebase Bearer (ADMIN+) | 計算 OVER POWER の全ユーザーランキング上位100件取得 |
| `/internal/admin/maintenance` | PUT | Firebase Bearer (ADMIN+) | メンテナンス状態を開始・開始予約・終了 |
| `/internal/admin/maintenance/schedule` | DELETE | Firebase Bearer (ADMIN+) | 開始前のメンテナンス予約を取り消し |
| `/internal/admin/chart-constant-research` | GET | Firebase Bearer (ADMIN+) | 譜面定数調査サイトへの送信設定を取得 |
| `/internal/admin/chart-constant-research` | PUT | Firebase Bearer (ADMIN+) | 譜面定数調査サイトへの送信を有効化・無効化 |
| `/internal/admin/app-announcements` | GET / POST | Firebase Bearer (ADMIN+) | お知らせの全件一覧・追加 |
| `/internal/admin/app-announcements/:id` | PUT / DELETE | Firebase Bearer (ADMIN+) | お知らせの更新・削除 |
| `/internal/admin/song-batch/jobs` | GET / POST | Firebase Bearer (ADMIN+) | 楽曲バッチの実行履歴取得・実行 |
| `/internal/admin/song-batch/jobs/:id` | GET | Firebase Bearer (ADMIN+) | 楽曲バッチジョブの状態取得 |
| `/internal/admin/song-batch/schedule` | GET / PUT | Firebase Bearer (ADMIN+) | 楽曲バッチの定期実行の停止状態を取得・切り替え |
| `/internal/admin/song-batch/datasources` | GET | Firebase Bearer (ADMIN+) | 楽曲バッチのデータソース設定の一覧取得 |
| `/internal/admin/song-batch/datasources/:type` | PUT | Firebase Bearer (ADMIN+) | 楽曲バッチのデータソースの利用有無・取得先を変更 |
| `/internal/admin/chart-stats-batch/jobs` | GET / POST | Firebase Bearer (ADMIN+) | 譜面統計バッチの実行履歴取得・実行 |
| `/internal/admin/chart-stats-batch/jobs/:id` | GET | Firebase Bearer (ADMIN+) | 譜面統計バッチジョブの状態取得 |
| `/internal/admin/player-data-batch/jobs` | GET / POST | Firebase Bearer (ADMIN+) | プレイヤーデータ再計算バッチの実行履歴取得・実行 |
| `/internal/admin/player-data-batch/jobs/:id` | GET | Firebase Bearer (ADMIN+) | プレイヤーデータ再計算バッチジョブの状態取得 |
| `/internal/me` | GET | Firebase Bearer | 自身のユーザー情報 |
| `/internal/me/privacy` | PUT | Firebase Bearer | 非公開設定更新 |
| `/internal/me` | DELETE | Firebase Bearer + X-Reauth-Token | アカウント物理削除 |
| `/internal/me/player-data/latest-update` | GET | Firebase Bearer | 自分の最新プレイヤーデータ登録結果を取得 |
| `/internal/me/player-data/updates` | GET | Firebase Bearer | 自分の直近5件のプレイヤーデータ登録結果を取得 |
| `/internal/me/player-data` | DELETE | Firebase Bearer | プレイヤー連携を解除し、プレイヤー関連レコードを削除 |
| `/internal/me/chunirec-date-correction/preview` | POST | Firebase Bearer | chunirecの記録日時補正をプレビュー |
| `/internal/me/chunirec-date-correction/apply` | POST | Firebase Bearer | プレビューした記録日時補正を確定 |
| `/internal/me/locked-songs` | POST | Firebase Bearer | 自分の未解禁曲を登録 |
| `/internal/me/locked-songs/batch` | POST | Firebase Bearer | 自分の未解禁曲をまとめて登録・解除 |
| `/internal/me/locked-songs/:id` | DELETE | Firebase Bearer | 自分の未解禁曲を解除 |
| `/internal/me/favorite-songs` | POST | Firebase Bearer | 自分のお気に入り楽曲を登録 |
| `/internal/me/favorite-songs/:id` | DELETE | Firebase Bearer | 自分のお気に入り楽曲を解除 |
| `/internal/friends` | GET | Firebase Bearer | フレンド一覧取得 |
| `/internal/friends/:username` | DELETE | Firebase Bearer | フレンド解除 |
| `/internal/friends/requests` | POST | Firebase Bearer | username完全一致でフレンド申請 |
| `/internal/friends/requests/received` | GET | Firebase Bearer | 自分宛てのフレンド申請一覧取得 |
| `/internal/friends/requests/sent` | GET | Firebase Bearer | 自分が送ったフレンド申請一覧取得 |
| `/internal/friends/slots` | GET | Firebase Bearer | フレンド枠の上限と使用数取得 |
| `/internal/friends/requests/:username/accept` | POST | Firebase Bearer | フレンド申請承認 |
| `/internal/friends/requests/:username/reject` | POST | Firebase Bearer | フレンド申請拒否 |
| `/internal/friends/requests/:username` | DELETE | Firebase Bearer | 自分が送ったフレンド申請取り消し |
| `/internal/friend-rankings/songs/:id/charts/:difficulty` | GET | Firebase Bearer | 通常譜面のフレンドランキング取得 |
| `/internal/friend-rankings/worldsend-songs/:id` | GET | Firebase Bearer | WORLD'S END譜面のフレンドランキング取得 |
| `/internal/friend-rankings/courses/:id` | GET | Firebase Bearer | コースのフレンドランキング取得 |
| `/internal/friend-comparisons/:username/charts/:difficulty` | GET | Firebase Bearer | 承認済みフレンドとの指定難易度スコア比較 |
| `/internal/friend-comparisons/:username/worldsend` | GET | Firebase Bearer | 承認済みフレンドとのWORLD'S ENDスコア比較 |
| `/internal/player-data/missing-notes-charts` | GET | なし | ノーツ数が未設定または0の譜面一覧を取得 |
| `/internal/player-data/temp` | POST | なし | 未ログインでプレイヤーデータを一時受付（gzip JSON） |
| `/internal/player-data/commit` | POST | Firebase Bearer | 一時受付したプレイヤーデータを確定保存 |
| `/internal/me/rating-rank/neighbors` | GET | Firebase Bearer | 自分の計算レート順位と前後のプレイヤーを取得 |
| `/internal/me/overpower-rank/neighbors` | GET | Firebase Bearer | 自分の計算 OVER POWER 順位と前後のプレイヤーを取得 |
| `/internal/me/goals` | GET | Firebase Bearer | 目標一覧を取得 |
| `/internal/me/goals` | POST | Firebase Bearer | 目標を作成 |
| `/internal/me/goals/order` | PUT | Firebase Bearer | 目標を並び替え |
| `/internal/me/goals/:id` | PUT | Firebase Bearer | 目標を更新 |
| `/internal/me/goals/:id` | DELETE | Firebase Bearer | 目標を削除 |
| `/internal/me/goal-groups` | GET | Firebase Bearer | 目標グループ一覧を取得 |
| `/internal/me/goal-groups` | POST | Firebase Bearer | 目標グループを作成 |
| `/internal/me/goal-groups/order` | PUT | Firebase Bearer | 目標グループを並び替え |
| `/internal/me/goal-groups/:id` | PUT | Firebase Bearer | 目標グループ名を更新 |
| `/internal/me/goal-groups/:id` | DELETE | Firebase Bearer | 目標グループを削除 |
| `/internal/me/record-filters` | GET | Firebase Bearer | 保存済みレコードフィルタ一覧を取得 |
| `/internal/me/record-filters` | POST | Firebase Bearer | レコードフィルタを保存 |
| `/internal/me/record-filters/:id` | PUT | Firebase Bearer | 保存済みレコードフィルタを更新 |
| `/internal/me/record-filters/:id` | DELETE | Firebase Bearer | 保存済みレコードフィルタを削除 |
| `/internal/me/comment` | PUT | Firebase Bearer | プロフィールコメントを保存・削除（`profile_comment` が有効なときだけ登録） |
| `/internal/me/x-account` | GET | Firebase Bearer | 保存済みの X アカウント（数値IDとユーザー名）を取得 |
| `/internal/me/x-account` | PUT | Firebase Bearer | X のアクセストークンで本人のユーザー名を取得し直して保存 |
| `/internal/users/` | GET | Firebase Bearer (ADMIN+) | 全ユーザー一覧取得（プライベート・プレイヤー未紐付けを含む） |
| `/internal/users/:username/comment` | GET | Firebase Bearer (任意) | 閲覧可能なユーザーのプロフィールコメントを取得（`profile_comment` が有効なときだけ登録） |
| `/internal/users/:username/profile` | GET | Firebase Bearer (任意) | ユーザー名とプレイヤー情報のみ取得 |
| `/internal/users/:username/profile/rating-rank` | GET | Firebase Bearer (任意) | 計算レートと計算 OVER POWER の順位取得 |
| `/internal/users/:username/updated-at` | GET | Firebase Bearer (任意) | ユーザー関連データの最終更新日時のみ取得 |
| `/internal/users/:username/rating` | GET | Firebase Bearer (任意) | レーティング枠のみ取得 |
| `/internal/users/:username/rating-op-history` | GET | Firebase Bearer (任意) | 公式RATING・公式OVER POWER・公式OP%履歴取得 |
| `/internal/users/:username/record` | GET | Firebase Bearer (任意) | レコード枠のみ取得 |
| `/internal/users/:username/record/play-history` | GET | Firebase Bearer | 直近プレイ履歴取得 |
| `/internal/users/:username/record/songs/:id` | GET | Firebase Bearer (任意) | 通常楽曲1曲分のレコード取得 |
| `/internal/users/:username/record/songs/:id/:difficulty/history` | GET | Firebase Bearer (任意) | 通常譜面スコア履歴取得 |
| `/internal/users/:username/record/worldsend-songs/:id` | GET | Firebase Bearer (任意) | WORLD'S END楽曲1曲分のレコード取得 |
| `/internal/users/:username/record/worldsend-songs/:id/history` | GET | Firebase Bearer (任意) | WORLD'S ENDスコア履歴取得 |
| `/internal/users/:username/locked-songs` | GET | Firebase Bearer (任意) | ユーザーの未解禁曲一覧を取得 |
| `/internal/users/:username/favorite-songs` | GET | Firebase Bearer (任意) | ユーザーのお気に入り楽曲一覧を取得 |
| `/internal/users/:username` | GET | Firebase Bearer (任意) | プロファイルとレコードを一括取得 |
| `/internal/users/:username/permission` | PATCH | Firebase Bearer (ADMIN) | ユーザーの権限変更 |
| `/internal/users/:username/suspicious` | PATCH | Firebase Bearer (ADMIN) | 不審アカウントフラグの変更 |
| `/internal/users/:username` | DELETE | Firebase Bearer (ADMIN+) | ユーザーの物理削除（自分自身は削除不可で403。本人の退会は `DELETE /internal/me`） |
| `/internal/songs/updated-at` | GET | Firebase Bearer (任意) | 楽曲情報キャッシュ用の最終更新日時のみ取得 |
| `/internal/songs` | GET | Firebase Bearer (任意) | WORLD'S END以外の楽曲一覧取得 |
| `/internal/songs/:id` | GET | Firebase Bearer (任意) | 楽曲詳細取得 |
| `/internal/songs/:id/stats/:difficulty` | GET | Firebase Bearer (任意) | 難易度別楽曲統計取得 |
| `/internal/songs/:id/best-slot-stats/:difficulty` | GET | Firebase Bearer (任意) | 難易度別ベスト枠採用統計取得 |
| `/internal/best-slot-rankings` | GET | Firebase Bearer (任意) | ベスト枠平均レート帯別の譜面採用率ランキング取得 |
| `/internal/songs` | POST | Firebase Bearer (ADMIN+) | 楽曲の新規追加 |
| `/internal/songs` | PUT | Firebase Bearer (EDITOR+) | 楽曲情報と譜面情報の一括更新 |
| `/internal/songs/:id` | DELETE | Firebase Bearer (ADMIN+) | 楽曲の論理削除 |
| `/internal/songs/:id/charts/ULTIMA` | DELETE | Firebase Bearer (ADMIN+) | ULTIMA 譜面の物理削除 |
| `/internal/songs/:id/restore` | POST | Firebase Bearer (EDITOR+) | 楽曲の復活 |
| `/internal/songs/:id/reports` | POST | Firebase Bearer | 楽曲・譜面データの誤りや不足を報告 |
| `/internal/worldsend-songs` | GET | Firebase Bearer (任意) | WORLD'S END楽曲一覧取得 |
| `/internal/worldsend-songs/:id` | GET | Firebase Bearer (任意) | WORLD'S END楽曲詳細取得 |
| `/internal/worldsend-songs` | POST | Firebase Bearer (ADMIN+) | WORLD'S END楽曲の新規追加 |
| `/internal/worldsend-songs` | PUT | Firebase Bearer (EDITOR+) | WORLD'S END楽曲情報と譜面情報の一括更新 |
| `/internal/worldsend-songs/:id` | DELETE | Firebase Bearer (ADMIN+) | WORLD'S END楽曲の論理削除 |
| `/internal/worldsend-songs/:id/restore` | POST | Firebase Bearer (EDITOR+) | WORLD'S END楽曲の復活 |
| `/internal/worldsend-songs/:id/reports` | POST | Firebase Bearer | WORLD'S END楽曲・譜面データの誤りや不足を報告 |
| `/internal/honors` | GET | Firebase Bearer (ADMIN+) | 称号一覧取得 |
| `/internal/honors/:id` | GET | Firebase Bearer (ADMIN+) | 称号詳細取得 |
| `/internal/honors` | POST | Firebase Bearer (ADMIN+) | 称号の新規追加 |
| `/internal/honors/:id` | PUT | Firebase Bearer (ADMIN+) | 称号の更新 |
| `/internal/honors/:id` | DELETE | Firebase Bearer (ADMIN+) | 称号の物理削除 |
| `/internal/editor/songs` | GET | Firebase Bearer (EDITOR+) | 編集者向け通常楽曲一覧取得（`is_deleted`, `updated_at`, 譜面の `updated_at` を含む） |
| `/internal/editor/songs/:id` | GET | Firebase Bearer (EDITOR+) | 編集者向け通常楽曲詳細取得（`is_deleted`, `updated_at`, 譜面の `updated_at` を含む） |
| `/internal/editor/worldsend-songs` | GET | Firebase Bearer (EDITOR+) | 編集者向けWORLD'S END楽曲一覧取得（`is_deleted`, `updated_at`, 譜面の `updated_at` を含む） |
| `/internal/editor/worldsend-songs/:id` | GET | Firebase Bearer (EDITOR+) | 編集者向けWORLD'S END楽曲詳細取得（`is_deleted`, `updated_at`, 譜面の `updated_at` を含む） |
| `/internal/editor/song-reports` | GET | Firebase Bearer (EDITOR+) | 未処理の楽曲・譜面データの報告一覧 |
| `/internal/editor/song-reports/:id/accept` | POST | Firebase Bearer (EDITOR+) | 報告を採用して楽曲・譜面に反映 |
| `/internal/editor/song-reports/:id` | DELETE | Firebase Bearer (EDITOR+) | 報告を却下 |
| `/internal/courses/updated-at` | GET | Firebase Bearer (任意) | コースマスタキャッシュ用の最終更新日時のみ取得 |
| `/internal/courses` | GET | Firebase Bearer (任意) | 有効なコース一覧取得 |
| `/internal/courses/:id` | GET | Firebase Bearer (任意) | 有効なコース詳細取得 |
| `/internal/courses/:id/tracks` | PUT | Firebase Bearer (EDITOR+) | コーストラック更新 |
| `/internal/courses/:id/stats` | GET | Firebase Bearer (任意) | コース統計取得 |
| `/internal/courses` | POST | Firebase Bearer (ADMIN+) | コース追加 |
| `/internal/courses/:id` | PUT | Firebase Bearer (EDITOR+) | コース名称・クラス更新 |
| `/internal/courses/:id` | DELETE | Firebase Bearer (ADMIN+) | コース論理削除 |
| `/internal/courses/:id/restore` | POST | Firebase Bearer (EDITOR+) | コース復元 |
| `/internal/editor/courses` | GET | Firebase Bearer (EDITOR+) | 削除済みを含むコース一覧取得 |
| `/internal/editor/courses/:id` | GET | Firebase Bearer (EDITOR+) | 削除済みを含むコース詳細取得 |
| `/internal/users/:username/record/courses` | GET | Firebase Bearer (任意) | ユーザーのコースレコード取得 |
| `/internal/users/:username/record/courses/:id` | GET | Firebase Bearer (任意) | ユーザーのコースレコード1件取得 |
| `/internal/users/:username/record/courses/:id/history` | GET | Firebase Bearer (任意) | コーススコア履歴取得 |
| `/internal/master` | GET | 不要 | フロントエンド向けマスターデータ取得 |
| `/internal/master/permissions` | GET | Firebase Bearer (ADMIN) | 権限一覧取得 |
| `/internal/master/name-folders` | GET | 不要 | 楽曲名順フォルダ一覧取得 |
| `/internal/master/genres` | GET | 不要 | ジャンル一覧取得 |
| `/internal/master/versions` | GET | 不要 | バージョン一覧取得 |
| `/internal/master/honor-types` | GET | 不要 | 称号タイプ一覧取得 |
| `/v1/songs` | GET | APIトークン | 全楽曲一覧取得（WORLD'S END除く） |
| `/v1/songs` | PUT | APIトークン (`read_write`、EDITOR+) | 楽曲情報と譜面情報の一括更新 |
| `/v1/songs/chart-constant` | PATCH | APIトークン (`read_write`、EDITOR+) | 公式IDと難易度接頭辞による譜面定数・定数不明状態の更新 |
| `/v1/songs/:id` | GET | APIトークン | 楽曲詳細取得 |
| `/v1/songs/:id/stats/:difficulty` | GET | APIトークン | 難易度別楽曲統計取得 |
| `/v1/songs/:id/score-history/:difficulty` | GET | APIトークン | 通常譜面スコア履歴取得 |
| `/v1/worldsend-songs` | GET | APIトークン | WORLD'S END楽曲一覧取得 |
| `/v1/worldsend-songs/:id` | GET | APIトークン | WORLD'S END楽曲詳細取得 |
| `/v1/worldsend-songs/:id/score-history` | GET | APIトークン | WORLD'S ENDスコア履歴取得 |
| `/v1/users/:username` | GET | APIトークン | ユーザープロファイルとレコード取得 |
| `/v1/users/:username/rating` | GET | APIトークン | レーティング枠のみ取得 |
| `/v1/users/:username/rating-op-history` | GET | APIトークン | 公式RATING・公式OVER POWER・公式OP%履歴取得 |
| `/v1/courses` | GET | APIトークン | 有効なコースマスタ一覧取得 |
| `/v1/courses/:id` | GET | APIトークン | コースマスタ1件取得 |
| `/v1/courses/:id/score-history` | GET | APIトークン | コーススコア履歴取得 |
| `/v1/courses/:id/stats` | GET | APIトークン | コース統計取得 |
| `/v1/courses` | POST | APIトークン (`read_write`、ADMIN+) | コース追加 |
| `/v1/courses/:id` | PUT | APIトークン (`read_write`、EDITOR+) | コース名称・クラス更新 |
| `/v1/courses/:id/tracks` | PUT | APIトークン (`read_write`、EDITOR+) | コーストラック更新 |
| `/v1/users/:username/records/courses` | GET | APIトークン | ユーザーのコースレコード取得 |
| `/v1/master/versions` | GET | APIトークン | バージョン一覧取得 |
| `/compat/chunirec/2.0/music/showall` | GET | APIトークン | chunirec互換：全楽曲一覧取得 |
| `/compat/chunirec/2.0/music/show` | GET | APIトークン | chunirec互換：1楽曲情報取得 |
| `/compat/chunirec/2.0/records/showall` | GET | APIトークン | chunirec互換：通常譜面全レコード取得 |
| `/compat/chunirec/2.0/records/profile` | GET | APIトークン | chunirec互換：プレイヤープロフィール取得 |
| `/compat/chunirec/2.0/records/rating_data` | GET | APIトークン | chunirec互換：レーティング枠取得 |
| `/compat/chunirec/2.0/users/show` | GET | APIトークン | Deprecated：プレイヤープロフィール取得（レーティングは文字列） |
| `/compat/reiwa/1/chunithm_record/original` | GET | APIトークン | reiwa互換：通常譜面全楽曲一覧取得 |
| `/compat/reiwa/1/chunirec_all.json` | GET | APIトークン | reiwa互換：通常楽曲・WORLD'S END楽曲一覧取得 |
| `/compat/reiwa/1/chunithm_versions.json` | GET | APIトークン | reiwa互換：CHUNITHMバージョン一覧取得 |

---

## Shields.io向けバッジ

### GET `/badges/users/:username/rating`
### GET `/badges/users/:username/rating-calculated`
### GET `/badges/users/:username/overpower`
### GET `/badges/users/:username/overpower-percent`

- **認証**: 不要
- **レートリミット**: 1分間60回/送信元IP・対象ユーザー名。同じユーザー名へのリクエストはバッジの種類を問わずこの枠を共有します。異なるユーザー名のバッジはこの枠を共有しません。濫用防止のため、送信元IP全体にも1分間600回の上限があります。サーバーが同時に記録できる「送信元IP・ユーザー名」の組み合わせ数には上限があり、上限に達している間は新しい組み合わせをこの枠で数えません（送信元IP全体の上限は適用されます）。
- **パスパラメータ**: `username` - 対象ユーザーのユーザー名
- **レスポンス**: Shields.io Endpoint BadgeのJSON形式。プレイヤー未連携、または対象の値が未取得（`null`）の場合は `message: "no data"`、`color: "lightgrey"` を返します。数値のゼロはデータありとして表示します。ユーザーが存在しない場合や非公開の場合は同じ404を返します。認証情報が付いていても常に匿名閲覧の権限で判定します。

| パス末尾 | 参照する保存値 | `label` | `message` の例 |
| --- | --- | --- | --- |
| `/rating` | 公式RATING | `CHUNITHM RATING` | `17.29`（小数2桁固定） |
| `/rating-calculated` | 計算RATING | `CHUNITHM RATING` | `17.2912`（小数4桁固定） |
| `/overpower` | 公式OVER POWER絶対値 | `CHUNITHM OVER POWER` | `96120.12`（小数2桁固定） |
| `/overpower-percent` | 公式OVER POWER割合 | `CHUNITHM OVER POWER` | `76.26%`（小数2桁固定） |

OVER POWERの絶対値・割合にはCHUNITHM-NETから取得した公式値を使い、最新マスタによる再計算は行いません。

RATINGの `color` はそれぞれ表示対象の値に応じたレート色、OVER POWERはポゼッションに応じた色を返します。極（`kiwami`）の色は `#ff4fa8` です。色定義にないポゼッションの場合、OVER POWERの値は維持し、`color` は既定色の `lightgrey` を返します。

```json
{
  "schemaVersion": 1,
  "label": "CHUNITHM RATING",
  "message": "17.29",
  "color": "#3597ed"
}
```

Shields.ioからの利用例（`example` を対象ユーザー名に置き換えます）:

```markdown
![CHUNITHM RATING](https://img.shields.io/endpoint?url=https%3A%2F%2Fapi.chunisupport.net%2Fbadges%2Fusers%2Fexample%2Frating)
![CHUNITHM RATING 小数4桁](https://img.shields.io/endpoint?url=https%3A%2F%2Fapi.chunisupport.net%2Fbadges%2Fusers%2Fexample%2Frating-calculated)
![CHUNITHM OVER POWER](https://img.shields.io/endpoint?url=https%3A%2F%2Fapi.chunisupport.net%2Fbadges%2Fusers%2Fexample%2Foverpower)
![CHUNITHM OVER POWER 割合](https://img.shields.io/endpoint?url=https%3A%2F%2Fapi.chunisupport.net%2Fbadges%2Fusers%2Fexample%2Foverpower-percent)
```

Shields.io側のキャッシュにより、指標・ポゼッションの更新や非公開設定の変更がバッジへ反映されるまで時間がかかる場合があります。

## 監視用エンドポイント

> **警告**: これらのエンドポイントはアプリケーションの稼働状況を確認するために使用されます。本番環境では、不正な情報漏洩を防ぐため、ネットワーク設定（例: ファイアウォール、ロードバランサ）によってアクセスを内部ネットワークや特定のIPアドレスに制限することが強く推奨されます。

### GET `/`
- **認証**: 通常時は不要。メンテナンス中はFirebase IDトークンで認証済みのADMIN / EDITORのみ利用できます。
- **レスポンス**: 通常時とメンテナンス中のADMIN / EDITORには 200 OK で、アプリケーション名とビルド日を返します。リビジョン（Git短縮ハッシュ）は公開しません。それ以外の利用者はメンテナンス中に 503 Service Unavailable (`maintenance_mode`) となります。

```json
{
  "app_name": "chunisupport-api",
  "build_date": "20240528"
}
```

### GET `/healthz`
- **認証**: 不要
- **CORS**:
  - `https://new.chunithm-net.com` からの `GET` / `OPTIONS` を許可します。
  - それ以外の許可オリジンは通常どおり `cors.allow_origins` に従います。
- **チェック内容**: APIプロセスがHTTP応答できることのみを確認します。DBなどの依存サービスは確認しません。
- **レスポンス**:
  - 204 No Content: 空レスポンス。メンテナンス中も同じレスポンスを維持します。

### GET `/version`
- **認証**: APIトークン (`read` / `read_write`) (ADMIN)
- **レスポンス**:
  - 200 OK: APIのビルド識別子とGoバージョンを返します。

```json
{
  "app_name": "chunisupport-api",
  "build_date": "20240528",
  "commit_hash": "a1b2c3d",
  "go_version": "go1.27.0"
}
```

---

## システム状態・メンテナンスエンドポイント

### GET `/internal/system/status`

- **認証**: 不要
- **概要**: APIの運用状態、公開用コメント、開始予約日時、最終更新日時を取得します。
- **メンテナンスゲート**: 例外。通常時・メンテナンス中ともに 200 OK を返します。
- **レスポンスヘッダー**: `Cache-Control: no-store`

通常時:

```json
{
  "status": "operational",
  "comment": "",
  "scheduled_start_at": null,
  "updated_at": "2026-07-26T12:00:00+09:00"
}
```

開始予約中（通常時）:

```json
{
  "status": "operational",
  "comment": "データ更新のためメンテナンスを実施します。",
  "scheduled_start_at": "2026-07-27T03:00:00+09:00",
  "updated_at": "2026-07-26T12:10:00+09:00"
}
```

メンテナンス中:

```json
{
  "status": "maintenance",
  "comment": "データ更新のためメンテナンスを実施しています。",
  "scheduled_start_at": null,
  "updated_at": "2026-07-26T12:30:00+09:00"
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `status` | string | `operational` または `maintenance` |
| `comment` | string | 公開用メンテナンスコメント。通常時は空文字、開始予約中は予約したコメント |
| `scheduled_start_at` | string \| null | メンテナンスの開始予約日時（RFC3339）。予約がない場合とメンテナンス中は `null` |
| `updated_at` | string | 状態の最終更新日時（RFC3339）。予約日時に開始したメンテナンスでは開始予約日時 |

予約日時ちょうどから、追加の操作なしに `maintenance` として扱い、メンテナンスゲートも有効になります。

内部監査用の更新者IDは公開レスポンスに含めません。

### PUT `/internal/admin/maintenance`

- **認証**: Firebase Bearer (ADMIN)
- **概要**: メンテナンス状態の開始、開始予約、稼働中コメントの更新、または終了を行います。EDITORは実行できません。
- **リクエストヘッダー**:
  - `Authorization: Bearer <Firebase ID Token>`
  - `Content-Type: application/json`

開始・稼働中コメント更新:

```json
{
  "enabled": true,
  "comment": "データ更新のためメンテナンスを実施しています。"
}
```

開始予約（通常時のみ。既存の予約は置き換え）:

```json
{
  "enabled": true,
  "comment": "データ更新のためメンテナンスを実施します。",
  "scheduled_start_at": "2026-07-27T03:00:00+09:00"
}
```

終了（開始予約の取り消しを含む）:

```json
{
  "enabled": false,
  "comment": ""
}
```

| フィールド | 型 | 必須 | バリデーション |
| ---------- | -- | ---- | -------------- |
| `enabled` | boolean | ✓ | `true` で開始・開始予約、`false` で終了 |
| `comment` | string | `enabled: true`（開始・開始予約・更新）時は必須 | 最大1,000 Unicodeコードポイント。改行可 |
| `scheduled_start_at` | string \| null | - | 開始予約日時（RFC3339）。`enabled: true` のときだけ指定でき、現在より後の日時に限る。マイクロ秒未満は切り捨て。省略または `null` で即時開始 |

即時開始と終了は、開始予約があれば取り消します。予約日時を過ぎた後は即時開始したメンテナンスと同じく扱い、コメント更新と終了を行えます。予約だけを取り消す場合は、開始済みのメンテナンスを終了しない [`DELETE /internal/admin/maintenance/schedule`](#delete-internaladminmaintenanceschedule) を使用してください。

コメントは `CRLF` と `CR` を `LF` へ正規化し、前後の空白を除去します。`LF` 以外の制御文字は使用できず、開始時に正規化後の空文字は指定できません。終了時はリクエストのコメントにかかわらず、保存値とレスポンスを空文字へ統一します。

- **レスポンス**: 200 OK。`GET /internal/system/status` と同じ形式を返します。
- **レスポンスヘッダー**: `Cache-Control: no-store`
- **冪等性**: 現在と `enabled` が同じで、正規化・無効化時の空文字化を反映したコメントと開始予約日時も同じ場合はno-opとなり、最終更新日時は変更されません。
- **主なエラー**:
  - 400 Bad Request (`bad_request`): JSON不正、`enabled` 未指定、コメント不正、開始予約日時が現在以前、または `enabled: false` と開始予約日時の組み合わせ
  - 401 Unauthorized: 通常時のFirebase認証失敗
  - 403 Forbidden (`forbidden`): EDITORを含むADMIN以外による状態変更
  - 409 Conflict (`conflict`): メンテナンス中（予約日時の経過後を含む）の開始予約
  - 503 Service Unavailable (`maintenance_mode`): メンテナンス中のPLAYER / EXTDEV / 未認証・不正な認証情報

### DELETE `/internal/admin/maintenance/schedule`

- **認証**: Firebase Bearer (ADMIN)
- **概要**: 開始前のメンテナンス予約を取り消します。`enabled: false` による終了と異なり、予約日時を過ぎて開始済みのメンテナンスは終了しません。開始前かどうかはAPIが要求を処理する時点の時刻で判定します。
- **リクエストボディ**: なし
- **レスポンス**: 200 OK。`GET /internal/system/status` と同じ形式を返します。
- **レスポンスヘッダー**: `Cache-Control: no-store`
- **主なエラー**:
  - 401 Unauthorized: 通常時のFirebase認証失敗
  - 403 Forbidden (`forbidden`): EDITORを含むADMIN以外による操作
  - 409 Conflict (`conflict`): 開始前の予約がない（予約なし、メンテナンス中、または予約日時の経過後）
  - 503 Service Unavailable (`maintenance_mode`): メンテナンス中のPLAYER / EXTDEV / 未認証・不正な認証情報

### GET `/internal/admin/chart-constant-research`

- **認証**: Firebase Bearer (ADMIN)
- **概要**: [譜面定数調査サイトへの送信](#譜面定数調査サイトへの送信)の設定を返します。
- **レスポンス**: 200 OK

```json
{
  "enabled": false,
  "available": true,
  "updated_at": "2026-12-04T00:00:00Z"
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `enabled` | boolean | 管理者が送信を有効にしているか。初期値は `false` |
| `available` | boolean | 送信先 `CHART_CONSTANT_RESEARCH_URL` が設定され、送信できる環境か。`false` の環境では `enabled` にかかわらず送信しません |
| `updated_at` | string | 設定の最終更新日時（RFC3339） |

- **レスポンスヘッダー**: `Cache-Control: no-store`
- **主なエラー**:
  - 403 Forbidden (`forbidden`): ADMIN以外による参照

### PUT `/internal/admin/chart-constant-research`

- **認証**: Firebase Bearer (ADMIN)
- **概要**: 譜面定数調査サイトへの送信を有効化・無効化します。再起動や再ビルドなしで、次のデータ登録から反映されます。
- **リクエストボディ**: `{"enabled": true}`。`enabled`（boolean）は必須で、未知のフィールドは受け付けません
- **レスポンス**: 200 OK。`GET` と同じ形式を返します
- **レスポンスヘッダー**: `Cache-Control: no-store`
- **冪等性**: 現在と同じ `enabled` の場合はno-opとなり、最終更新日時は変更されません
- **主なエラー**:
  - 400 Bad Request (`bad_request`): JSON不正、`enabled` 未指定、または未知のフィールド
  - 403 Forbidden (`forbidden`): ADMIN以外による変更
  - 409 Conflict (`conflict`): `available` が `false` の環境で有効化しようとした場合。無効化はいつでもできます

---

## お知らせエンドポイント

### GET `/internal/app-announcements`

- **認証**: Firebase Bearer（必須）
- **概要**: プロフィールカード上部とお知らせ一覧ページに表示する、配信中の期間限定のお知らせを取得します。Docsの記事配信とは独立しています。
- **配信条件**: APIサーバー時刻を基準に `starts_at <= 現在 < expires_at` のものだけを返します。終了済みのものは返しません。
- **並び順**: `starts_at` の新しい順。同時刻は `id` の降順です。
- **レスポンスヘッダー**: `Cache-Control: no-store`（配信開始・終了・緊急停止を即時に反映するため）
- 閉じた状態・既読はAPIで保持しません。フロントエンドが `id` と `revision` を使って管理します。
- 登録は管理者向けの `/internal/admin/app-announcements` で行います。SQLでの登録手順は `docs/app_announcements.md` を参照してください。

```json
{
  "announcements": [
    {
      "id": "3f2a9c1d5b7e8a04",
      "kind": "link",
      "title": "大型アップデートのお知らせ",
      "body": null,
      "target_url": "https://docs.chunisupport.net/announcements/2026-12-01/",
      "starts_at": "2026-12-01T00:00:00+09:00",
      "expires_at": "2026-12-15T00:00:00+09:00",
      "revision": 1,
      "pinned": true,
      "auto_popup": false
    },
    {
      "id": "8c0d4e6f1a2b3c4d",
      "kind": "message",
      "title": "メンテナンスのお知らせ",
      "body": "12月10日 2:00〜4:00 にメンテナンスを行います。\nこの間はデータ登録ができません。",
      "target_url": null,
      "starts_at": "2026-11-30T12:00:00+09:00",
      "expires_at": "2026-12-10T04:00:00+09:00",
      "revision": 2,
      "pinned": false,
      "auto_popup": true
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | お知らせの固有ID（16桁の16進数） |
| `kind` | string | 選択したときの動作。`message`（選ぶとダイアログで `title` と `body` を表示）または `link`（バナー自体がリンクで、選ぶと `target_url` へ遷移）。今後増える可能性があるため、未知の値は表示しないでください |
| `title` | string | プロフィールカード上部・一覧に表示する文言 |
| `body` | string \| null | `message` でダイアログに `title` と共に表示する本文。プレーンテキスト（改行を保持）で、`[リンクテキスト](URL)` の記述だけはフロントエンドがリンクとして表示する。APIは記述を解釈・検証しない。`link` では `null` |
| `target_url` | string \| null | `link` の遷移先。`/` で始まればアプリ内パス、それ以外は外部URL。リンク先の内容はAPIで検証しません。`message` では `null` |
| `starts_at` | string | 表示開始日時（RFC3339） |
| `expires_at` | string | 表示終了日時（RFC3339、この時刻を含まない） |
| `revision` | integer | 閉じた利用者にも再表示させたいときに増やす整数（1以上） |
| `pinned` | boolean | `true` の場合、利用者は閉じられません（フロントエンドは閉じるボタンを出さず、閉じた記録があっても表示します） |
| `auto_popup` | boolean | ログイン中の自動ポップアップ対象を示すフラグ |

配信中のお知らせがない場合は `{"announcements": []}` を返します。不正な登録データ（未知の種別、種別と項目の不整合など）がある場合は登録ミスに気付けるよう 500 を返します。

## 管理者向け情報エンドポイント

### お知らせ管理 `/internal/admin/app-announcements`

- **認証**: Firebase Bearer（ADMINのみ）
- **GET**: 終了済み・開始前を含む全件を `GET /internal/app-announcements` と同じ形式（`{"announcements": [...]}`）で返します。並び順は `starts_at` の新しい順、同時刻は `id` の降順です。
- **POST**: お知らせを追加し、201 Created で作成したお知らせを返します。`id` はサーバーが採番し、`revision` は 1 です。

```json
{
  "kind": "message",
  "title": "メンテナンスのお知らせ",
  "body": "12月10日 2:00〜4:00 にメンテナンスを行います。",
  "target_url": null,
  "starts_at": "2026-11-30T12:00:00+09:00",
  "expires_at": "2026-12-10T04:00:00+09:00",
  "pinned": false,
  "auto_popup": false
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `kind` | string | `message` または `link` |
| `title` | string | 必須。200文字以内 |
| `body` | string \| null | `message` で必須（空白だけは不可、65,535バイト以内）。`link` では `null` |
| `target_url` | string \| null | `link` で必須（2048文字以内）。`/` 始まりのアプリ内パス（`//` やバックスラッシュ・空白を含むものは不可）か、`http(s)://` のURL。`message` では `null` |
| `starts_at` / `expires_at` | string | 必須。RFC3339。秒未満は切り捨て、切り捨て後に `starts_at < expires_at`。UTCで保存し、UTCで返します |
| `pinned` | boolean | 任意（省略時 `false`）。`true` にすると利用者が閉じられないお知らせになります |
| `auto_popup` | boolean | 任意（追加時の既定値は `false`）。`true` にすると自動ポップアップ対象になります |

### お知らせ更新・削除 `/internal/admin/app-announcements/:id`

- **認証**: Firebase Bearer（ADMINのみ）
- **PUT**: 追加時と同じ項目に `bump_revision`（boolean）を加えて更新内容を送り、更新後のお知らせを取得します。`bump_revision` が `true` の場合は `revision` を1つ増やし、閉じた利用者にも再表示させます（上限255）。`auto_popup` を省略した場合は保存済みの値を維持します。
- **DELETE**: お知らせを削除し、204 No Content を返します。配信中のものは即時に停止します。
- **エラー**: 入力が不正な場合は 422 `validation_failed`、JSON形式や未知のフィールドは 400 `validation_failed`、存在しない（形式不正を含む）`id` は 404 `not_found` です。

### バージョン管理 `/internal/admin/versions`

- **認証**: Firebase Bearer（ADMINのみ）
- **GET**: 稼働開始前のバージョンを含む全件を `released_at` 昇順、同日はID昇順で返します。レスポンスは管理者向け `VersionDTO` の配列です。
- **POST**: バージョンを追加し、201 Createdで作成した管理者向け `VersionDTO` を返します。未来日を指定できます。

```json
{
  "name": "CHUNITHM Mate",
  "short_name": "MAT",
  "released_at": "2026-07-02"
}
```

`name` は前後空白除去後1〜50文字かつ `CHUNITHM ` 接頭辞が必要です。`short_name` は表示幅を抑えるための超ショート名（例: `CRY+`、`PAR×`）で、前後空白除去後1〜10文字が必要です。`released_at` は `YYYY-MM-DD` 形式で、既存のバージョンと同日は指定できません。`name` または `short_name` が既存のバージョンと重複する場合は `version_name_conflict`（409）を返します。

管理者向け `VersionDTO`:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | int | バージョンID |
| `name` | string | バージョン名称 |
| `short_name` | string | 超ショート名 |
| `released_at` | string | リリース日（`YYYY-MM-DD`） |

### バージョン改名・削除 `/internal/admin/versions/:id`

- **認証**: Firebase Bearer（ADMINのみ）
- **PUT**: `{"name":"CHUNITHM VERSE","short_name":"VRS"}` の形式で名前と超ショート名を変更し、200 OKで変更後の管理者向け `VersionDTO` を返します。`name`・`short_name` とも必須で、制約は作成時と同じです。`released_at` を含む要求は拒否します。
- **DELETE**: 対象が最新のバージョンで、そのリリース日以降にリリースされた曲が1件もない場合だけ物理削除し、204 No Contentを返します。`songs.is_deleted` にかかわらず曲ありと判定し、`songs.released_at IS NULL` は対象外です。

主なエラーは `validation_failed`（400、JSONまたはID形式不正）、`invalid_version_input`（422）、`version_not_found`（404）、`version_name_conflict`・`version_not_latest`・`version_in_use`（409）です。

`released_at` を誤登録した場合は、対象区間の曲を既存の楽曲更新APIで正しい日付範囲へ移し、最新のバージョンに紐づく楽曲がない状態になってから削除し、正しい日付で作成し直してください。最新以外のバージョンは削除できません。

バージョン管理APIは単一APIプロセスでの運用を前提とし、バージョン書き込みの直列化、削除と楽曲書き込みの排他、キャッシュのホットリロードを同一プロセス内で保証します。

### GET `/internal/admin/user-stats`

- **認証**: Firebase Bearer (ADMIN)
- **概要**: ユーザー数、プレイヤーデータ連携済みユーザー数、直近30日以内に更新されたプレイヤーデータ数、直近30日間の日別新規登録者数を返します。
- **レスポンス**: 200 OK

```json
{
  "total_users": 100,
  "users_with_player_data": 80,
  "active_player_data_last_30_days": 50,
  "daily_registrations": [
    { "date": "2026-07-03", "count": 2 },
    { "date": "2026-07-04", "count": 0 }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `total_users` | integer | 全ユーザー数 |
| `users_with_player_data` | integer | プレイヤーデータが紐付けられているユーザー数 |
| `active_player_data_last_30_days` | integer | `players.data_collected_at` が取得時点から30日前以降のプレイヤーデータ数（境界日時を含む） |
| `daily_registrations` | array | 取得日を含む直近30日間（日本時間の暦日）の日別新規登録者数。古い日付順に30件並び、登録者がいない日は `count` が0 |
| `daily_registrations[].date` | string | 日本時間の日付（`YYYY-MM-DD`） |
| `daily_registrations[].count` | integer | その日に作成されたユーザー数（`users.created_at`） |

### GET `/internal/admin/chart-rankings/songs/:id/charts/:difficulty`

- **認証**: Firebase Bearer (ADMIN)
- **概要**: 通常譜面1つについて、対象譜面をプレイ済みの全ユーザーから現在スコア上位100件を返します。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | 楽曲の16桁表示用ID |
| `difficulty` | string | 難易度（`BASIC`, `ADVANCED`, `EXPERT`, `MASTER`, `ULTIMA`。短縮形は既存のパス難易度変換に従う） |

- **ソート・順位**:
  - `score` 降順
  - 同点内の表示順は `updated_at` 降順、`username` 昇順
  - 同点は同順位とし、次順位は件数分進めます（例: `1, 1, 3`）
  - 最大100レコードを返し、100件目と同点のレコードが後続しても101件目以降は返しません。
- **レスポンス**: 200 OK

```json
{
  "song": {
    "id": "0000000000000001",
    "title": "楽曲名",
    "artist": "アーティスト名"
  },
  "chart": {
    "difficulty": "MASTER",
    "const": 14.5,
    "is_const_unknown": false,
    "is_worldsend": false
  },
  "ranking": [
    {
      "rank": 1,
      "username": "rankinguser",
      "player_name": "PLAYER",
      "score": 1010000,
      "rating": 16.9,
      "overpower": 89.1,
      "overpower_percent": 100.0,
      "clear_lamp": "CLEAR",
      "combo_lamp": "ALL JUSTICE",
      "full_chain": null,
      "updated_at": "2026-08-31T12:00:00Z"
    }
  ],
  "total": 234
}
```

`total` は上位100件への制限前の全プレイ人数です。`combo_lamp` と `full_chain` はマスタ値が `NONE` の場合 `null` です。

- **主なエラー**:
  - 400 Bad Request (`invalid_difficulty`): 難易度が不正
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 403 Forbidden (`forbidden`): ADMIN以外によるアクセス
  - 404 Not Found (`chart_not_found`): 対象譜面が存在しない、または削除済み・WORLD'S END楽曲
  - 422 Unprocessable Entity (`validation_failed`): `id` の形式不正

### GET `/internal/admin/chart-rankings/worldsend-songs/:id`

- **認証**: Firebase Bearer (ADMIN)
- **概要**: WORLD'S END譜面1つについて、対象譜面をプレイ済みの全ユーザーから現在スコア上位100件を返します。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | WORLD'S END楽曲の16桁表示用ID |

ソート、順位、100件制限、`total` の定義は通常譜面と同じです。WORLD'S END はレーティング・OVER POWER計算の対象外のため、`const` / `is_const_unknown` / `rating` / `overpower` / `overpower_percent` は返しません。`chart` には `level_star` と `attribute` を返します。

- **主なエラー**:
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 403 Forbidden (`forbidden`): ADMIN以外によるアクセス
  - 404 Not Found (`chart_not_found`): 対象譜面が存在しない、または削除済み・通常楽曲
  - 422 Unprocessable Entity (`validation_failed`): `id` の形式不正

### GET `/internal/admin/course-rankings/:id`

- **認証**: Firebase Bearer (ADMIN+)。
- **概要**: 有効なコースのユーザーごとの自己ベストをスコア降順で最大100件返します。同点は同順位とし、更新日時の降順、次にユーザー名の昇順で並べます。
- **レスポンス**: `course`（`id`, `name`, `class`）、`ranking`（`rank`, `username`, `player_name`, `score`, `is_clear`, `combo_lamp`, `updated_at`）、`total`（上位100件に制限する前の登録者数）。記録がなければ `ranking: []` と `total: 0` を返します。
- **エラー**: 未認証は401、管理者権限がない場合は403、IDの形式不正は422、存在しないコースや削除済みコースは404です。

### GET `/internal/admin/rating-rankings`

- **認証**: Firebase Bearer (ADMIN+)。
- **概要**: 計算レートが保存されているプレイヤーを計算レートの降順で最大100件返します。同レートは同順位で、表示順は `/internal/me/rating-rank/neighbors` と同じく固定です。公開設定にかかわらず、全行にユーザー名とプレイヤー名を返します。
- **レスポンス**: `{"ranking":[{"rank":1,"calculated_rating":"17.5000","best_average":"17.6000","new_average":"17.3000","username":"example","player_name":"EXAMPLE"}]}`。行の形式は `/internal/me/rating-rank/neighbors` と同じです。対象がいなければ `ranking: []` を返します。
- **エラー**: 未認証は401、管理者権限がない場合は403です。

### GET `/internal/admin/overpower-rankings`

- **認証**: Firebase Bearer (ADMIN+)。
- **概要**: 計算 OVER POWER が保存されているプレイヤーを降順で最大100件返します。同値は同順位で、表示順は `/internal/me/overpower-rank/neighbors` と同じく固定です。公開設定にかかわらず、全行にユーザー名とプレイヤー名を返します。
- **レスポンス**: `{"ranking":[{"rank":1,"calculated_overpower":"98765.123","username":"example","player_name":"EXAMPLE"}]}`。行の形式は `/internal/me/overpower-rank/neighbors` と同じです。対象がいなければ `ranking: []` を返します。
- **エラー**: 未認証は401、管理者権限がない場合は403です。

### GET `/internal/admin/build-info`
- **認証**: Firebase Bearer (ADMIN)
- **概要**: 管理者画面で表示するAPIのビルド情報を取得します。
- **レスポンス**: 200 OK

```json
{
  "app_name": "chunisupport-api",
  "build_date": "20240528",
  "commit_hash": "a1b2c3d",
  "go_version": "go1.27.0"
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `app_name` | string | APIアプリケーション名 |
| `build_date` | string | ビルド日 |
| `commit_hash` | string | APIのGit短縮コミットハッシュ。開発起動時は `none` |
| `go_version` | string | APIバイナリのGoバージョン |

### 楽曲バッチ `/internal/admin/song-batch/jobs`

楽曲データ収集バッチ（`cmd/song-batch` と同じ処理）を管理画面から実行し、実行履歴を確認します。処理内容は [song_batch.md](song_batch.md) を参照してください。

- **認証**: Firebase Bearer（ADMINのみ）
- **レスポンスヘッダー**: `Cache-Control: no-store`

#### POST `/internal/admin/song-batch/jobs`

楽曲バッチの実行を受け付けます。処理には数分かかるため、API プロセス内でバックグラウンド実行し、開始したジョブを 202 Accepted で返します。結果は `GET` で確認してください。

```json
{
  "mode": "MAJOR_UPDATE",
  "fill_missing_release_date": false
}
```

| フィールド | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `mode` | string | ✓ | `NORMAL`（通常実行）または `MAJOR_UPDATE`（大型アップデート。CLI の `--major-update` 相当） |
| `fill_missing_release_date` | boolean | | `true` でリリース日補完を行います（CLI の `--fill-missing-release-date` 相当）。省略時は `false` |

- CLI（cron）と同じ MySQL アドバイザリロックを使うため、CLI・管理画面のどちらかで楽曲バッチが実行中の場合は受け付けません。
- データソースの利用有無と取得先は、実行のたびに [データソース設定](#get-internaladminsong-batchdatasources) から読み込みます。
- API の停止時に実行中だったジョブはキャンセルされ、MySQL への同期はロールバックされて `INTERRUPTED` になります。停止処理が始まった後の要求は 503 Service Unavailable (`service_unavailable`) で拒否します。
- **主なエラー**:
  - 400 Bad Request (`bad_request`): JSON不正、未知のフィールド
  - 400 Bad Request (`invalid_song_batch_mode`): `mode` が未指定または未定義
  - 409 Conflict (`song_batch_already_running`): 楽曲バッチが実行中
  - 503 Service Unavailable (`service_unavailable`): API の停止処理中

#### GET `/internal/admin/song-batch/jobs`

開始日時の新しい順に実行履歴を返します（最大50件）。CLI（cron）から実行したものも含みます。実行履歴は最新50件だけを保持し、新しいジョブを記録した時点でそれより古いジョブを削除します。

```json
{
  "jobs": [
    {
      "id": "0199a1b2-c3d4-4e5f-8a9b-0c1d2e3f4a5b",
      "mode": "NORMAL",
      "fill_missing_release_date": false,
      "trigger": "ADMIN",
      "requested_by": "adminuser",
      "status": "SUCCEEDED_WITH_WARNINGS",
      "started_at": "2026-09-26T12:00:00+09:00",
      "finished_at": "2026-09-26T12:03:10+09:00",
      "warning_count": 1,
      "error_message": null
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | ジョブID（UUID） |
| `mode` | string | `NORMAL` / `MAJOR_UPDATE` |
| `fill_missing_release_date` | boolean | リリース日補完の有無 |
| `trigger` | string | 起動元。`CLI`（cron など）/ `ADMIN`（管理画面） |
| `requested_by` | string \| null | 管理画面から実行したユーザー名。CLI 実行、または要求者が削除済みの場合は `null` |
| `status` | string | `RUNNING` / `SUCCEEDED` / `SUCCEEDED_WITH_WARNINGS`（補完データソースを除外して成功）/ `FAILED` / `INTERRUPTED`（プロセス停止などで中断） |
| `started_at` | string | 開始日時 |
| `finished_at` | string \| null | 終了日時。実行中は `null` |
| `warning_count` | integer | 利用できず除外した補完データソースの件数 |
| `error_message` | string \| null | 失敗理由（最大1,000文字）。失敗以外は `null` |

`FAILED` の場合、MySQL の楽曲・譜面データは更新されていません。`INTERRUPTED` のうち、API の停止などで実行中にキャンセルされたものはロールバック済みです。プロセスの異常終了で `RUNNING` のまま残り、次の実行時に `INTERRUPTED` へ更新したものは、同期の成否が不明です。

#### GET `/internal/admin/song-batch/jobs/:id`

指定したジョブを `GET /internal/admin/song-batch/jobs` の要素と同じ形式で返します。

- **主なエラー**:
  - 400 Bad Request (`invalid_song_batch_job_id`): `id` が UUID 形式でない
  - 404 Not Found (`song_batch_job_not_found`): ジョブが存在しない

#### GET `/internal/admin/song-batch/schedule`

楽曲バッチの定期実行を停止しているかを返します。停止中は、CLI（cron など）から起動した通常実行とリリース日補完を実行せずに終了します。大型アップデート（`--major-update`）と管理画面からの実行は停止しません。用途は [song_batch.md](song_batch.md#定期実行の停止) を参照してください。

```json
{
  "paused": false,
  "updated_at": "2026-12-07T00:00:00Z"
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `paused` | boolean | 定期実行を停止しているか。初期値は `false` |
| `updated_at` | string | 設定の最終更新日時（RFC3339） |

- **主なエラー**:
  - 403 Forbidden (`forbidden`): ADMIN以外による参照

#### PUT `/internal/admin/song-batch/schedule`

楽曲バッチの定期実行を停止・再開します。API の再起動なしで、次に CLI が起動したときから反映されます。

- **リクエストボディ**: `{"paused": true}`。`paused`（boolean）は必須で、未知のフィールドは受け付けません
- **レスポンス**: 200 OK。`GET` と同じ形式を返します
- **冪等性**: 現在と同じ `paused` の場合はno-opとなり、最終更新日時は変更されません
- **主なエラー**:
  - 400 Bad Request (`bad_request`): JSON不正、`paused` 未指定、または未知のフィールド
  - 403 Forbidden (`forbidden`): ADMIN以外による変更

#### GET `/internal/admin/song-batch/datasources`

楽曲バッチのデータソースごとの利用有無と取得先を、統合順に返します。仕様は [song_batch.md](song_batch.md#データソース設定) を参照してください。

```json
{
  "datasources": [
    {
      "type": "official",
      "enabled": true,
      "can_disable": false,
      "location_kind": "URL",
      "location": "https://chunithm.sega.jp/storage/json/music.json",
      "updated_at": "2026-12-07T00:00:00Z"
    },
    {
      "type": "mainframe",
      "enabled": false,
      "can_disable": true,
      "location_kind": "SHEET_ID",
      "location": "1AbCdEfGhIjKlMnOpQrStUvWxYz",
      "updated_at": "2026-12-07T00:00:00Z"
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `type` | string | `official` / `additional_songs` / `st1027` / `mainframe` / `otoge_db` |
| `enabled` | boolean | 楽曲バッチで使うか。`false` の間は取得せず、必須からも外します |
| `can_disable` | boolean | 無効化できるか。`official` のみ `false` |
| `location_kind` | string | 取得先の形式。`URL` または `SHEET_ID`（Google スプレッドシートの ID） |
| `location` | string \| null | 取得先。未設定は `null` |
| `updated_at` | string | 設定の最終更新日時（RFC3339） |

- **主なエラー**:
  - 403 Forbidden (`forbidden`): ADMIN以外による参照
  - 500 Internal Server Error (`internal_error`): 手動SQLなどで保存済みの行が形式に合わず復元できない。`PUT` で正しい値を設定すると修復できます

#### PUT `/internal/admin/song-batch/datasources/:type`

指定したデータソースの利用有無と取得先を変更します。再起動なしで次の実行から反映されます。

- **パスパラメータ**: `type` はデータソースの種類（`GET` の `type`）
- **リクエストボディ**: `{"enabled": false, "location": "<スプレッドシートID>"}`。`enabled`（boolean）と `location`（string）は必須で、未知のフィールドは受け付けません
- **取得先の形式**: `location_kind` が `URL` なら `http` / `https` の絶対 URL、`SHEET_ID` なら英数字・`-`・`_` だけ。最大500文字です。取得先が未設定の無効化可能なデータソース（`official` 以外）を無効にする場合は、`location` に空文字を指定できます
- **レスポンス**: 200 OK。`GET` の要素と同じ形式を返します
- **冪等性**: 現在と同じ内容の場合はno-opとなり、最終更新日時は変更されません。ただし対象の保存済みの行が形式に合わず復元できない場合は、初期状態（有効・取得先未設定）から検証し直した値で必ず上書きします
- **主なエラー**:
  - 400 Bad Request (`bad_request`): JSON不正、`enabled` / `location` 未指定、または未知のフィールド
  - 400 Bad Request (`invalid_song_batch_datasource_location`): 取得先の形式が不正
  - 400 Bad Request (`song_batch_datasource_cannot_be_disabled`): 無効化できないデータソースを無効化しようとした
  - 403 Forbidden (`forbidden`): ADMIN以外による変更
  - 404 Not Found (`song_batch_datasource_not_found`): 未定義のデータソース

### 譜面統計バッチ `/internal/admin/chart-stats-batch/jobs`

譜面統計バッチ（`cmd/chart-stats-batch` と同じ処理）を管理画面から実行し、実行履歴を確認します。処理内容は [chart_stats_batch.md](chart_stats_batch.md) を参照してください。

- **認証**: Firebase Bearer（ADMINのみ）
- **レスポンスヘッダー**: `Cache-Control: no-store`

#### POST `/internal/admin/chart-stats-batch/jobs`

譜面統計バッチの実行を受け付けます。全記録の集計には時間がかかるため、API プロセス内でバックグラウンド実行し、開始したジョブを 202 Accepted で返します。結果は `GET` で確認してください。

実行条件はないため、リクエストボディは不要です（送信しても参照しません）。

- CLI（cron）と同じ MySQL アドバイザリロックを使うため、CLI・管理画面のどちらかで譜面統計バッチが実行中の場合は受け付けません。
- 統計テーブルは集計後に単一トランザクションで入れ替えるため、実行中も直前の統計を返し続けます。
- 公開用の統計JSON（`export-static-data --chart-stats`）は更新しません。次回の定期実行で反映されます。
- API の停止時に実行中だったジョブはキャンセルされ、統計テーブルの入れ替えはロールバックされて `INTERRUPTED` になります。停止処理が始まった後の要求は 503 Service Unavailable (`service_unavailable`) で拒否します。
- **主なエラー**:
  - 409 Conflict (`chart_stats_batch_already_running`): 譜面統計バッチが実行中
  - 503 Service Unavailable (`service_unavailable`): API の停止処理中

#### GET `/internal/admin/chart-stats-batch/jobs`

開始日時の新しい順に実行履歴を返します（最大50件）。CLI（cron）から実行したものも含みます。実行履歴は最新50件だけを保持し、新しいジョブを記録した時点でそれより古いジョブを削除します。

```json
{
  "jobs": [
    {
      "id": "0199a1b2-c3d4-4e5f-8a9b-0c1d2e3f4a5b",
      "trigger": "ADMIN",
      "requested_by": "adminuser",
      "status": "SUCCEEDED",
      "started_at": "2026-09-28T12:00:00+09:00",
      "finished_at": "2026-09-28T12:02:30+09:00",
      "error_message": null
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | ジョブID（UUID） |
| `trigger` | string | 起動元。`CLI`（cron など）/ `ADMIN`（管理画面） |
| `requested_by` | string \| null | 管理画面から実行したユーザー名。CLI 実行、または要求者が削除済みの場合は `null` |
| `status` | string | `RUNNING` / `SUCCEEDED` / `FAILED` / `INTERRUPTED`（プロセス停止などで中断） |
| `started_at` | string | 開始日時 |
| `finished_at` | string \| null | 終了日時。実行中は `null` |
| `error_message` | string \| null | 失敗・中断の理由（最大1,000文字）。成功・実行中、および実行中のまま残留して中断扱いになったジョブは `null` |

`FAILED` の場合、統計テーブルは更新されていません。`INTERRUPTED` のうち、API の停止などで実行中にキャンセルされたものはロールバック済みです。プロセスの異常終了で `RUNNING` のまま残り、次の実行時に `INTERRUPTED` へ更新したものは、入れ替えの成否が不明です。

#### GET `/internal/admin/chart-stats-batch/jobs/:id`

指定したジョブを `GET /internal/admin/chart-stats-batch/jobs` の要素と同じ形式で返します。

- **主なエラー**:
  - 400 Bad Request (`invalid_chart_stats_batch_job_id`): `id` が UUID 形式でない
  - 404 Not Found (`chart_stats_batch_job_not_found`): ジョブが存在しない

### プレイヤーデータ再計算バッチ `/internal/admin/player-data-batch/jobs`

プレイヤーデータ再計算バッチ（`cmd/recalculate-player-data` と同じ処理）を管理画面から実行し、実行履歴を確認します。最新マスタに基づいて全プレイヤーの Rating と OVER POWER を再計算します。楽曲の削除・復活や譜面定数の変更を、日次の定期実行を待たずに反映するときに使います。

- **認証**: Firebase Bearer（ADMINのみ）
- **レスポンスヘッダー**: `Cache-Control: no-store`

#### POST `/internal/admin/player-data-batch/jobs`

プレイヤーデータ再計算バッチの実行を受け付けます。全プレイヤーの再計算には時間がかかるため、API プロセス内でバックグラウンド実行し、開始したジョブを 202 Accepted で返します。結果は `GET` で確認してください。

実行条件はないため、リクエストボディは不要です（送信しても参照しません）。

- CLI（cron）と同じ MySQL アドバイザリロックを使うため、CLI・管理画面のどちらかで再計算バッチが実行中の場合は受け付けません。
- 再計算はプレイヤー単位のトランザクションで確定するため、実行中は再計算済みのプレイヤーと未処理のプレイヤーが混在します。
- マスタが前回の再計算から変わっていないプレイヤーは処理を省略します。
- 譜面統計・コース統計・ベスト枠採用率のレーティング帯は再計算後の Rating を使うため、再計算が完了してから譜面統計バッチを実行してください。
- API の停止時に実行中だったジョブはキャンセルされて `INTERRUPTED` になります。停止処理が始まった後の要求は 503 Service Unavailable (`service_unavailable`) で拒否します。
- **主なエラー**:
  - 409 Conflict (`player_data_batch_already_running`): 再計算バッチが実行中
  - 503 Service Unavailable (`service_unavailable`): API の停止処理中

#### GET `/internal/admin/player-data-batch/jobs`

開始日時の新しい順に実行履歴を返します（最大50件）。CLI（cron）から実行したものも含みます。実行履歴は最新50件だけを保持し、新しいジョブを記録した時点でそれより古いジョブを削除します。

レスポンスの形式とフィールドは [譜面統計バッチの実行履歴](#get-internaladminchart-stats-batchjobs) と同じです。

`FAILED` は一部のプレイヤーの再計算に失敗したか、マスタや対象プレイヤーの取得など処理の途中で失敗したことを表します。`FAILED`・`INTERRUPTED` のどちらでも、それまでに再計算したプレイヤーの更新は確定済みです。未処理のプレイヤーは次の実行で再計算されます。

#### GET `/internal/admin/player-data-batch/jobs/:id`

指定したジョブを `GET /internal/admin/player-data-batch/jobs` の要素と同じ形式で返します。

- **主なエラー**:
  - 400 Bad Request (`invalid_player_data_batch_job_id`): `id` が UUID 形式でない
  - 404 Not Found (`player_data_batch_job_not_found`): ジョブが存在しない

---

## 認証エンドポイント

### POST `/internal/auth/login`
- **認証**: Firebase Bearer 必須 + Turnstile 必須
- **リクエストヘッダー**: `Authorization: Bearer <Firebase ID Token>`
- **リクエストボディ**:

```json
{
  "turnstile_token": "0.xxxxx"
}
```

| フィールド | 型 | 必須 | バリデーション |
| ---------- | -- | ---- | -------------- |
| `turnstile_token` | string | ✓ | Cloudflare Turnstile の応答トークン。ウィジェットの `action` は `login` |

- **レスポンス**: 200 OK。`UserDTO` を返します。
- **メンテナンス中**:
  - Firebase認証に成功したADMIN / EDITORはログインできます。
  - Firebase認証に成功したPLAYER / EXTDEVは 503 Service Unavailable (`maintenance_mode`) になります。
  - TurnstileまたはFirebase認証に失敗した場合は、従来の認証エラーを返します。

```json
{
  "username": "sampleuser",
  "account_type": "PLAYER",
  "is_private": false,
  "last_score_update": null
}
```

- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式不正（JSONパースエラー）
  - 401 Unauthorized (`missing_token`): Bearerトークン未指定
  - 401 Unauthorized (`invalid_token`): Firebase IDトークンが不正または失効済み、または未登録ユーザー
  - 401 Unauthorized (`invalid_turnstile_token`): Turnstileトークンが不正、使用済み、または hostname / action (`login`) が一致しない
  - 422 Unprocessable Entity (`validation_failed`): `turnstile_token` 未指定
  - 503 Service Unavailable (`maintenance_mode`): メンテナンス中に認証済みのPLAYER / EXTDEVがログインを試みた
  - 500 Internal Server Error (`internal_error`): 予期しないサーバーエラー

### POST `/internal/auth/signup`
- **認証**: Firebase Bearer 必須 + Turnstile 必須
- **リクエストヘッダー**: `Authorization: Bearer <Firebase ID Token>`
- **リクエストボディ**:

```json
{
  "username": "sampleuser",
  "turnstile_token": "0.xxxxx"
}
```

| フィールド | 型 | 必須 | バリデーション |
| ---------- | -- | ---- | -------------- |
| `username` | string | ✓ | 5〜50文字、小文字英数字とアンダーバー（`_`）のみで、英数字を1文字以上含むこと。アンダーバーを除いた文字列が設定された禁止語に該当しないこと |
| `turnstile_token` | string | ✓ | Cloudflare Turnstile の応答トークン。ウィジェットの `action` は `signup` |

- **レスポンス**: 201 Created。`UserDTO` を返します。

```json
{
  "username": "sampleuser",
  "account_type": "PLAYER",
  "is_private": false,
  "last_score_update": null
}
```

- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式不正（JSONパースエラー）
  - 400 Bad Request (`username_empty`): ユーザー名が空
  - 400 Bad Request (`username_too_short`): ユーザー名が5文字未満
  - 400 Bad Request (`username_too_long`): ユーザー名が50文字超過
  - 400 Bad Request (`username_invalid_char`): ユーザー名に使用できない文字が含まれている（小文字英数字とアンダーバーのみ可。英数字を1文字以上含むこと）
  - 400 Bad Request (`registration_failed`): ユーザー登録失敗（詳細は非公開）
  - 401 Unauthorized (`missing_token`): Bearerトークン未指定
  - 401 Unauthorized (`invalid_token`): Firebase IDトークンが不正または失効済み
  - 401 Unauthorized (`invalid_turnstile_token`): Turnstileトークンが不正、使用済み、または hostname / action (`signup`) が一致しない
  - 409 Conflict (`firebase_uid_already_linked`): Firebase UID が既存ユーザーに連携済み
  - 422 Unprocessable Entity (`validation_failed`): `turnstile_token` 未指定
  - 503 Service Unavailable (`maintenance_mode`): メンテナンス中のスタッフ以外によるアクセス
  - 500 Internal Server Error (`internal_error`): 予期しないサーバーエラー

### POST `/internal/auth/api-tokens`
- **認証**: Firebase Bearer 必須
- **リクエスト**:

```json
{"name":"Discord Bot","permission":"read","public_only":true}
```

- `name` は前後の空白を除いた1〜50文字で、同一ユーザー内で一意です。
- `public_only` は任意で、省略時は `false` です。`true` のトークンは本人や承認済みフレンドであっても非公開ユーザーを参照できず、未認証と同じく `404 user_not_found`（chunirec互換APIでは互換エラー形式の404）になります。`user_name` を省略して自分自身を対象にするchunirec互換APIも、自分が非公開なら404です。発行後に変更できません。変更する場合はトークンを削除して再発行してください。
- `permission` は必須で、`read` または `read_write` を指定します。発行後に変更できません。権限を変更する場合はトークンを削除して再発行してください。
- `read_write` はEDITORまたはADMINのみ指定できます。PLAYERやEXTDEVが指定した場合は403 Forbiddenになります。
- **レスポンス**: 201 Created

```json
{
  "id": "3f9a1c0b7d2e4a51",
  "name": "Discord Bot",
  "permission": "read",
  "public_only": true,
  "token": "plain-text-api-token",
  "token_prefix": "plain",
  "last_used_at": null,
  "created_at": "2026-07-22T12:34:56+09:00"
}
```

平文の `token` はこのレスポンスでのみ取得できます。サーバーにはSHA-256ハッシュと表示用の先頭5文字だけを保存します。

`id` はトークンを指定するための16文字の小文字16進数です。名前変更・削除のパスに使います。DBの数値IDは返しません。

- **主なエラー**:
  - 400 Bad Request (`invalid_api_token_name`): 名前が不正
  - 400 Bad Request (`invalid_api_token_permission`): `permission` が未指定または `read` / `read_write` 以外
- 403 Forbidden (`forbidden`): `read_write` の発行にEDITORまたはADMIN権限が必要
  - 400 Bad Request (`api_token_limit_exceeded`): 10個発行済み
  - 409 Conflict (`api_token_name_conflict`): 同名のトークンが存在する

### GET `/internal/auth/api-tokens`
- **認証**: Firebase Bearer 必須
- **レスポンス**: 200 OK

```json
{
  "tokens": [
    {
      "id": "3f9a1c0b7d2e4a51",
      "name": "Discord Bot",
      "permission": "read",
      "public_only": true,
      "token_prefix": "plain",
      "last_used_at": "2026-07-22T13:00:00+09:00",
      "created_at": "2026-07-22T12:34:56+09:00"
    },
    {
      "id": "8b04e6d2c19f7a30",
      "name": "既存のトークン",
      "permission": "read_write",
      "public_only": false,
      "token_prefix": null,
      "last_used_at": null,
      "created_at": "2026-04-16T12:34:56+09:00"
    }
  ]
}
```

- 未発行の場合は `tokens` が空配列になります。
- 旧仕様から移行したトークンは平文を復元できないため `token_prefix=null` のままです。認証には引き続き使用できます。
- 旧仕様から移行したトークンの `permission` は `read_write` です。
- `public_only` を追加する前に発行したトークンは `false` です。
- `last_used_at` は認証成功時に記録します。前回の記録から1時間以上経過していれば更新を試みます。記録に失敗した場合も認証結果は有効です。
- **主なエラー**:
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 500 Internal Server Error (`internal_error`): 予期しないサーバーエラー

### PATCH `/internal/auth/api-tokens/:id`
- **認証**: Firebase Bearer 必須
- **リクエスト**: `name` のみ。`permission` と `public_only` は変更できません。
- **レスポンス**: 200 OK。変更後のトークン管理情報を返します。平文の `token` は返しません。
- **主なエラー**:
  - 400 Bad Request (`invalid_api_token_id` / `invalid_api_token_name`): IDが16文字の小文字16進数でない、または名前が不正
  - 404 Not Found (`api_token_not_found`): 自分が所有する対象トークンが存在しない
  - 409 Conflict (`api_token_name_conflict`): 同名のトークンが存在する

### DELETE `/internal/auth/api-tokens/:id`
- **認証**: Firebase Bearer 必須
- **レスポンス**: 204 No Content
- 自分が所有するAPIトークンをID指定で削除します。削除後はそのトークンを認証に使用できません。
- **主なエラー**:
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 400 Bad Request (`invalid_api_token_id`): IDが16文字の小文字16進数でない
  - 404 Not Found (`api_token_not_found`): 自分が所有する対象トークンが存在しない

---

## `/internal/me` グループ

### GET `/internal/me`
- **認証**: Firebase Bearer 必須
- **レスポンス**: `UserDTO`

```json
{
  "username": "sample_user",
  "account_type": "PLAYER",
  "is_private": false,
  "last_score_update": "2025-11-27T12:00:00+09:00"
}
```

**UserDTO スキーマ**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `username` | string | ユーザー名 |
| `account_type` | string | アカウントタイプ (PLAYER, EDITOR, ADMIN, EXTDEV) |
| `is_private` | bool | 非公開設定 (true: 非公開, false: 公開) |
| `last_score_update` | string \| null | プレイヤースコアの最終更新日時 (ISO8601)。プレイヤーが紐付いていない場合やレコードが存在しない場合は null |

- 最終スコア更新日時の取得に失敗した場合、このエンドポイントは成功レスポンスを返さずエラーを返します。

### PUT `/internal/me/privacy`
- **認証**: Firebase Bearer 必須
- **リクエストボディ**:

```json
{"is_private": true}
```

- **レスポンス**:

```json
{
  "is_private": true
}
```

- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式不正
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 404 Not Found (`user_not_found`): ユーザーが見つからない
  - 409 Conflict (`conflict`): 権限変更などの同時更新と競合した

### PUT `/internal/me/username`
- **認証**: Firebase Bearer 必須
- **必須ヘッダ**: `X-Reauth-Token: <再認証直後の Firebase ID トークン>`
- **リクエストボディ**:

```json
{"username": "newusername"}
```

ユーザー名は5〜50文字の小文字英数字とアンダーバーで英数字を1文字以上含み、登録時と同じ禁止語設定が適用されます。変更前と同じ名前の指定は冪等に成功します。変更前の名前は直ちに無効・解放されます。

- **レスポンス**: 200 OK

```json
{"username": "newusername"}
```

- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式不正
  - 400 Bad Request (`username_empty` / `username_too_short` / `username_too_long` / `username_invalid_char`): ユーザー名の形式不正
  - 422 Unprocessable Entity (`username_forbidden`): 禁止語に該当
  - 401 Unauthorized (`missing_token` / `invalid_token`): 通常認証が必要
  - 401 Unauthorized (`recent_sign_in_required`): 再認証トークン未指定・不正・期限切れ
  - 401 Unauthorized (`invalid_credentials`): 再認証UIDと連携済みFirebase UIDが一致しない
  - 404 Not Found (`user_not_found`): ユーザーが見つからない
  - 409 Conflict (`username_taken`): ユーザー名が使用済み
  - 409 Conflict (`conflict`): 権限変更などの同時更新と競合した

### PUT `/internal/me/firebase-account`
- **認証**: Firebase Bearer 必須（変更前のアカウント）
- **必須ヘッダ**: `X-Reauth-Token: <変更前のアカウントで再認証直後の Firebase ID トークン>`
- **リクエストボディ**:

```json
{"id_token": "<変更先のアカウントでサインイン直後の Firebase ID トークン>"}
```

ログインに使う Firebase アカウント（Google アカウントなど）を差し替えます。ユーザー名、プレイヤーデータ、目標、フレンド、APIトークン、公開設定などのアプリ内データはそのまま引き継がれます。

乗っ取りを防ぐため、`X-Reauth-Token` と `id_token` の両方について、`auth_time` が 5 分以内であることを検証します。`X-Reauth-Token` の UID は変更前ユーザーに連携された Firebase UID と一致する必要があります。変更先の Firebase UID は、どのユーザーにも連携されていない必要があります。変更先のアカウントで既にユーザー登録している場合は、先にそのアカウントを退会してください。

変更後は、旧 Firebase ユーザーの削除を試行します（失敗時はサーバーログに記録し、APIレスポンスは成功を維持します）。旧アカウントの ID トークンは以降の認証で `invalid_token` となるため、クライアントはサインアウトし、変更先のアカウントでサインインし直してください。

- **レスポンス**: 204 No Content。ボディは空です。
- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式不正、`id_token` 未指定
  - 400 Bad Request (`firebase_account_unchanged`): 変更先が現在と同じアカウント
  - 401 Unauthorized (`missing_token` / `invalid_token`): 通常認証が必要
  - 401 Unauthorized (`recent_sign_in_required`): `X-Reauth-Token` が未指定、または `X-Reauth-Token` / `id_token` が不正・期限切れ
  - 401 Unauthorized (`invalid_credentials`): 再認証UIDと連携済みFirebase UIDが一致しない
  - 404 Not Found (`user_not_found`): ユーザーが見つからない
  - 409 Conflict (`firebase_uid_already_linked`): 変更先の Firebase UID が他ユーザーに連携済み

### DELETE `/internal/me`
- **認証**: Firebase Bearer 必須
- **必須ヘッダ**: `X-Reauth-Token: <再認証直後の Firebase ID トークン>`
- **レスポンス**: 204 No Content。ボディは空です。

ユーザーを物理削除します。ユーザーに紐づく `players` / `player_records` / `player_worldsend_records` / `player_honors` / `api_tokens` も外部キー制約により削除されます。Firebase UID が連携されている場合は Firebase ユーザー削除も試行します（失敗時はサーバーログに記録し、APIレスポンスは成功を維持します）。

このエンドポイントでは通常の Bearer 認証に加えて、退会直前に取得した 再認証直後の Firebase ID トークンを `X-Reauth-Token` ヘッダで送る必要があります。バックエンドは `X-Reauth-Token` の `auth_time` が 5 分以内であること、およびトークンの UID が削除対象ユーザーに連携された Firebase UID と一致することを検証します。

最後の ADMIN が退会しようとすると、API は 409 `last_admin_cannot_delete_account` を返し、DB と Firebase のユーザーを保持します。

管理権限を引き継ぐには、次の手順を使います。

1. 退会する ADMIN が `PATCH /internal/users/:username/permission` で後任のユーザー名を指定し、`{"permission":"ADMIN"}` を送ります。すでに別の ADMIN がいる場合、この操作は不要です。
2. 引き継ぎ後は、本人が再認証して `DELETE /internal/me` で退会できます。退会前に降格する場合は、別の ADMIN が同じ権限変更 API で退会者のユーザー名と降格先の権限（例 `{"permission":"PLAYER"}`）を指定します。

- **主なエラー**:
  - 401 Unauthorized (`missing_token` / `invalid_token`): 通常認証が必要
  - 401 Unauthorized (`recent_sign_in_required`): 再認証トークン未指定・不正・期限切れ
  - 401 Unauthorized (`invalid_credentials`): 削除対象アカウントと再認証情報の整合性が取れない認証失敗。詳細理由はレスポンスに含めず、サーバーログで監視します
  - 404 Not Found (`user_not_found`): ユーザーが見つからない
  - 409 Conflict (`last_admin_cannot_delete_account`): 最後の ADMIN による退会
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー（DB削除失敗など）

### PUT `/internal/me/comment`
- **フィーチャーフラグ**: `profile_comment` が有効な環境だけルートを登録します。無効なときは未登録パスと同じ 404 (`not_found`) で、認証やメンテナンス判定より前に返します。OpenAI Moderation API は呼びません。現在の定義では `develop` と `staging` が有効、`production` が無効です。設定は [configuration.md](configuration.md) を参照してください
- **認証**: Firebase Bearer 必須（strict認証。再認証は不要）
- **リクエストボディ**:

```json
{
  "comment": " よろしくお願いします "
}
```

`comment` は必須の文字列です。欠落・null・型不正・未知のフィールドは400です。前後の空白を除去した結果が空なら未設定に戻します（行がなくても成功）。それ以外は100 Unicodeコードポイント以下とし、制御文字（改行・タブを含む）とUnicodeの行区切り・段落区切りを拒否します。文字数と文字種は空白除去後に検証します。

検証を通ったコメントは、保存前に OpenAI Moderation API で内容を判定します。不適切と判定された場合と、判定結果を得られなかった場合は保存しません。未設定に戻す場合は判定しません。

- **レスポンス**: 200 OK

```json
{
  "comment": "よろしくお願いします"
}
```

削除時は `{"comment": null}` です。プレイヤー連携解除では消えず、ユーザー物理削除時は削除されます。レート制限は1分あたり10回/ユーザーです。

- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式不正
  - 400 Bad Request (`comment_too_long`): 空白除去後に100コードポイント超過
  - 400 Bad Request (`comment_invalid_char`): 不正な文字を含む
  - 400 Bad Request (`comment_inappropriate`): 内容判定で不適切とされた
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 429 Too Many Requests (`too_many_requests`): レート制限超過
  - 500 Internal Server Error (`internal_error`): 保存・削除失敗
  - 502 Bad Gateway (`comment_moderation_unavailable`): OpenAI Moderation API の障害などで内容を判定できない

### GET `/internal/me/x-account`
- **認証**: Firebase Bearer 必須
- **レスポンス**: 200 OK

```json
{
  "x_account": {
    "id": "1234567890",
    "username": "chunisupport"
  }
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `x_account` | object \| null | 最後に `PUT /internal/me/x-account` で取得した X アカウント。一度も取得していない場合は `null` |
| `x_account.id` | string | X の数値ユーザーID |
| `x_account.username` | string | `@` を除いた X のユーザー名 |

X の連携を解除したり、別の X アカウントに連携し直したりしても、保存済みの値は自動では消えません。クライアントは `x_account.id` を Firebase の `twitter.com` プロバイダのユーザーIDと照合し、一致する場合だけ表示してください。

- **主なエラー**:
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要

### PUT `/internal/me/x-account`
- **認証**: Firebase Bearer 必須
- **レート制限**: 1分あたり10回/ユーザー
- **リクエストボディ**:

```json
{
  "access_token": "<X ログイン直後に得た OAuth 1.0a アクセストークン>",
  "access_token_secret": "<同アクセストークンシークレット>"
}
```

Firebase の X ログイン（`TwitterAuthProvider`）で得た OAuth 1.0a のアクセストークンを使い、X API の `GET /2/users/me` で本人のユーザー名を取得して保存します。ユーザー名はクライアントから受け取らず、X API が返した値だけを保存します。

偽装を防ぐため、X API が返した数値ユーザーIDを、Firebase Admin SDK で取得したログイン中ユーザーの `twitter.com` プロバイダのユーザーIDと照合し、一致した場合だけ保存します。保存はユーザーごとに1件で、取得し直すたびに数値IDとユーザー名を更新します。別の X アカウントに連携し直して数値IDが変わった場合は、X アカウントの公開設定（現時点では API から変更できません）を非公開に戻します。

X API の署名には環境変数 `X_API_KEY` / `X_API_KEY_SECRET` を使います。Firebase の X ログインに設定した X アプリと同じキーである必要があります。

- **レスポンス**: 200 OK

```json
{
  "id": "1234567890",
  "username": "chunisupport"
}
```

- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式不正、未知のフィールド
  - 400 Bad Request (`invalid_x_credentials`): トークンが空、X がトークンを拒否した、または連携中とは別の X アカウントのトークン。ChuniSupport のセッションとは無関係のため 401 ではなく 400 を返します
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 409 Conflict (`x_account_not_linked`): ログイン中の Firebase ユーザーに X が連携されていない
  - 429 Too Many Requests (`too_many_requests`): レート制限超過
  - 502 Bad Gateway (`x_api_unavailable`): X API の障害・回数制限などで取得できない

### DELETE `/internal/me/player-data`
- **認証**: Firebase Bearer 必須
- **レスポンス**: 204 No Content（ボディなし）

ユーザーアカウントは残したまま、`users.player_id` を `NULL` にし、紐づく `players` および `player_records`/`player_worldsend_records`/`player_honors` を物理削除します。削除はトランザクション内で実行され、連携済みでない状態でも冪等に成功します。

- **主なエラー**:
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要

### GET `/internal/users/:username/favorite-songs`

対象ユーザーのお気に入り楽曲一覧を取得します。対象ユーザーが非公開の場合は、本人または承認済みフレンドのみ閲覧できます。

#### 認証

Firebase Bearer Token（任意）
- トークンあり: 非公開ユーザーでも本人または承認済みフレンドが取得可能
- トークンなし: 公開ユーザーのみ取得可能

#### リクエスト

| パラメータ | 型 | 必須 | 説明 |
| --- | --- | --- | --- |
| `username` | パス | 必須 | 対象ユーザー名（小文字英数字とアンダーバー5〜50文字、英数字を1文字以上含む） |

#### レスポンス（200 OK）

```json
{
  "items": [
    {
      "id": "0000000000000123",
      "title": "楽曲名",
      "jacket": "example.jpg",
      "favorited_at": "2026-07-05T12:34:56Z"
    }
  ]
}
```

| フィールド | 型 | 説明 |
| --- | --- | --- |
| `items` | array | お気に入り楽曲リスト。空の場合は `{"items":[]}` |
| `.id` | string | 楽曲識別子 |
| `.title` | string | 楽曲タイトル |
| `.jacket` | string or null | ジャケット画像ファイル名 |
| `.favorited_at` | string (ISO 8601) | お気に入り登録日時 |

#### エラー

| コード | HTTP | 条件 |
| --- | --- | --- |
| `user_not_found` | 404 | 対象ユーザーが存在しない、または非公開ユーザーを本人・承認済みフレンド以外が取得 |
| `player_not_linked` | 404 | ユーザーにプレイヤーが紐づいていない |

削除済み楽曲やWORLD'S END楽曲はレスポンスに含まれません。

### POST `/internal/me/favorite-songs`

認証済みユーザーのお気に入りに楽曲を登録します。

#### 認証

Firebase Bearer Token（必須）

#### リクエスト

```json
{
  "id": "0000000000000123"
}
```

| フィールド | 型 | 必須 | 説明 |
| --- | --- | --- | --- |
| `id` | string | 必須 | 楽曲識別子（16桁16進数） |

未知のトップレベルキーは拒否されます。

#### レスポンス（204 No Content）

成功時はレスポンスボディなし。

#### エラー

| コード | HTTP | 条件 |
| --- | --- | --- |
| `unauthorized` | 401 | 認証情報がない |
| `bad_request` | 400 | JSONデコード失敗 |
| `validation_failed` | 422 | `id` の形式不正 |
| `player_not_linked` | 404 | ユーザーにプレイヤーが紐づいていない |
| `song_not_found` | 404 | 楽曲が存在しない、論理削除済み、またはWORLD'S END |
| `favorite_song_limit_exceeded` | 400 | お気に入りが100件に達している（再登録時は発生しない） |

#### 備考

- 登録済み楽曲の再登録は成功し、登録日時を変更しません（冪等）
- お気に入りはプレイヤー単位で保持され、最大100件です

### DELETE `/internal/me/favorite-songs/:id`

認証済みユーザーのお気に入りから楽曲を解除します。

#### 認証

Firebase Bearer Token（必須）

#### リクエスト

| パラメータ | 型 | 必須 | 説明 |
| --- | --- | --- | --- |
| `id` | パス | 必須 | 楽曲識別子（16桁16進数） |

#### レスポンス（204 No Content）

成功時はレスポンスボディなし。

#### エラー

| コード | HTTP | 条件 |
| --- | --- | --- |
| `unauthorized` | 401 | 認証情報がない |
| `validation_failed` | 422 | `id` の形式不正 |
| `player_not_linked` | 404 | ユーザーにプレイヤーが紐づいていない |

#### 備考

- 未登録楽曲の解除も成功します（冪等）
- 論理削除済み、物理削除済み楽曲の解除も成功します

## `/internal/friends` グループ

フレンド関係は片方向レコード2件で管理します。申請中は `pending` の片方向レコード、承認後は双方向 `accepted` レコードです。拒否は申請レコード削除で表現し、`rejected` 状態は持ちません。`blocked` はDB上の予約ステータスですが、APIでは作成・更新しません。

フレンド枠の上限は、自分から送信した申請（`pending`）と承認済みフレンド（`accepted`）の合計100件です。予約ステータスの `blocked` は上限カウント対象外です。

非公開ユーザーのプロフィール、レーティング、レコード、スコア履歴、未解禁曲、お気に入り楽曲は、承認済みフレンドからは公開ユーザーと同じように閲覧できます。未認証または非フレンドからの参照では、ユーザー列挙を避けるため従来通り `user_not_found` 相当になります。

承認・拒否・取り消し・解除でも、申請やフレンド関係のない相手への応答は、非公開ユーザーと存在しないユーザーで変わりません。申請は `username` で相手を探す機能を兼ねるため、フレンド枠に空きがある間は、成否から相手の存在が分かります。大量の試行は、フレンド操作に共通のレートリミットで抑えます。

一覧レスポンスは `items` 配列で相手ユーザー概要を返します。

```json
{
  "items": [
    {
      "username": "frienduser",
      "player_level": 42,
      "player_name": "PLAYER",
      "rating": 15.25,
      "overpower_value": 18000.25,
      "possession": "gold",
      "is_private": false,
      "requested_at": "2026-07-08T12:00:00Z",
      "accepted_at": "2026-07-08T12:05:00Z"
    }
  ]
}
```

数値の内部ユーザーIDはレスポンスおよび操作パスへ公開しません。`overpower_value` はOVER POWER値、`possession` はポゼッション名（`"normal"` / `"silver"` / `"gold"` / `"platina"` / `"rainbow"` / `"kiwami"`）です。DBの数値IDは返しません。プレイヤーデータ未連携の場合、プレイヤー由来の項目（`player_level`、`player_name`、`rating`、`overpower_value`、`possession`）はすべて `null` です。
未承認の送受信申請では、非公開ユーザーのプレイヤー由来の項目をすべて `null` とし、公開ユーザーの概要だけを表示できます。承認済みフレンドは非公開設定でも概要を返します。

### GET `/internal/friends`

承認済みフレンド一覧を、成立日時降順で取得します。

### POST `/internal/friends/requests`

`username` の完全一致でフレンド申請します。相手から申請中の場合は、即時に双方向承認します。

```json
{
  "username": "targetuser"
}
```

成功時は `204 No Content` です。

| コード | HTTP | 条件 |
| --- | --- | --- |
| `validation_failed` | 400 | 自分自身への申請 |
| `validation_failed` | 422 | 不正な `username` |
| `user_not_found` | 404 | フレンド枠に空きがあり、対象ユーザーが存在しない |
| `friendship_limit_exceeded` | 400 | 自分から送信した申請（`pending`）と承認済みフレンド（`accepted`）の合計が100件に達している（対象ユーザーが存在しない場合も同じ） |
| `friendship_conflict` | 409 | 既に申請中、承認済み、または相手から承認済み関係がある |
| `too_many_requests` | 429 | フレンド操作のレートリミットを超過 |

### GET `/internal/friends/requests/received`

自分宛ての申請一覧を申請日時降順で取得します。

### GET `/internal/friends/requests/sent`

自分が送った申請一覧を申請日時降順で取得します。

### GET `/internal/friends/slots`

フレンド枠の上限と使用数を取得します。`used` は申請・承認時の上限判定と同じく、自分から送信した申請（`pending`）と承認済みフレンド（`accepted`）の合計です。相手から届いた申請は含みません。

```json
{
  "limit": 100,
  "used": 3
}
```

### POST `/internal/friends/requests/:username/accept`

指定ユーザーからの申請を承認し、双方向の `accepted` レコードを作成します。承認時に自分から送信した申請（`pending`）と承認済みフレンド（`accepted`）の合計が100件に達している場合は失敗します。

成功時は `204 No Content` です。

| コード | HTTP | 条件 |
| --- | --- | --- |
| `validation_failed` | 400 | 自分自身を指定 |
| `username_too_short` / `username_too_long` / `username_invalid_char` | 400 | `username` の形式不正 |
| `friend_request_not_found` | 404 | 指定ユーザーからの `pending` 申請が存在しない（対象ユーザーが存在しない場合も同じ） |
| `friendship_limit_exceeded` | 400 | 指定ユーザーからの `pending` 申請はあるが、自分から送信した申請（`pending`）と承認済みフレンド（`accepted`）の合計が100件に達している |
| `too_many_requests` | 429 | フレンド操作のレートリミットを超過 |

### POST `/internal/friends/requests/:username/reject`

指定ユーザーからの `pending` 申請を削除します。成功時は `204 No Content` です。

| コード | HTTP | 条件 |
| --- | --- | --- |
| `validation_failed` | 400 | 自分自身を指定 |
| `username_too_short` / `username_too_long` / `username_invalid_char` | 400 | `username` の形式不正 |
| `friend_request_not_found` | 404 | 指定ユーザーからの `pending` 申請が存在しない（対象ユーザーが存在しない場合も同じ） |
| `too_many_requests` | 429 | フレンド操作のレートリミットを超過 |

### DELETE `/internal/friends/requests/:username`

指定ユーザーへの自分からの `pending` 申請を取り消します。成功時は `204 No Content` です。

| コード | HTTP | 条件 |
| --- | --- | --- |
| `validation_failed` | 400 | 自分自身を指定 |
| `username_too_short` / `username_too_long` / `username_invalid_char` | 400 | `username` の形式不正 |
| `friend_request_not_found` | 404 | 指定ユーザーへの自分からの `pending` 申請が存在しない（対象ユーザーが存在しない場合も同じ） |
| `too_many_requests` | 429 | フレンド操作のレートリミットを超過 |

### DELETE `/internal/friends/:username`

指定ユーザーとの双方向フレンド関係を削除します。成功時は `204 No Content` です。フレンド関係がない場合や、対象ユーザーが存在しない場合も `204 No Content` を返します。相手が `username` を変更していた場合、変更前の `username` を指定すると、関係を残したまま `204 No Content` を返します。解除できたかどうかは、一覧を取得し直して確認してください。

| コード | HTTP | 条件 |
| --- | --- | --- |
| `validation_failed` | 400 | 自分自身を指定 |
| `username_too_short` / `username_too_long` / `username_invalid_char` | 400 | `username` の形式不正 |
| `too_many_requests` | 429 | フレンド操作のレートリミットを超過 |

## `/internal/friend-rankings` グループ

フレンドランキングは、自分と双方向 `accepted` のフレンドのうち、対象譜面をプレイ済みのユーザーだけを返します。未プレイユーザーは返しません。

### GET `/internal/friend-rankings/songs/:id/charts/:difficulty`

- **認証**: Firebase Bearer 必須
- **概要**: 通常譜面1つについて、自分と承認済みフレンド内の現在スコアランキングを取得します。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | 楽曲の表示用ID |
| `difficulty` | string | 難易度（`BASIC`, `ADVANCED`, `EXPERT`, `MASTER`, `ULTIMA`。短縮形は既存のパス難易度変換に従う） |

- **ソート・順位**:
  - `score` 降順
  - 同点内の表示順は `updated_at` 降順、`username` 昇順
  - 同点は同順位とし、次順位は件数分進めます（例: `1, 1, 3`）

- **レスポンス**: 200 OK

```json
{
  "song": {
    "id": "0000000000000001",
    "title": "楽曲名",
    "artist": "アーティスト名"
  },
  "chart": {
    "difficulty": "MASTER",
    "const": 14.5,
    "is_const_unknown": false,
    "is_worldsend": false
  },
  "ranking": [
    {
      "rank": 1,
      "username": "frienduser",
      "player_name": "PLAYER",
      "score": 1009500,
      "rating": 16.65,
      "overpower": 87.123,
      "overpower_percent": 98.7654,
      "clear_lamp": "CLEAR",
      "combo_lamp": "ALL JUSTICE",
      "full_chain": null,
      "updated_at": "2026-07-09T12:00:00Z",
      "is_self": false
    }
  ],
  "my_rank": null,
  "total": 1
}
```

`my_rank` は自分が対象譜面を未プレイの場合 `null` です。`combo_lamp` と `full_chain` はマスタ値が `NONE` の場合 `null` です。

- **主なエラー**:
  - 422 Unprocessable Entity (`validation_failed`): `id` の形式不正
  - 400 Bad Request (`invalid_difficulty`): 難易度が不正
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 404 Not Found (`chart_not_found`): 対象譜面が存在しない、または削除済み・WORLD'S END楽曲

### GET `/internal/friend-rankings/worldsend-songs/:id`

- **認証**: Firebase Bearer 必須
- **概要**: WORLD'S END譜面1つについて、自分と承認済みフレンド内の現在スコアランキングを取得します。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | WORLD'S END楽曲の表示用ID |

- **ソート・順位**:
  - `score` 降順
  - 同点内の表示順は `updated_at` 降順、`username` 昇順
  - 同点は同順位とし、次順位は件数分進めます（例: `1, 1, 3`）

- **レスポンス**: 200 OK

```json
{
  "song": {
    "id": "0000000000000002",
    "title": "WORLD'S END楽曲名",
    "artist": "アーティスト名"
  },
  "chart": {
    "difficulty": "WORLD'S END",
    "level_star": 5,
    "attribute": "狂",
    "is_worldsend": true
  },
  "ranking": [
    {
      "rank": 1,
      "username": "frienduser",
      "player_name": "PLAYER",
      "score": 1009500,
      "clear_lamp": "CLEAR",
      "combo_lamp": "ALL JUSTICE",
      "full_chain": null,
      "updated_at": "2026-07-09T12:00:00Z",
      "is_self": false
    }
  ],
  "my_rank": null,
  "total": 1
}
```

WORLD'S END はレーティング・OVER POWER計算の対象外のため、通常譜面で返す `const` / `is_const_unknown` / `rating` / `overpower` / `overpower_percent` は返しません。ランキング表示に必要なスコアとランプは `ranking` の各要素に含まれます。

- **主なエラー**:
  - 422 Unprocessable Entity (`validation_failed`): `id` の形式不正
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 404 Not Found (`chart_not_found`): 対象譜面が存在しない、または削除済み・通常楽曲
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/friend-rankings/courses/:id`

- **認証**: Firebase Bearer。
- **概要**: 有効なコースについて、自分と相互承認済みのフレンドの自己ベストを返します。順位と並び順はコース全体ランキングと同じです。
- **レスポンス**: 管理者向けコースランキングと同じフィールドに加え、`ranking` の各要素に本人かどうかを表す `is_self` を含みます。`total` は対象者のうち記録がある人数です。
- **エラー**: IDの形式不正は422、未認証は401、存在しないコースや削除済みコースは404です。

## `/internal/friend-comparisons` グループ

承認済みの双方向フレンド1人と、指定した1難易度の全有効通常譜面または全有効WORLD'S END譜面を比較します。コースと全難易度の一括取得は対象外です。公開アカウントであっても、承認済みフレンドでなければ比較できません。

未プレイも比較と集計の対象です。未プレイは `is_played: false`、`score: 0`、ランプと `updated_at` は `null` に正規化します。`is_played` はスコア値ではなく、通常譜面は `player_records`、WORLD'S ENDは `player_worldsend_records` の行の有無で判定するため、スコア0のレコードはプレイ済みです。

`score_difference` は常に `self.score - friend.score` です。自分のスコアが大きければ `SELF_WIN`、小さければ `FRIEND_WIN`、同じならランプや更新日時にかかわらず `DRAW` です。両者未プレイ、および片方だけプレイ済みでもスコア0の場合は引き分けです。

### GET `/internal/friend-comparisons/:username/charts/:difficulty`

- **認証**: Firebase Bearer 必須
- **概要**: 自分と指定した承認済みフレンドについて、指定難易度の全通常譜面のスコア比較と集計を返します。ページングはありません。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `username` | string | フレンド一覧APIが返す `username` |
| `difficulty` | string | `BASIC` / `ADVANCED` / `EXPERT` / `MASTER` / `ULTIMA`。大文字正規形のみ。小文字・混在・短縮形は不可 |

- **並び順**: `items` は楽曲マスタの内部ID昇順です。勝敗順やスコア差順は返しません。
- **レスポンス**: 200 OK

```json
{
  "difficulty": "MASTER",
  "self": {
    "username": "myuser",
    "player_name": "MY PLAYER"
  },
  "friend": {
    "username": "frienduser",
    "player_name": "FRIEND"
  },
  "summary": {
    "total_charts": 3,
    "self_wins": 1,
    "draws": 1,
    "friend_wins": 1,
    "self_played": 2,
    "friend_played": 1,
    "both_played": 1,
    "self_only_played": 1,
    "friend_only_played": 0,
    "both_unplayed": 1
  },
  "items": [
    {
      "song": {
        "id": "0000000000000001",
        "title": "楽曲名",
        "reading": "ガッキョクメイ",
        "artist": "アーティスト名",
        "jacket": "example.jpg"
      },
      "chart": {
        "const": 14.5,
        "is_const_unknown": false
      },
      "self": {
        "is_played": true,
        "score": 1009000,
        "clear_lamp": "CLEAR",
        "combo_lamp": "FULL COMBO",
        "full_chain": null,
        "updated_at": "2026-07-20T10:00:00Z"
      },
      "friend": {
        "is_played": true,
        "score": 1007500,
        "clear_lamp": "CLEAR",
        "combo_lamp": null,
        "full_chain": null,
        "updated_at": "2026-07-19T10:00:00Z"
      },
      "score_difference": 1500,
      "result": "SELF_WIN"
    }
  ]
}
```

`song.id` は楽曲の `display_id` です。数値の内部ユーザーIDと内部楽曲IDは返しません。通常譜面・WORLD'S ENDともに `song.reading` は楽曲名ソート用の読み（string | null）で、未設定の場合も `null` を返します。`song.jacket` は楽曲一覧などと同じジャケット画像IDで、未登録の場合は `null` です。`clear_lamp` / `combo_lamp` / `full_chain` は未プレイ、またはマスタ値 `NONE` の場合 `null` です。対象譜面が0件でもエラーにはせず、集計0かつ `items: []` を返します。

集計値には次の関係が成り立ちます。

```text
total_charts = self_wins + draws + friend_wins
total_charts = both_played + self_only_played + friend_only_played + both_unplayed
self_played = both_played + self_only_played
friend_played = both_played + friend_only_played
```

- **主なエラー**:
  - 400 Bad Request (`username_too_short` / `username_too_long` / `username_invalid_char`): `username` の形式不正
  - 400 Bad Request (`invalid_difficulty`): 難易度が未指定または許可値でない
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 404 Not Found (`friend_not_found`): 承認済み双方向フレンドではない、自分自身を指定した、または対象ユーザーが存在しない
  - 409 Conflict (`friend_score_comparison_unavailable`): 自分または承認済みフレンドがプレイヤーデータ未連携
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/friend-comparisons/:username/worldsend`

- **認証**: Firebase Bearer 必須
- **概要**: 自分と指定した承認済みフレンドについて、全有効WORLD'S END譜面のスコア比較と集計を返します。ページングはありません。
- **パスパラメータ**: `username` はフレンド一覧APIが返すユーザー名です。
- **並び順**: `items` は楽曲マスタの内部ID昇順です。
- **レスポンス**: 通常譜面の比較と同じ `self`、`friend`、`summary`、`items` の構造です。`difficulty` は `WORLD'S END`、各 `chart` は `level_star` と `attribute` を持ちます。値が未設定の場合もフィールドを返し、値は `null` です。`const` と `is_const_unknown` は返しません。

```json
{
  "difficulty": "WORLD'S END",
  "self": {"username": "myuser", "player_name": "MY PLAYER"},
  "friend": {"username": "frienduser", "player_name": "FRIEND"},
  "summary": {"total_charts": 1, "self_wins": 1, "draws": 0, "friend_wins": 0, "self_played": 1, "friend_played": 0, "both_played": 0, "self_only_played": 1, "friend_only_played": 0, "both_unplayed": 0},
  "items": [{
    "song": {"id": "0000000000000006", "title": "楽曲名", "reading": "ガッキョクメイ", "artist": "アーティスト名", "jacket": null},
    "chart": {"level_star": 4, "attribute": "蔵"},
    "self": {"is_played": true, "score": 1009000, "clear_lamp": "CLEAR", "combo_lamp": null, "full_chain": null, "updated_at": "2026-07-20T10:00:00Z"},
    "friend": {"is_played": false, "score": 0, "clear_lamp": null, "combo_lamp": null, "full_chain": null, "updated_at": null},
    "score_difference": 1009000,
    "result": "SELF_WIN"
  }]
}
```

対象譜面が0件でも集計0かつ `items: []` を返します。エラーは通常譜面の比較と共通ですが、難易度パラメータがないため `invalid_difficulty` は発生しません。

### GET `/internal/users/:username/locked-songs`
- **認証**: Firebase Bearer 任意
- **概要**: 指定ユーザーのプレイヤーに紐づく未解禁曲一覧を取得します。通常未解禁とULTIMA未解禁は `is_ultima` で区別されます。対象ユーザーが非公開設定の場合、本人または承認済みフレンド以外にはユーザーが存在しないものとして扱われます。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `username` | string | 対象ユーザー名 |

- **レスポンス**: 200 OK

```json
{
  "items": [
    {
      "id": "0000000000000001",
      "title": "楽曲名",
      "is_ultima": false
    },
    {
      "id": "0000000000000002",
      "title": "ULTIMA未解禁の楽曲名",
      "is_ultima": true
    }
  ]
}
```

**PlayerLockedSongsResponse フィールド**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `items` | PlayerLockedSongResponseItem[] | 未解禁曲の一覧。未解禁曲がない場合は空配列 |
| `items[].id` | string | 楽曲の表示用ID |
| `items[].title` | string | 楽曲名 |
| `items[].is_ultima` | bool | trueの場合はULTIMA譜面のみ未解禁、falseの場合は通常の未解禁 |

- **主なエラー**:
  - 404 Not Found (`user_not_found`): ユーザーが見つからない、または非公開設定で閲覧できない
  - 404 Not Found (`player_not_linked`): プレイヤーデータが連携されていない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### POST `/internal/me/locked-songs`
- **認証**: Firebase Bearer 必須
- **概要**: 自分のプレイヤーに未解禁曲を登録します。同じ曲・同じ `is_ultima` の登録は冪等に成功します。
- **リクエストボディ**:

```json
{
  "id": "0000000000000001",
  "is_ultima": false
}
```

| フィールド | 型 | 必須 | バリデーション |
| ---------- | -- | ---- | -------------- |
| `id` | string | ✓ | 楽曲の表示用ID |
| `is_ultima` | bool | - | trueの場合はULTIMA譜面のみ未解禁として登録。省略時はfalse |

- **レスポンス**: 204 No Content（ボディなし）
- WORLD'S END楽曲、削除済み楽曲、存在しない楽曲は登録できません。
- `is_ultima=true` の場合、対象楽曲にULTIMA譜面が存在しないと `chart_not_found` を返します。

- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式不正
  - 422 Unprocessable Entity (`validation_failed`): `id` が未指定または形式不正
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 404 Not Found (`player_not_linked`): プレイヤーデータが連携されていない
  - 404 Not Found (`song_not_found`): 楽曲が見つからない、または登録対象外
  - 404 Not Found (`chart_not_found`): ULTIMA譜面が存在しない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### DELETE `/internal/me/locked-songs/:id`
- **認証**: Firebase Bearer 必須
- **概要**: 自分のプレイヤーから指定した未解禁曲を解除します。対象の未解禁曲が存在しない場合でも204を返します。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | 楽曲の表示用ID |

- **クエリパラメータ**:

| パラメータ | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `is_ultima` | bool | - | trueの場合はULTIMA未解禁を解除。省略時はfalse |

- **レスポンス**: 204 No Content（ボディなし）

- **主なエラー**:
  - 400 Bad Request (`bad_request`): `is_ultima` がboolとして解釈できない
  - 422 Unprocessable Entity (`validation_failed`): `id` が未指定または形式不正
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 404 Not Found (`player_not_linked`): プレイヤーデータが連携されていない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### POST `/internal/me/locked-songs/batch`
- **認証**: Firebase Bearer 必須
- **概要**: 自分のプレイヤーに対して、未解禁曲の登録（`add`）と解除（`delete`）を1リクエストで実行します。
- **リクエストボディ**:

```json
{
  "add": [
    { "id": "0000000000000001", "is_ultima": false }
  ],
  "delete": [
    { "id": "0000000000000002", "is_ultima": true }
  ]
}
```

| フィールド | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `add` | object[] | - | 追加する未解禁曲の配列 |
| `delete` | object[] | - | 解除する未解禁曲の配列 |
| `add[].id` / `delete[].id` | string | ✓ | 楽曲の表示用ID |
| `add[].is_ultima` / `delete[].is_ultima` | bool | - | true の場合はULTIMA未解禁を対象 |

- **レスポンス**: 204 No Content（ボディなし）
- **実行順**: `add` を先に実行し、その後 `delete` を実行します。

- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式不正
  - 422 Unprocessable Entity (`validation_failed`): `id` が未指定または形式不正
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 404 Not Found (`player_not_linked`): プレイヤーデータが連携されていない
  - 404 Not Found (`song_not_found`): 追加対象の楽曲が見つからない、または登録対象外
  - 404 Not Found (`chart_not_found`): 追加対象で `is_ultima=true` かつ ULTIMA譜面が存在しない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/me/player-data/latest-update`

認証済みユーザーに紐づくプレイヤーの最新データ登録結果を返します。

- **認証**: Firebase Bearer必須
- **成功レスポンス**: `200 OK`
- **レスポンス形式**: `POST /internal/player-data/commit` の成功レスポンスから `skipped_records` を除き、保存形式の `schema_version` を追加したJSON
- DBの数値ID（プレイヤーID・マスタID）は返さず、`profile.class_emblem` / `profile.class_emblem_base` / `profile.possession` は名称で返します。ポゼッションを記録していない古い登録結果は `"normal"` として返します
- `counts` 内の各スキップ件数はそのまま含みます
- 保存済みの結果がない場合は `204 No Content` を返します。既存プレイヤーが本機能の導入後にまだデータ登録していない場合などが該当します

```json
{
  "schema_version": 4,
  "app_ver": "0.1.0",
  "imported_at": "2026-07-16T12:00:00+09:00",
  "profile": {},
  "summary": {},
  "metric_diffs": {},
  "statistics": {},
  "counts": {},
  "changes": []
}
```

schema version 1の保存済み結果も取得できますが、`metric_diffs` は含まれません。schema version 2には `rating` と `overpower_value` の差分だけが含まれ、`overpower_percent` はschema version 3から追加されます。

`record_statistics` の `fch_platinum` / `fch_rainbow` / `hard` / `brave` / `absolute` / `catastrophy` はschema version 4から保存されます。schema version 3以前の結果には、これらの項目は含まれません。

- **主なエラー**:
  - 401 Unauthorized (`missing_token` / `invalid_token`): Bearerトークン未指定または無効
  - 404 Not Found (`player_not_linked`): プレイヤー未連携

---

### GET `/internal/me/player-data/updates`

認証済みユーザーに紐づくプレイヤーの保存済みデータ登録結果を、収集日時の新しい順に最大5件返します。配列内の各要素は `GET /internal/me/player-data/latest-update` と同じ形式です。最新結果は先頭に含まれます。同じ収集日時・本文の再登録は世代を増やしません。保存済み結果がない場合は `200 OK` と空配列 `[]` を返します。プレイヤー未連携の場合は `404 player_not_linked` を返します。

---

## `/internal/player-data` グループ

### GET `/internal/player-data/missing-notes-charts`

有効な楽曲（削除済み除く）の通常譜面および WORLD'S END 譜面のうち、`notes` が未設定（`NULL`）または `0` の譜面を、ジャケットIDと難易度の組で返します。ジャケットIDが未設定の楽曲は対象外です。

ブックマークレットがプレイ履歴の詳細取得対象を絞り込む用途を想定しています。通常はプロセス内の共有楽曲カタログから返すため、DB へは問い合わせません。

- **認証**: 不要
- **レート制限**: 60 req/IP/min（内部API公開参照系の匿名IP枠と共有）
- **CORS**:
  - `https://new.chunithm-net.com` からの `GET` / `OPTIONS` を許可します。
  - それ以外の許可オリジンは通常どおり `cors.allow_origins` に従います。
- **レスポンスヘッダー**: `Cache-Control: no-store`

#### レスポンス（200 OK）

```json
{
  "charts": [
    {
      "jacket_img_id": "abc123def456",
      "difficulty": "MASTER"
    },
    {
      "jacket_img_id": "999888777666",
      "difficulty": "WORLDSEND"
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `charts` | array | ノーツ数が未設定または0の譜面の一覧。対象がない場合は空配列 `[]` |
| `charts[].jacket_img_id` | string | 楽曲のジャケットID（`songs.jacket`） |
| `charts[].difficulty` | string | 難易度（大文字統一：`BASIC` / `ADVANCED` / `EXPERT` / `MASTER` / `ULTIMA` / `WORLDSEND`） |

#### 主なエラー

- `429 Too Many Requests` (`too_many_requests`): レート制限超過
- `503 Service Unavailable` (`maintenance_mode`): メンテナンス中

---

### POST `/internal/player-data/temp`

プレイヤーデータ（gzip圧縮JSON）を一時保存します。保存データは5分で失効します。

このエンドポイントの一時保存先はDBではなく、APIプロセス内のインメモリ領域です。したがって、APIプロセスの再起動後や複数インスタンス構成では、発行済み `uploadToken` が引き継がれない場合があります。
また、有効期限切れデータの判定とメモリ回収は、この一時保存機能へのアクセス時にまとめて行う遅延クリーンアップ方式です。TTL経過直後に即座にメモリから削除されるわけではありませんが、次回アクセス時には期限切れとして扱われます。

- **認証**: 不要
- **レート制限**: 30 req/IP/min
- **CORS**:
  - `https://new.chunithm-net.com` からの `POST` / `OPTIONS` を許可します。
  - それ以外の許可オリジンは通常どおり `cors.allow_origins` に従います。
- **ヘッダー**:
  - `Content-Encoding: gzip`
  - `Content-Type: application/json`
- **制限**:
  - gzip後サイズ: 500KiB以下
  - 解凍後JSONサイズ: 5MiB以下
  - 同時保持件数: 1送信元あたり最大3件（IPv4はアドレス単位、IPv6は `/64` 単位）
  - 同時保持量: 1送信元あたり最大 約1.5MB（gzip後サイズの上限 × 3件）
  - 全体の保持量: gzip後サイズの合計で `temp_data.max_total_mb`（既定 64MB）まで
- **検証内容**:
  - この時点では `Content-Encoding: gzip`、`Content-Type: application/json`、gzip展開の可否、およびサイズ制限のみを検証します。
  - 受信したgzip本文をそのまま保持し、`PlayerDataPayload` へのデコードや妥当性検証は行いません。
  - そのため、JSON構文が壊れている本文や、`PlayerDataPayload` として解釈できない本文でも一時保存される場合があります。
  - 厳密な検証および実際の登録処理は `/internal/player-data/commit` 実行時に初めて行われます。
  - 認証状態は判定に使いません。認証済みブラウザから呼び出した場合でも、未認証と同じ扱いで受け付けます。

#### レスポンス（201 Created）

```json
{
  "uploadToken": "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "expiresAt": "2026-04-08T12:34:56Z"
}
```

#### 主なエラー

- `400 Bad Request`: gzip不正 / `Content-Encoding` 不正 / `Content-Type` 不正
- `413 Payload Too Large`: サイズ上限超過
- `409 Conflict`: 1送信元あたり保持件数上限超過
- `429 Too Many Requests`: レート超過
- `503 Service Unavailable`: 一時データ総量上限超過

### POST `/internal/player-data/commit`

一時保存済みデータを、認証済みユーザーに紐づけて確定保存します。

このエンドポイントでは、保存済み本文を `PlayerDataPayload` として解釈し、後述の登録処理を実行します。スコア差分、集計差分、件数の厳密な定義は [プレイヤーデータ登録時の差分仕様](./player_data_registration_diff_specification.md) を参照してください。一時データは登録処理の間 `uploadToken` 単位で処理中として予約され、登録に成功した時点で削除されます。登録処理がエラーになった場合は予約が解除されるため、有効期限内であれば同じ `uploadToken` で再試行できます。

第三者が一時保存したデータの `uploadToken` を開かせて、利用者のデータを上書きさせる攻撃を防ぐため、一時保存時と確定時の送信元を比べます。送信元はレートリミットと同じく、IPv4はアドレス単位、IPv6は `/64` 単位で比べます。送信元が異なり `confirmed` が `true` でない場合は登録せず、一時データに含まれる公式プロフィールを添えて `409 confirmation_required` を返します。このとき予約は解除され、一時データは残るため、利用者が自分のデータだと確認したあと、有効期限内であれば同じ `uploadToken` に `confirmed: true` を付けて確定できます。

- **認証**: 必須（Firebase Bearer）
- **レート制限**: 30秒あたり1回/ユーザー（`409 confirmation_required` は数えません）。確認要求も含めた試行は30秒あたり10回/ユーザーまで
- **リクエスト**:

```json
{
  "uploadToken": "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "confirmed": false
}
```

| フィールド | 型 | 必須 | 説明 |
| --- | --- | --- | --- |
| `uploadToken` | string | ○ | `POST /internal/player-data/temp` が返した UUID v4 |
| `confirmed` | boolean | - | 利用者が本人確認の画面で、自分のデータとして登録すると確認した場合に `true`。省略時は `false` |

#### レスポンス（200 OK）

登録結果の `PlayerDataResult` を返します（形式は後述のレスポンス例・レスポンススキーマを参照）。保存前状態との差分がある場合は `changes` も含まれます。

#### レスポンス（409 Conflict / `confirmation_required`）

一時保存時と送信元が異なり、`confirmed` が `true` でない場合に返します。通常のエラー形式の `error` に加え、利用者が CHUNITHM-NET の表示と見比べられるよう、一時データに含まれる公式値を `profile` に返します。

```json
{
  "error": {
    "status": 409,
    "code": "confirmation_required"
  },
  "profile": {
    "name": "PLAYER",
    "level": 120,
    "rating": 17.25,
    "overpower_value": 1234.56,
    "overpower_percent": 12.34,
    "class_emblem": "5",
    "class_emblem_base": "4",
    "possession": "rainbow",
    "team_name": "TEAM",
    "honors": [
      { "slot": 1, "name": "称号", "type_name": "normal", "image_url": "" }
    ],
    "last_played": "2026/12/01 12:34"
  }
}
```

| フィールド | 型 | 説明 |
| --- | --- | --- |
| `name` | string | プレイヤー名 |
| `level` | integer | プレイヤーレベル |
| `rating` | number \| null | 公式のプレイヤーレーティング |
| `overpower_value` | number \| null | 公式の OVER POWER 値 |
| `overpower_percent` | number \| null | 公式の OVER POWER 割合（%） |
| `class_emblem` | string \| null | クラスエンブレム名。登録時と同じ正規化でマスタに解決できない場合は `null` |
| `class_emblem_base` | string \| null | クラスエンブレムベース名。解決できない場合は `null` |
| `possession` | string | ポゼッション名。解決できない場合は登録時と同じく `normal` |
| `team_name` | string \| null | チーム名。前後の空白を除いて空なら `null` |
| `honors` | array | 登録時に保存対象となる称号のスロット順の配列。「お気に入りからランダム」、マスタにない称号種別、画像のないSP称号は含めません。形式は `PlayerDTO.honors` と同じで、`image_url` はSP称号のみ設定し、それ以外は空文字です |
| `last_played` | string \| null | CHUNITHM-NET に表示された最終プレイ日時の文字列。前後の空白を除いて空なら `null` |

#### 主なエラー

- `401 Unauthorized`: 未認証
- `400 Bad Request`: 保存済み本文がJSONとして解釈できない（再送しても結果が変わらないため、この時点で一時データは削除されます）
- `404 Not Found`: token期限切れ / 存在しない（登録成功後、または本文を解釈できず削除された後のtokenを含む）
- `409 Conflict`: 同じ `uploadToken` の確定処理が実行中（`conflict`）、本人確認が必要（`confirmation_required`、上記参照）、または `research_player_id` が記録済みのCHUNITHMアカウントと一致しない（`player_account_mismatch`。一時データは残るが、同じ本文では再試行しても拒否される）
- `422 Unprocessable Entity`: `uploadToken` の形式不正、プレイヤー名・日時形式・スコア整合性など `PlayerDataPayload` のバリデーション不正
- `500 Internal Server Error`: DB保存失敗などの想定外エラー（有効期限内であれば同じ `uploadToken` で再試行できる）

#### バリデーションの補足

- `uploadToken` は UUID v4 を要求します。
- 一時保存時点では厳密な妥当性検証を行わないため、`commit` 時に初めて不正データとして拒否されることがあります。
- 一時保存時点では JSON デコードすら行わないため、構文破損や型不一致も `commit` 時まで遅延します。
- `app_ver` は検証せず、未指定・任意文字列を許容します。プレイヤー名・日時形式を含むプレイヤーデータの入力不正は `422` として扱われます。

#### プレイヤーレーティング再計算の仕様

プレイヤーデータ登録時と日次再計算バッチで、公式本枠から以下の3つのレーティング値を計算して `players` テーブルに保存します:

| カラム名 | 型 | 説明 |
| -------- | -- | ---- |
| `calculated_player_rating` | DECIMAL(6,4) | プレイヤーレーティング（ベスト枠30曲 + 新曲枠20曲の加重平均） |
| `best_average_rating` | DECIMAL(6,4) | `best` 本枠の平均レーティング |
| `new_average_rating` | DECIMAL(6,4) | `new` 本枠の平均レーティング |

**計算の詳細**:

1. **本枠の判定**:
   - 登録時は公式 `best` と `new` だけを集計し、候補枠を含めません
   - 日次バッチでは現行バージョンのプレイヤーの正常な公式本枠を保持します。最終プレイ日時が現行バージョン稼働日のJST 07:00以降であるプレイヤーを現行バージョンとして扱います。今日と現行バージョンの切り替わりは [日付の切り替わり](chunithm_specs/date_boundary.md) のとおりで、公開バージョン一覧も同じ時刻です
   - 旧バージョンのプレイヤーと、対象となる通常譜面の記録があるのに `best` / `new` 本枠が両方とも空、または本枠の件数・`slot_order` が不正な現行バージョンのプレイヤーは、最新マスタと対象となる通常譜面のスコアから枠を再構築します
   - 候補枠だけが不正な現行バージョンのプレイヤーは公式本枠を保持し、枠を再構築しません
   - 不正な本枠からの再構築は再計算失敗にせず、再構築した本枠からレーティング3値とOVER POWERを更新します。推定した枠は次回のプレイヤーデータ登録で公式枠に置き換わります
   - バッチの新曲判定にはリリース日を使います
   - 日次バッチは、前回の再計算からマスタ（譜面定数・楽曲の削除など計算に使う項目）と計算ロジックが変わっておらず、登録や未解禁曲の更新もないプレイヤーを再計算しません。計算結果が前回と同じになるためです

2. **単曲レーティングの計算**: 
   - CHUNITHMのWiki記載の公式計算式に準拠（実装: [rating_service.go](../internal/domain/service/rating_service.go)）
   - 譜面定数が不明（`is_const_unknown=true`）な譜面も計算に含めます（除外するとより不正確になるため）

3. **プレイヤーレーティングの計算式**:
   ```
   プレイヤーレーティング = (ベスト枠30曲の合計 + 新曲枠20曲の合計) / 50
   ```

4. **ベスト枠平均の計算**:
   - `best` 本枠の合計を空き枠も含めて30で割る

5. **新曲枠平均の計算**:
   - `new` 本枠の合計を空き枠も含めて20で割る

**注意事項**:
- 日次バッチはキーセットページングでプレイヤーを順次処理します
- `official_player_rating` は入力データの `rating` フィールドから設定され、`calculated_player_rating` とは独立して保存されます
- `calculated_player_rating`、`best_average_rating`、`new_average_rating` は単曲レーティングを集計し、小数点以下4桁で切り捨てて保存されます

#### リクエストボディ例

`POST /internal/player-data/temp` で一時保存する本文（`PlayerDataPayload`）の例です。

```json
{
  "app_ver": "0.0.1a",
  "name": "プレイヤー名",
  "level": 217,
  "rating": 17.29,
  "last_played": "2025/11/02 16:42",
  "overpower": {
    "value": 96123.91,
    "percentage": 76.27
  },
  "class_emblem": {
    "medal_class": "06",
    "base_class": "04"
  },
  "possession": "rainbow",
  "team": {
    "name": "チーム名",
    "color": "green",
    "code": "AB12CD"
  },
  "honors": {
    "1": { "title": "称号1", "class": "platina", "img_url": "https://..." },
    "2": { "title": "称号2", "class": "silver", "img_url": "https://..." },
    "3": { "title": "称号3", "class": "normal", "img_url": "https://..." }
  },
  "scores": {
    "standard": [
      {
        "diff": "MAS",
        "idx": "2849",
        "score": 1002345,
        "clear_lamp": "brave",
        "cmb_lv": 2,
        "fch_lv": 1,
        "slot": "best",
        "order": 1
      }
    ],
    "worldsend": [
      {
        "diff": "WE",
        "idx": "8001",
        "score": 990000,
        "clear_lamp": "clear",
        "cmb_lv": 1,
        "fch_lv": 1
      }
    ],
    "course": [
      {
        "score": 3023238,
        "is_clear": true,
        "cmb_lv": 1,
        "idx": "50020"
      }
    ]
  },
  "score_history": [
    {
      "title": "曲名",
      "diff": "MASTER",
      "jacket_img_id": "f4364273b04ec545",
      "score": 1002345,
      "is_new": true,
      "played_at": "2025/11/02 16:42",
      "clear_lamp": "brave",
      "cmb_lv": 2,
      "fch_lv": 1
    }
  ],
  "updated_at": "2025-11-27T10:30:03+09:00"
}
```

#### リクエストボディスキーマ

| フィールド | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `app_ver` | string | - | インポートアプリのバージョン。互換性確認用の情報として保存するだけで、未指定・任意文字列を許容します |
| `name` | string | ✓ | プレイヤー名（全角8文字以内、半角英数字・半角カタカナ不可） |
| `level` | number | ✓ | プレイヤーレベル |
| `rating` | number | ✓ | レーティング |
| `last_played` | string | ✓ | 最終プレイ日時 (`YYYY/MM/DD HH:mm` 形式) |
| `overpower.value` | number | ✓ | 公式オーバーパワー値（`players.official_overpower` に保存。通常譜面スコアから再計算する `overpower_value` とは別管理） |
| `overpower.percentage` | number | ✓ | CHUNITHM-NETに表示された公式OP%（`players.official_overpower_percent` に保存。通常譜面スコアから再計算する `overpower_percent` とは別管理） |
| `class_emblem.medal_class` | string | ✓ | クラスエンブレム（0埋め2桁） |
| `class_emblem.base_class` | string | ✓ | クラスエンブレムベース（0埋め2桁） |
| `possession` | string | | ポゼッション（`normal`、`silver`、`gold`、`platina`、`rainbow`、`kiwami`）。省略時は`normal` |
| `team` | object \| null | | 所属チーム。チーム未所属の場合は省略または`null` |
| `team.name` | string | | チーム名 |
| `team.color` | string | | チームカラー |
| `team.code` | string | | チームコード（大文字英数字6桁）。チームを一意に識別するために使用します |
| `honors` | object | | 称号情報（キー: スロット番号 "1"〜"3"） |
| `scores.standard` | array | ✓ | 通常譜面スコア配列 |
| `scores.worldsend` | array | ✓ | WORLD'S END スコア配列 |
| `scores.course` | array | | コーススコア配列。省略時は空配列として扱う |
| `score_history` | array | ✓ | 直近のプレイ履歴。新しい順で1〜50件 |
| `updated_at` | string | ✓ | 更新日時 (ISO8601)。秒未満は切り捨てます。サーバーの現在時刻より5分を超えて先の日時は`422 validation_failed`となります |
| `research_player_id` | string | | 譜面定数調査用ID。ブックマークレットがブラウザ内でフレンドコードから作るSHA-256の16進表記（小文字64文字）。値そのものはプレイヤーデータとして保存せず、[譜面定数調査サイトへの送信](#譜面定数調査サイトへの送信)と[CHUNITHMアカウントの切り替え検知](#chunithmアカウントの切り替え検知)にだけ使います（`POST /internal/player-data/temp` では本文ごと一時データに含まれ、commit または有効期限切れで消えます）。切り替え検知のため、サーバーの秘密鍵でHMAC-SHA256した不可逆なハッシュだけを保存します。省略時や形式が違う場合は、送信と切り替え検知を行わないだけでエラーにしません |

`rating`、`overpower.value`、`overpower.percentage`は常にセットかつ小数第2位までの値として必要です。いずれかの省略・`null`・小数第3位以下を含む値は`422 validation_failed`となり、既存の公式値を更新しません。`overpower.percentage`は0以上100以下です。既存の`data_collected_at`より古い`updated_at`、同一`updated_at`で異なる公式指標を送信した場合、または同一`updated_at`で保存済み本文と異なる本文を送信した場合は`409 conflict`となり、現在値と履歴の時系列を維持します。同一`updated_at`の再送は、本文のSHA-256ハッシュも一致する場合のみ冪等な入力として受け付けます。

#### 直近のプレイ履歴

| フィールド | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `title` | string | ✓ | CHUNITHM-NETに表示される曲名。300文字まで。登録時の譜面照合に使用 |
| `diff` | string | ✓ | `BASIC`、`ADVANCED`、`EXPERT`、`MASTER`、`ULTIMA`、`WORLD'S END`。通常譜面は登録済みスコアと同じ略記も可。WORLD'S END は `WE`、`WORLDSEND` も可。大文字小文字を区別しない |
| `jacket_img_id` | string \| null | | 拡張子を除いたジャケット画像名。20文字まで |
| `score` | integer | ✓ | 0〜1,010,000 |
| `is_new` | boolean | ✓ | NEW RECORD が表示されたか。プレイ履歴には保存しないが、新規または成績更新された通常譜面・WORLD'S END譜面の `updated_at` に一致する `played_at` を反映する判定に使用 |
| `played_at` | string | ✓ | 日本時間の `YYYY/MM/DD HH:mm`。保存時にUTCに変換 |
| `clear_lamp` | string \| null | | 既存スコアと同じクリアランプ。`null` または省略は `FAILED` |
| `cmb_lv` | integer | ✓ | 1: なし、2: FULL COMBO、3: ALL JUSTICE |
| `fch_lv` | integer | ✓ | 1: なし、2: FULL CHAIN PLATINUM、3: FULL CHAIN GOLD、4: FULL CHAIN RAINBOW（`cmb_lv=3` が必須） |

受信順で履歴全体を置き換えます。同一日時・同一本文の再送では保存済みの履歴を維持します。ジャケット画像IDと難易度で譜面を照合し、同じ画像を使う譜面が複数ある場合は曲名も確認します。譜面を一意に特定できない場合も、再照合用のジャケット画像IDと難易度を含むプレイ履歴を保存します。

通常譜面または WORLD'S END 譜面が新規登録または成績更新される際、同じ譜面に一意に照合できた `is_new: true` かつスコア一致の履歴があり、その `played_at` が `TIMESTAMP` の有効範囲内かつリクエストの `updated_at` 以下（既存レコード更新時は前回 `updated_at` より新しい場合）であれば、その最新の `played_at` をレコードの `updated_at` に採用します。条件を満たさない場合は従来どおりリクエストの `updated_at` を使用します。成績変化のない既存レコードの `updated_at` は更新しません。

`score_history` の欠落、`null`、空配列、51件以上、または不正な項目を含む配列は `422 validation_failed` となります。履歴の保存に失敗したときはスコアを含めて登録全体をロールバックします。

#### CHUNITHMアカウントの切り替え検知

別のCHUNITHMアカウントのデータで既存のプレイヤーデータを上書きしないよう、`research_player_id` から登録元のアカウントを照合します。

- `research_player_id` が小文字16進64文字の場合だけ、`HMAC-SHA256(サーバーの秘密鍵, "player-friend-code:v1:" + research_player_id)` を小文字16進64文字で求めます。フレンドコードと `research_player_id` そのものは保存しません
- プレイヤーにハッシュが記録されていなければ（新規プレイヤーを含む）、そのハッシュを記録して登録します
- 記録済みのハッシュと一致すれば登録します。一致しない場合は `409 player_account_mismatch` を返し、登録全体をロールバックします。この場合は譜面定数調査サイトへも送信しません。記録済みのハッシュを置き換えるオプションはありません
- `research_player_id` がない、または形式が違う場合は照合せず、記録済みのハッシュもそのまま維持します（古いブックマークレットとの互換のため）

#### 所属チーム

所属チームは`team`の内容に応じて次のように保存します。チーム名は変更できるため、チームの識別には`team.code`を使います。

- `team`がない、または`team.name`と`team.code`がともに空の場合は、チーム未所属として保存します。
- `team.name`はあるが`team.code`がない場合は、所属先を特定できないため保存済みの所属を維持します。
- `team.code`がある場合は、そのチームに所属させ、チーム名とカラーも保存します。`team.code`が大文字英数字6桁でない場合、`team.name`が空または64文字を超える場合、`team.color`が英小文字・数字・`_`・`-`以外を含むか16文字を超える場合は`422 validation_failed`となります。

チームはChuniSupport上で独立して管理せず、同じチームコードを持つプレイヤーの集まりとして扱います。チーム名とカラーはプレイヤーごとに保存するため、チーム名の変更前後のデータが混在する間はメンバーによって値が異なることがあります。

#### 譜面定数調査サイトへの送信

管理者が [`PUT /internal/admin/chart-constant-research`](#put-internaladminchart-constant-research) で送信を有効にしている間は、登録に成功するたびに、通常譜面のベスト枠・新曲枠と各候補枠を譜面定数調査サイト（chuni.kichi2004.jp）へ送ります。初期状態は送信しません。送信先は環境変数 `CHART_CONSTANT_RESEARCH_URL` で、未設定の環境では送信しません（[configuration.md](configuration.md#譜面定数調査サイトへの送信)）。

- `research_player_id` がない、または形式が違う場合は送りません
- 枠はリクエストの `slot` / `order` をそのまま使い、ベスト枠・新曲枠・ベスト候補枠・新曲候補枠を分けて、それぞれ `order` の昇順で送ります。枠外（`none`）と WORLD'S END は送りません
- 同じ譜面（公式IDと難易度）が複数ある場合は、登録と同じくスコアが範囲外の要素を除いたうえで最後の要素だけを使います（最後の要素が枠外なら送りません）
- 枠の要素のスコアが `0`〜`1010000` の範囲外で同じ譜面に範囲内の要素がない場合、または枠の譜面の `order` がない・`1`〜枠の上限（ベスト枠30、新曲枠20、各候補枠10）の範囲外・同じ枠内で重複している場合は、その登録の送信をすべて取りやめます
- 送信は登録の確定後にバックグラウンドで行い、レスポンスは送信の完了を待たずに返します。送信の失敗やタイムアウト（60秒）、調査サイト側で計算を適用できなかった場合はログに残すだけで、登録結果とレスポンスは変わりません。クライアントが切断しても送信は打ち切りません。サーバー停止時に送信中だったデータは送られません
- 同じ内容の再登録でも毎回送ります

**スコアエントリスキーマ (`scores.standard` / `scores.worldsend` の各要素)**:

| フィールド | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `diff` | string | ✓ | 難易度 (`BAS`, `ADV`, `EXP`, `MAS`, `ULT`, `WE`) |
| `idx` | string | ✓ | 楽曲の公式インデックス |
| `score` | number | ✓ | スコア (0〜1,010,000) |
| `clear_lamp` | string \| null | | クリアランプ (`clear`, `hard`, `brave`, `absolute`, `catastrophy`, `null`=FAILED) |
| `cmb_lv` | number \| null | | コンボランプ (1=NONE, 2=FULL COMBO, 3=ALL JUSTICE) |
| `fch_lv` | number \| null | | フルチェイン（**1=NONE, 2=PLATINUM, 3=GOLD, 4=RAINBOW**。4の場合は `cmb_lv=3` が必須） |
| `slot` | string \| null | | スロット (`best`, `best_candidate`, `new`, `new_candidate`, `null`=none) |
| `order` | number \| null | | スロット内順序 |

`scores.standard` は登録時点の公式レーティング枠の完全なスナップショットとして扱います。登録後の通常譜面の枠は、保存対象になった各要素の `slot` / `order` と一致します。成績・枠情報ともに変わらない行は書き込まず、枠情報だけが変わる行は成績の更新日時を維持します。配列に含まれない譜面やマスタ解決などでスキップされた枠外・候補枠の譜面は、スコア行を残したまま `slot=none`、`order=null` になります。空配列の場合も既存枠をすべて解除します。ただし、要素が1件以上あるのに `slot` が `best` / `new` の要素が1件もない場合は、枠ページの取得失敗とみなして `422 validation_failed` で拒否し、既存枠を保持します。また、`best` / `new` の要素を範囲外スコア、難易度・ランプの解決失敗などで保存できない場合も、登録全体を `422 validation_failed` で拒否します。ただし、楽曲・譜面マスタに未登録の譜面は、新曲の公開からマスタ反映までの時間差で正しいデータにも含まれるため拒否しません。その譜面だけを保存せずに `skipped_records` へ含め、残りの枠を登録します。保存しなかった譜面はレーティングの再計算に含まれないため、マスタ反映後に再登録するまで `calculated_player_rating` は低めになります。`best` / `new` の要素が1件も保存できない場合は、収集やマスタ読み込みの異常とみなして `422 validation_failed` で拒否します。WORLD'S ENDとコースはこの枠解除処理の対象外です。

同一譜面が複数ある場合は最後の要素へ正規化してから枠を検証します。`none` の `order` は `null`、`best` は1〜30で最大30件、`new` は1〜20で最大20件、`best_candidate` / `new_candidate` は1〜10でそれぞれ最大10件とし、同じ枠内の `order` は一意でなければなりません。違反時は `422 validation_failed` となり、既存枠を含む登録内容は更新しません。

`best` / `new` の `order` は、それぞれ1位から件数分まで連続している必要があります。楽曲・譜面マスタ未登録で保存しない譜面の `order` も、件数・上限・連続性の判定に含めます（未登録の譜面が占める順位は欠番として扱いません）。上限未満の枠や片方が空の枠も許容しますが、先頭・途中に欠番がある場合は `422 validation_failed` で拒否します。保存済み枠との件数比較は行いません。そのため、payloadから末尾だけが欠落して順位が連続している場合や、片方の枠が丸ごと欠落している場合は、この検証では検知できません。

**コースエントリスキーマ (`scores.course` の各要素)**:

| フィールド | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `idx` | string | ✓ | コースの公式インデックス |
| `score` | number | ✓ | 3曲合計スコア (0〜3,030,000) |
| `is_clear` | boolean | ✓ | コースクリア状態。コンボランプとは独立して保存する |
| `cmb_lv` | number | ✓ | 1=NONE、2=FULL COMBO、3=ALL JUSTICE |

- **レスポンス**: 200 OK。登録結果 `PlayerDataResult` を返します。
  - `profile.rating` と `summary.rating` は保存済み全スコアから再計算した `calculated_player_rating` です。入力データの公式RATINGではありません。
  - `summary.overpower_value` は通常楽曲レコードから再集計して保存されるOVER POWER値です。
  - `summary.overpower_percentage` は登録処理時点の計算結果です。`players` テーブルには保存されず、プロフィール系レスポンスでは最新マスタデータとプレイヤーの未解禁設定（未解禁/解禁済みの譜面）を組み合わせて分母を再計算し、その分母を使って随時計算された `overpower_percent` が返ります。

#### レスポンス例

```json
{
  "app_ver": "0.0.1a",
  "imported_at": "2025-11-27T10:45:00+09:00",
  "profile": {
    "name": "プレイヤー名",
    "level": 217,
    "rating": 17.29,
    "class_emblem": "inf",
    "class_emblem_base": "4",
    "possession": "rainbow",
    "last_played_at": "2025-11-02T16:42:00+09:00",
    "overpower_value": 96123.91,
    "overpower_percent": 76.27011
  },
  "summary": {
    "name": "プレイヤー名",
    "level": 217,
    "rating": 17.29,
    "last_played_at": "2025-11-02T16:42:00+09:00",
    "overpower_value": 96123.91,
    "overpower_percentage": 76.27011
  },
  "metric_diffs": {
    "rating": { "before": 17.28, "after": 17.29, "delta": 0.01 },
    "overpower_value": { "before": 96120.123, "after": 96123.91, "delta": 3.787 },
    "overpower_percent": { "before": 76.26789, "after": 76.27011, "delta": 0.00222 }
  },
  "statistics": {
    "overall": {
      "total_high_score": { "before": 1183268650, "after": 1183287650, "delta": 19000 },
      "record_statistics": {
        "aj": { "before": 64, "after": 65, "delta": 1 },
        "fc": { "before": 284, "after": 285, "delta": 1 },
        "clr": { "before": 1173, "after": 1173, "delta": 0 },
        "fch": { "before": 25, "after": 25, "delta": 0 },
        "max": { "before": 3, "after": 3, "delta": 0 },
        "sss_plus": { "before": 120, "after": 121, "delta": 1 },
        "sss": { "before": 300, "after": 301, "delta": 1 },
        "ss_plus": { "before": 450, "after": 451, "delta": 1 },
        "ss": { "before": 700, "after": 701, "delta": 1 },
        "s_plus": { "before": 900, "after": 901, "delta": 1 },
        "s": { "before": 1050, "after": 1051, "delta": 1 },
        "fch_platinum": { "before": 10, "after": 10, "delta": 0 },
        "fch_rainbow": { "before": 1, "after": 1, "delta": 0 },
        "hard": { "before": 800, "after": 801, "delta": 1 },
        "brave": { "before": 300, "after": 300, "delta": 0 },
        "absolute": { "before": 90, "after": 90, "delta": 0 },
        "catastrophy": { "before": 1, "after": 1, "delta": 0 }
      }
    },
    "by_difficulty": {
      "BASIC": {
        "total_high_score": { "before": 1000000, "after": 1000000, "delta": 0 },
        "record_statistics": {
          "aj": { "before": 1, "after": 1, "delta": 0 }, "fc": { "before": 1, "after": 1, "delta": 0 },
          "clr": { "before": 1, "after": 1, "delta": 0 }, "fch": { "before": 0, "after": 0, "delta": 0 },
          "max": { "before": 0, "after": 0, "delta": 0 }, "sss_plus": { "before": 0, "after": 0, "delta": 0 },
          "sss": { "before": 0, "after": 0, "delta": 0 }, "ss_plus": { "before": 0, "after": 0, "delta": 0 },
          "ss": { "before": 1, "after": 1, "delta": 0 },
          "s_plus": { "before": 1, "after": 1, "delta": 0 },
          "s": { "before": 1, "after": 1, "delta": 0 }
        }
      },
      "WE": {
        "total_high_score": { "before": 118000000, "after": 118019000, "delta": 19000 },
        "record_statistics": {
          "aj": { "before": 8, "after": 8, "delta": 0 }, "fc": { "before": 30, "after": 31, "delta": 1 },
          "clr": { "before": 100, "after": 101, "delta": 1 }, "fch": { "before": 2, "after": 2, "delta": 0 },
          "max": { "before": 1, "after": 1, "delta": 0 }, "sss_plus": { "before": 10, "after": 10, "delta": 0 },
          "sss": { "before": 25, "after": 25, "delta": 0 }, "ss_plus": { "before": 40, "after": 40, "delta": 0 },
          "ss": { "before": 60, "after": 60, "delta": 0 },
          "s_plus": { "before": 80, "after": 81, "delta": 1 },
          "s": { "before": 90, "after": 91, "delta": 1 }
        }
      }
    }
  },
  "counts": {
    "standard_records_upserted": 1185,
    "worldsend_records_upserted": 120,
    "standard_records_skipped": 0,
    "worldsend_records_skipped": 0,
    "honors_skipped": 0,
    "standard_records_actually_changed": 12,
    "worldsend_records_actually_changed": 3
  },
  "changes": [
    {
      "record_type": "standard",
      "change_type": "updated",
      "idx": "2849",
      "diff": "MASTER",
      "before": {
        "score": 990000,
        "clear_lamp": "CLEAR",
        "combo_lamp": null,
        "full_chain": null
      },
      "after": {
        "score": 1002345,
        "clear_lamp": "BRAVE",
        "combo_lamp": "FULL COMBO",
        "full_chain": null
      }
    },
    {
      "record_type": "worldsend",
      "change_type": "new",
      "idx": "8001",
      "diff": "WE",
      "before": null,
      "after": {
        "score": 990000,
        "clear_lamp": "CLEAR",
        "combo_lamp": null,
        "full_chain": null
      }
    }
  ],
  "skipped_records": [
    {
      "record_type": "standard",
      "reason": "unknown_song",
      "details": "idx=9999"
    }
  ]
}
```

#### レスポンススキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `app_ver` | string | リクエストのアプリバージョン |
| `imported_at` | string | インポート実行日時 (ISO8601) |
| `profile` | object | 登録後のプレイヤープロフィール情報。マスタ参照は名称で返し、DBの数値ID（プレイヤーID・マスタID）は含みません。`class_emblem` / `class_emblem_base` はマスタ名（`"1"`〜`"5"`、`"inf"`）で、未設定または解決できない場合は `null` です。`possession` はポゼッション名（`"normal"` / `"silver"` / `"gold"` / `"platina"` / `"rainbow"` / `"kiwami"`）です |
| `summary` | object | プレイヤーサマリー情報 |
| `metric_diffs` | object | 計算レート、OVER POWER値、OP%の登録前後差分。各項目は `before` / `after` / `delta` を含みます |
| `statistics` | object | 通常譜面とWORLD'S ENDの登録前後集計。全体と難易度別の `before` / `after` / `delta` を含みます |
| `counts` | object | 各種レコードの処理件数。`*_actually_changed` は保存前状態と比較して `new` または `updated` になった件数 |
| `changes` | array | 実際に新規追加または更新されたスコア差分。0件の場合は空配列。詳細は最大100件 |
| `skipped_records` | array | スキップされたレコード情報。0件の場合は空配列 |

`statistics.overall` は通常譜面の全難易度、`statistics.by_difficulty` は通常難易度別およびWORLD'S ENDの集計です。`by_difficulty` にはデータの有無にかかわらず `BASIC` / `ADVANCED` / `EXPERT` / `MASTER` / `ULTIMA` / `WE` の6キーを返します。`WE` はWORLD'S ENDを表し、`overall` には含まれません。例では通常難易度を簡略化して `BASIC` だけ記載しています。

`total_high_score` は削除済み楽曲を除く対象グループのスコア合計です。`record_statistics` は `aj` / `fc` / `clr` / `fch` / `max` / `sss_plus` / `sss` / `ss_plus` / `ss` / `s_plus` / `s` / `fch_platinum` / `fch_rainbow` / `hard` / `brave` / `absolute` / `catastrophy` の累積達成件数です。スコアランクは各ボーダー以上を数え、`s_plus` は990,000点以上、`s` は975,000点以上です。ランプもそのランプ以上を数え、`fch` はFULL CHAIN GOLD以上、`fch_platinum` はFULL CHAIN PLATINUM以上、`fch_rainbow` はFULL CHAIN RAINBOW、`hard` はHARD以上（HARD / BRAVE / ABSOLUTE / CATASTROPHY）、`brave` はBRAVE以上、`absolute` はABSOLUTE以上、`catastrophy` はCATASTROPHYの件数です。各値は `delta = after - before` で、減少時は負数になります。

`metric_diffs.rating` は保存済み全スコアから計算したレート、`metric_diffs.overpower_value` は通常楽曲レコードから再集計したOVER POWER値の差分です。`metric_diffs.overpower_percent` の `before` は更新前OVER POWER値を登録処理時点の `after` と同じ最大OVER POWER合計で割合へ変換した値であり、`delta` は小数点以下5桁で丸めたパーセントポイント差です。初回登録など登録前の値が存在しない場合、`before` と `delta` は `null` になります。

**`changes` の要素スキーマ**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `record_type` | string | `standard`、`worldsend`、または`course` |
| `change_type` | string | 未登録レコードは `new`、保存済みレコードの比較対象カラムが変化した場合は `updated` |
| `idx` | string | 楽曲の公式インデックス |
| `diff` | string | 通常譜面は大文字難易度名、WORLD'S ENDは`WE`。コースでは省略 |
| `course_class` | string | コースの場合のみコースクラス |
| `before` | object \| null | 更新前状態。`change_type=new` では `null` |
| `after` | object | 登録後状態 |

通常譜面とWORLD'S ENDの`before` / `after` は常に `score`, `clear_lamp`, `combo_lamp`, `full_chain` を含みます。コースではこれに`is_clear`を追加し、`course_class`でクラスを返します。ランプ名はマスタの `Name` を返し、`none`相当・未設定は`null`です。`slot` / `order`は保存されますが、差分判定および`changes`には含めません。同一payload内で同じ対象キーが複数回現れた場合は、最後の1件を保存・差分表示の対象にします。`changes`は`idx`を数値として昇順に並べ、同一`idx`の場合は`record_type`、`diff`（`BASIC`→`ADVANCED`→`EXPERT`→`MASTER`→`ULTIMA`→`WE`、定義外の値は末尾に文字列昇順）の順で並びます。`idx`を数値として解釈できない値は末尾に並びます。`counts.*_actually_changed`は実際に変化した全件数で、`changes`はレスポンスサイズ抑制のため最大100件です。

---

## 目標（Goal）API

目標はユーザー個人のデータであり、認証済みユーザーの個人データ操作が集約されている `/internal/me` 配下に配置されます。他ユーザーには公開しません。

- 1ユーザーあたり目標上限は **300件** です。
- 1ユーザーあたり目標グループ上限は **20件** です。空グループも保持されます。
- 目標は「属性（`attributes`）」と「成果（`achievement`）」を持ちます。
- 外部API（`/v1`）には公開しません。

### GoalGroup オブジェクト

```json
{
  "id": 3,
  "name": "攻略中",
  "sort_order": 1,
  "created_at": "2026-01-01T09:00:00+09:00"
}
```

- `name` はtrim後1〜30文字で、制御文字を許可しません。
- 同一ユーザー内の名前は大文字小文字を区別せず重複不可です。
- `sort_order` はユーザー内で1から始まる連番です。
- 未分類はグループレコードを持たず、Goalの `group_id: null` で表します。表示上は常にグループの末尾です。

### Goal オブジェクト

```json
{
  "id": 1,
  "group_id": 3,
  "title": "マスター14+ 100枚",
  "achievement_type": "score_count",
  "achievement_params": { "score": 1007500, "count": 100 },
  "attributes": { "diff": 4, "const": { "min": 14.0, "max": 14.9 } },
  "invert_value": false,
  "invert_percentage": true,
  "gauge_start": 0,
  "apply_gauge_start_to_percentage": false,
  "sort_order": 1,
  "created_at": "2026-01-01T09:00:00+09:00"
}
```

| フィールド | 型 | 方向 | 説明 |
|---|---|---|---|
| `id` | `integer` | レスポンスのみ | 目標ID（自動採番） |
| `group_id` | `integer \| null` | 双方向 | 所属グループID。`null` または省略時は未分類 |
| `title` | `string` | 双方向 | 目標タイトル。trim後30文字以内、空文字不可、制御文字不可 |
| `achievement_type` | `string` | 双方向 | 成果種別コード（`achievement_types.code` と完全一致。大文字小文字の混在不可） |
| `achievement_params` | `object` | 双方向 | 成果種別ごとの可変パラメータ（詳細は後述） |
| `attributes` | `object` | 双方向 | 対象譜面の絞り込み条件（詳細は後述）。空オブジェクト `{}` は全譜面対象 |
| `invert_value` | `boolean` | 双方向 | `28/100` などの実数値表示用反転フラグ。サーバー側の達成判定には影響しない |
| `invert_percentage` | `boolean` | 双方向 | パーセンテージ表示用反転フラグ。サーバー側の達成判定には影響しない |
| `gauge_start` | `number` | 双方向 | 進捗ゲージを0%として描く値（ゲージのスタート位置）。単位は `achievement_type` の現在値と同じ。`0` は従来どおり0から描く。表示専用でサーバー側の達成判定には影響しない |
| `apply_gauge_start_to_percentage` | `boolean` | 双方向 | 達成率表示もゲージと同じく `gauge_start` から計算するか。`gauge_start` が `0` の場合と `avg_score` の場合は常に `false` として保存する |
| `sort_order` | `integer` | レスポンスのみ | 同一グループ内での表示順。1から始まる連番 |
| `created_at` | `string` | レスポンスのみ | 作成日時（RFC3339、タイムゾーンオフセット付き） |

**作成・更新リクエストでの省略可否**:

- `title` / `achievement_type` / `achievement_params` は必須です。
- `attributes` は省略可能です。省略時は絞り込み条件なしとして扱います。明示する場合は空オブジェクト `{}` を推奨します。
- `group_id` は省略可能です。省略または `null` の場合は未分類として扱います。
- `invert_value` / `invert_percentage` はそれぞれ省略可能です。省略時は `false` として扱います。
- `gauge_start` / `apply_gauge_start_to_percentage` はそれぞれ省略可能です。省略時は `0` / `false` として扱います。
- `id` / `sort_order` / `created_at` はレスポンス専用です。作成・更新リクエストには含めません。

**`gauge_start` の制約**（違反時は `goal_invalid_gauge_start`）:

| `achievement_type` | 許可する値 |
|---|---|
| `overpower_value` | 0以上、小数第3位まで |
| `overpower_percent` | 0以上100以下、小数第3位まで |
| `avg_score` | 0以上1,010,000以下の整数 |
| 上記以外（件数系・`total_score`） | 0以上の整数 |

- いずれの種別も 9,999,999,999,999.999 以下です（DBカラムの上限）。
- 目標値は「すべて」「残数」「割合」で動的に決まるため、`gauge_start` が目標値未満かどうかはサーバー側で検証しません。目標値以上になった場合の扱いはクライアントに委ねます。

### `achievement_type` 一覧

| code | 意味 |
|---|---|
| `rank_count` | 指定ランク（スコア）以上の譜面数 |
| `score_count` | 指定スコア以上の譜面数 |
| `rating_count` | 指定単曲レート以上の譜面数 |
| `avg_score` | 全譜面の平均スコア |
| `hardlamp_count` | 指定ハードランプの達成数 |
| `combolamp_count` | 指定コンボランプの達成数 |
| `fullchain_count` | 指定したFULL CHAINランプ以上の達成譜面数 |
| `rainbow_count` | BASIC〜MASTERと、存在する場合はULTIMAがすべてALL JUSTICEの楽曲数 |
| `total_score` | 全譜面のスコア合計 |
| `overpower_value` | 全譜面のOverPower値合計 |
| `overpower_percent` | 全譜面に対するOverPower達成割合（%） |

### `achievement_params` 仕様

`achievement_params` オブジェクト自体は必須です。ただし、成果種別によってはオブジェクト内の一部パラメータを省略または `null` にできます。省略可能なパラメータは以下の通りです。

| `achievement_type` | 省略可能なパラメータ | 省略/null時の扱い |
|---|---|---|
| `rank_count` / `score_count` | `count` | 対象譜面数（動的上限） |
| `rating_count` | `count` | 指定単曲レートへ理論上到達可能な対象譜面数（動的上限） |
| `hardlamp_count` / `combolamp_count` / `fullchain_count` | `count` | 対象譜面数（動的上限） |
| `rainbow_count` | `count` | 対象楽曲数（動的上限） |
| `total_score` | `total` | 対象譜面数 × 1,010,000（動的上限） |
| `overpower_value` | `total` | 対象譜面の理論値OP合計（動的上限） |

上記以外のパラメータは必須です。例えば `score_count` の `score`、`rating_count` の `rating`、`avg_score` の `score`、`overpower_percent` の `total` は省略できません。

`rank_count` / `score_count` / `rating_count` / `hardlamp_count` / `combolamp_count` / `fullchain_count` / `rainbow_count` では、絶対目標値の `count` に代えて次のいずれかを指定できます。

- `remaining`: 動的上限から差し引く残数
- `percent`: 動的上限に対する目標割合（%）

`total_score` / `overpower_value` でも同様に、`total` に代えて `remaining` または `percent` を指定できます。絶対目標値、`remaining`、`percent` の非 `null` 値は相互排他です。`null` は未指定として扱うため、例えば `{"total": null, "remaining": 100}` は有効です。いずれも未指定の場合は動的上限そのものを目標値として扱います。

評価時の絶対目標値は、`remaining` の場合は「動的上限 - remaining」、`percent` の場合は「動的上限 × percent / 100」で算出します。件数系と `total_score` で割合計算結果が小数になる場合は切り上げ、`overpower_value` は小数値のまま扱います。

#### `rank_count` / `score_count`

`rank_count` と `score_count` は同じ構造・同じ判定ロジックです。`rank_count` はUIが「ランク由来の目標」として判別するために分けています。ランク境界はフロントエンドが保持し、バックエンドはスコア閾値のみを扱います。

```json
{ "score": 1000000, "count": 100 }
```

| パラメータ | 型 | 範囲 | 説明 |
|---|---|---|---|
| `score` | `integer` | 0〜1,010,000 | スコア閾値 |
| `count` | `integer \| null` | null または 1〜対象譜面数 | 目標件数。省略/null時は「対象譜面数（動的上限）」として扱います |
| `remaining` | `integer \| null` | null または 0〜対象譜面数 | 動的上限から差し引く残数 |
| `percent` | `number \| null` | null または 0〜100 | 動的上限に対する目標割合 |

#### `rating_count`

```json
{ "rating": 18.00, "count": 1 }
```

| パラメータ | 型 | 範囲 | 説明 |
|---|---|---|---|
| `rating` | `number` | 0.01以上、小数第2位まで | 単曲レート閾値。固定上限は設けません |
| `count` | `integer \| null` | null または 1〜到達可能譜面数 | 目標件数。省略/null時は到達可能譜面数そのものを目標にします |
| `remaining` | `integer \| null` | null または 0〜到達可能譜面数 | 動的上限から差し引く残数 |
| `percent` | `number \| null` | null または 0〜100 | 動的上限に対する目標割合 |

到達可能譜面数は、`attributes` に一致する通常譜面のうち、譜面定数が既知で、理論単曲レート（譜面定数 + 2.15）が `rating` 以上の譜面数です。比較は0.01単位の整数で行います。楽曲追加・削除状態・譜面定数・定数既知状態の変更に追従して動的に変化します。到達可能譜面が0件となる入力は作成・更新できません。既存目標がマスタ変更後に0件となっても、一覧取得では保存済み定義をそのまま返します。

#### `avg_score`

```json
{ "score": 1000000 }
```

| パラメータ | 型 | 範囲 | 説明 |
|---|---|---|---|
| `score` | `integer` | 0〜1,010,000 | 平均スコア目標値。平均算出時の端数は小数点以下切り捨て |

#### `hardlamp_count`

```json
{ "lamp": "BRV", "count": 100 }
```

| パラメータ | 型 | 範囲 | 説明 |
|---|---|---|---|
| `lamp` | `string` | 下表の略称（完全一致） | ハードランプ種別 |
| `count` | `integer \| null` | null または 1〜対象譜面数 | 目標件数。省略/null時は「対象譜面数（動的上限）」として扱います |
| `remaining` | `integer \| null` | null または 0〜対象譜面数 | 動的上限から差し引く残数 |
| `percent` | `number \| null` | null または 0〜100 | 動的上限に対する目標割合 |

**ハードランプ略称**:

| 略称 | マスタ名（`clear_lamp_types.name`） |
|---|---|
| `HRD` | `HARD` |
| `BRV` | `BRAVE` |
| `ABS` | `ABSOLUTE` |
| `CTS` | `CATASTROPHY` |

序列: `HRD < BRV < ABS < CTS`

#### `combolamp_count`

```json
{ "lamp": "AJ", "count": 100 }
```

| パラメータ | 型 | 範囲 | 説明 |
|---|---|---|---|
| `lamp` | `string` | 下表の略称（完全一致） | コンボランプ種別 |
| `count` | `integer \| null` | null または 1〜対象譜面数 | 目標件数。省略/null時は「対象譜面数（動的上限）」として扱います |
| `remaining` | `integer \| null` | null または 0〜対象譜面数 | 動的上限から差し引く残数 |
| `percent` | `number \| null` | null または 0〜100 | 動的上限に対する目標割合 |

**コンボランプ略称**:

| 略称 | マスタ名（`combo_lamp_types.name`） |
|---|---|
| `FC` | `FULL COMBO` |
| `AJ` | `ALL JUSTICE` |

#### `fullchain_count`

```json
{ "lamp": "GOLD", "count": 100 }
```

| パラメータ | 型 | 範囲 | 説明 |
|---|---|---|---|
| `lamp` | `string` | `GOLD`、`PLATINUM`、`RAINBOW`（完全一致） | FULL CHAIN種別 |
| `count` | `integer \| null` | null または 1〜対象譜面数 | 目標件数。省略/null時は「対象譜面数（動的上限）」として扱います |
| `remaining` | `integer \| null` | null または 0〜対象譜面数 | 動的上限から差し引く残数 |
| `percent` | `number \| null` | null または 0〜100 | 動的上限に対する目標割合 |

**FULL CHAIN略称**:

| 略称 | マスタ名（`full_chain_types.name`） |
|---|---|
| `GOLD` | `FULL CHAIN GOLD` |
| `PLATINUM` | `FULL CHAIN PLATINUM` |
| `RAINBOW` | `FULL CHAIN RAINBOW` |

達成数は指定したランプ以上を数えます。GOLDは金・プラチナ・虹、PLATINUMはプラチナ・虹、RAINBOWは虹が対象です。

#### `rainbow_count`

```json
{ "count": 100 }
```

BASIC・ADVANCED・EXPERT・MASTERがすべて存在する通常楽曲を対象にします。ULTIMAが存在する楽曲ではULTIMAも判定対象に加え、必要な全譜面のコンボランプが`ALL JUSTICE`なら達成楽曲として数えます。未プレイ譜面は未達成として扱います。

| パラメータ | 型 | 範囲 | 説明 |
|---|---|---|---|
| `count` | `integer \| null` | null または 1〜対象楽曲数 | 目標楽曲数。省略/null時は「対象楽曲数（動的上限）」として扱います |
| `remaining` | `integer \| null` | null または 0〜対象楽曲数 | 動的上限から差し引く残り楽曲数 |
| `percent` | `number \| null` | null または 0〜100 | 動的上限に対する目標割合 |

`attributes`は`genre`、`ver`、`name_folder`のみ指定できます。`diff`、`const`、`const_filter_mode`、`chart_target`は指定できません。削除済み楽曲とBASIC〜MASTERのいずれかが存在しない楽曲は、対象楽曲数から除外します。固定`count`で保存済みの目標は、後から対象楽曲数が減少しても自動補正しません。

#### `total_score`

```json
{ "total": 100000000 }
```

| パラメータ | 型 | 範囲 | 説明 |
|---|---|---|---|
| `total` | `integer \| null` | null または 0〜対象譜面数 × 1,010,000 | スコア合計目標値。省略/null時は「対象譜面数 × 1,010,000（動的上限）」として扱います |
| `remaining` | `integer \| null` | null または 0〜対象譜面数 × 1,010,000 | 動的上限から差し引く残りスコア |
| `percent` | `number \| null` | null または 0〜100 | 動的上限に対する目標割合 |

#### `overpower_value`

```json
{ "total": 1000000.000 }
```

| パラメータ | 型 | 範囲 | 説明 |
|---|---|---|---|
| `total` | `number \| null` | null または 0〜対象譜面の理論値OP合計（小数点以下3桁まで） | OverPower合計目標値。省略/null時は「対象譜面の理論値OP合計（動的上限）」として扱います |
| `remaining` | `number \| null` | null または 0〜対象譜面の理論値OP合計（小数点以下3桁まで） | 動的上限から差し引く残りOverPower値 |
| `percent` | `number \| null` | null または 0〜100（小数点以下3桁まで） | 動的上限に対する目標割合 |

理論値OP合計はリクエスト時にマスタデータから算出されます。

#### `overpower_percent`

```json
{ "total": 76.500 }
```

| パラメータ | 型 | 範囲 | 説明 |
|---|---|---|---|
| `total` | `number` | 0〜100（小数点以下3桁まで） | OverPower達成割合の目標値（%） |

### `attributes` 仕様

対象譜面の絞り込み条件です。省略したフィールドは条件なし（全譜面対象）とみなします。空オブジェクト `{}` は全譜面が対象です。

**許可キーは `diff` / `chart_target` / `const` / `const_filter_mode` / `genre` / `ver` / `name_folder` のみ**です。未知キーは `goal_invalid_attributes` エラーになります。

```json
{
  "chart_target": "OP_TARGET",
  "const": { "min": 14.0, "max": 14.4 },
  "const_filter_mode": "level",
  "genre": [1, 2],
  "ver": [20, 21],
  "name_folder": ["A", "KA"]
}
```

| フィールド | 型 | 必須 | 説明 |
|---|---|---|---|
| `diff` | `integer \| integer[]` | 任意 | 難易度ID（`difficulties.id` と同値、1〜5）。単一値または配列で指定可能。省略時は全難易度対象 |
| `chart_target` | `"OP_TARGET"` | 任意 | 曲ごとの理論OVER POWER対象譜面のみを対象にする。`diff` との同時指定は不可 |
| `const` | `object` | 任意 | 譜面定数レンジ。`min`/`max` を `float64`（小数1桁）で指定。`min <= max` 必須。範囲: `1.0 ≤ min, max ≤ 16.0`。省略時は定数条件なし |
| `const_filter_mode` | `"level" \| "number"` | 任意 | `const` の入力方法。`level` はレベル指定、`number` は譜面定数指定。クライアントが再編集時に入力方法を復元するための値で、対象譜面の絞り込み・進捗計算には使わず、常に `const` の `min`/`max` を使います。省略時は `number` として扱い、APIは補完しません。`rainbow_count` では指定不可 |
| `genre` | `integer \| integer[]` | 任意 | ジャンルマスタID。単一値または配列で指定可能。省略時は全ジャンル対象 |
| `ver` | `integer \| integer[]` | 任意 | バージョンマスタID。単一値または配列で指定可能。省略時は全バージョン対象 |
| `name_folder` | `string \| string[]` | 任意 | 楽曲名順フォルダのコード（マスタデータの `name_folders[].code`）。単一値または配列で指定可能。省略時は全楽曲名順対象 |

**難易度IDの対応**:

| 値 | 難易度 |
|---|---|
| 1 | `BASIC` |
| 2 | `ADVANCED` |
| 3 | `EXPERT` |
| 4 | `MASTER` |
| 5 | `ULTIMA` |

**マスタデータとの整合性**:
- `genre` / `ver` は起動時プリロード済みのマスタIDのみ許可。存在しないIDは `goal_invalid_attributes` エラー。
- `genre` / `ver` のIDは存在確認（一致判定）のみに使用し、IDの数値による順序比較・レンジ判定は行いません。
- `name_folder` は楽曲名順フォルダマスタに存在するコードのみ許可（完全一致）。存在しないコードや数値は `goal_invalid_attributes` エラー。
- `diff` は 1〜5 の範囲のみ許可。範囲外は `goal_invalid_attributes` エラー。
- `chart_target` は `"OP_TARGET"` のみ許可。`diff` と同時指定した場合は `goal_invalid_attributes` エラー。
- `const_filter_mode` は `"level"` / `"number"` の文字列のみ許可。それ以外の値や `null`・数値などの型は `goal_invalid_attributes` エラー。`const` の範囲がレベル境界と一致するかは検証しません。

**配列入力の正規化**:
- `diff` / `genre` / `ver` は単一値（例: `"diff": 4`）と配列（例: `"diff": [3, 4]`）の両方を受け付けます。
- 配列は重複除去 + 昇順ソートで正規化されます。
- 要素数1の配列は単一値に正規化されます（例: `"diff": [4]` → `"diff": 4`）。
- `name_folder` は単一値（例: `"name_folder": "A"`）と配列（例: `"name_folder": ["A", "KA"]`）の両方を受け付け、配列は重複除去 + マスタの `sort_order` 昇順で正規化されます。要素数1の配列は単一値に正規化されます。
- 配列の実質上限は、対応するマスタデータの全件数です。
- レスポンスの `attributes` は正規化後の形式で返却されます（要素1ならスカラー、複数なら配列）。

### バリデーション方針

#### 境界（Handler/DTO）での検査

- リクエストボディは厳密にデコード（`BindStrictJSON`）されるため、`group_id` / `title` / `achievement_type` / `achievement_params` / `attributes` / `invert_value` / `invert_percentage` / `gauge_start` / `apply_gauge_start_to_percentage` 以外の未知キーを含むと `bad_request` になります。

#### Usecase層での業務ルール検査

1. **`title`**: trim後に空文字・30文字超・制御文字を含む場合はエラー
2. **`achievement_type`**: マスタキャッシュで検証。完全一致のみ許可（例: `score_count` は可、`Score_Count` は不可）
3. **`attributes`**: 許可キーのみ。各値をマスタ検証。`diff` / `genre` / `ver` は `integer | integer[]` を受け付け、配列は重複除去+昇順ソートで正規化（要素1はスカラー化）。`name_folder` は `string | string[]` を受け付け、重複除去+`sort_order` 昇順で正規化（要素1はスカラー化）。`chart_target` は `"OP_TARGET"` のみ許可し、`diff` とは排他。`const_filter_mode` は `"level"` / `"number"` のみ許可。`const` は小数1桁に丸め、`min <= max`、有効範囲 `[1.0, 16.0]`
4. **`achievement_params`**: `achievement_type` に対応する構造体へデコードし、パラメータ値を検証
5. **`gauge_start`**: `achievement_type` ごとの範囲と小数桁数を検証。`0` の場合と `avg_score` の場合は `apply_gauge_start_to_percentage` を `false` に正規化
6. **動的上限チェック**: `attributes` で絞り込まれた対象譜面数をもとに以下を検証
   - `rank_count` / `score_count` / `hardlamp_count` / `combolamp_count` / `fullchain_count` の `count` ≤ 対象譜面数
   - `rating_count` の到達可能譜面数が1件以上で、`count` / `remaining` ≤ 到達可能譜面数
   - `rainbow_count.count` ≤ 対象楽曲数
   - 譜面件数系成果種別の `remaining` ≤ 対象譜面数
   - `rainbow_count.remaining` ≤ 対象楽曲数
   - `total_score.total` ≤ 対象譜面数 × 1,010,000
   - `total_score.remaining` ≤ 対象譜面数 × 1,010,000
   - `overpower_value.total` ≤ 対象譜面の理論値OverPower合計
   - `overpower_value.remaining` ≤ 対象譜面の理論値OverPower合計
   - `percent` は 0〜100 の固定範囲
   - `overpower_percent.total` は 0〜100 の固定上限

#### 300件上限の担保

作成トランザクション内で `SELECT id FROM users WHERE id = ? FOR UPDATE` によりユーザー行をロックした後、`SELECT COUNT(*)` で件数を確認します。作成・削除・並び替えは同じユーザー行ロックを使用するため、件数と表示順を変更する同一ユーザーのリクエストは直列化されます。

### GET `/internal/me/goals`

自分が作成した目標を全件返します。グループは `goal_groups.sort_order` 昇順、未分類は末尾、その中でGoalの `sort_order` 昇順です。同順位が存在する不整合時のみ `id` 昇順を使用します。

**レスポンス**: 200 OK

```json
{
  "goals": [
    {
      "id": 1,
      "group_id": 3,
      "title": "マスター14+ 100枚",
      "achievement_type": "score_count",
      "achievement_params": { "score": 1007500, "count": 100 },
      "attributes": { "diff": 4, "const": { "min": 14.0, "max": 14.9 } },
      "invert_value": false,
      "invert_percentage": true,
      "gauge_start": 0,
      "apply_gauge_start_to_percentage": false,
      "sort_order": 1,
      "created_at": "2026-01-01T09:00:00+09:00"
    }
  ]
}
```

### POST `/internal/me/goals`

目標を新規作成します。300件上限を超える場合は `goal_limit_exceeded` エラーを返します。

新しい目標は指定グループ（未指定時は未分類）の末尾へ追加され、レスポンスにはサーバーが採番した `sort_order` が含まれます。

**リクエストボディ**: Goal オブジェクト（`id` / `sort_order` / `created_at` 除く）

```json
{
  "group_id": 3,
  "title": "マスター14+ 100枚",
  "achievement_type": "score_count",
  "achievement_params": { "score": 1007500, "count": 100 },
  "attributes": { "diff": 4, "const": { "min": 14.0, "max": 14.9 } },
  "invert_value": false,
  "invert_percentage": true,
  "gauge_start": 0,
  "apply_gauge_start_to_percentage": false
}
```

**レスポンス**: 201 Created（作成された Goal オブジェクト）

### PUT `/internal/me/goals/:id`

指定IDの目標を完全上書き更新します。他ユーザーの目標を指定した場合は `goal_not_found` を返します。`group_id` を変更した場合、移動元の順番を詰めて移動先の末尾へ追加します。

**リクエストボディ**: Goal オブジェクト（`id` / `sort_order` / `created_at` 除く）

**レスポンス**: 200 OK（更新後の Goal オブジェクト）

### PUT `/internal/me/goals/order`

指定グループ内の目標を並び替えます。そのグループに現在所属するすべての目標IDを、希望する表示順で1回ずつ指定します。`group_id: null` または省略時は未分類を対象にします。

```json
{
  "group_id": 3,
  "goal_ids": [12, 5, 9]
}
```

`goal_ids` に重複、欠落、存在しないID、または他ユーザー所有のIDが含まれる場合は `goal_invalid_order` を返し、並び順は変更しません。処理はユーザー行ロックを取得した単一トランザクションで実行されます。

`goal_ids` の欠落または `null` はリクエスト形式不正として `bad_request` を返します。

**レスポンス**: 204 No Content

### DELETE `/internal/me/goals/:id`

指定IDの目標を削除します。他ユーザーの目標を指定した場合は `goal_not_found` を返します。削除後、同じグループに残った目標の `sort_order` は1からの連番へ詰め直されます。

**レスポンス**: 204 No Content

### GoalGroup API

- `GET /internal/me/goal-groups`: 空グループを含む全グループを `sort_order` 順で返します。
- `POST /internal/me/goal-groups`: `{"name":"攻略中"}` で末尾に作成します。
- `PUT /internal/me/goal-groups/:id`: 同じ形式で名前を完全上書き更新します。
- `PUT /internal/me/goal-groups/order`: `{"group_ids":[3,1,2]}` のように所有する全グループIDを1回ずつ指定します。
- `DELETE /internal/me/goal-groups/:id`: 所属目標を現在の未分類末尾へ順序を保って移動し、グループを削除します。

作成・更新・削除・並び替えはユーザー行ロック下の単一トランザクションで実行します。

### Goal API エラーコード

| エラーコード | HTTP | 説明 |
|---|---|---|
| `goal_not_found` | 404 | 指定した goal が存在しない（他ユーザーの goal も含む） |
| `goal_limit_exceeded` | 400 | 300件上限を超えて作成しようとした |
| `goal_invalid_title` | 400 | `title` が trim 後に空文字、30文字超、または制御文字を含む |
| `goal_invalid_achievement_type` | 400 | `achievement_type` が不正（マスタに存在しない・大文字小文字不一致） |
| `goal_invalid_achievement_params` | 400 | `achievement_params` の形式不正・範囲不正・動的上限超過・`achievement_type` との組み合わせ不一致 |
| `goal_invalid_attributes` | 400 | `attributes` の形式不正・マスタ不整合・未許可キー・`const` 範囲外・`diff` 範囲外 |
| `goal_invalid_gauge_start` | 400 | `gauge_start` が `achievement_type` ごとの範囲外、または許可されない小数桁数 |
| `goal_invalid_order` | 400 | `goal_ids` が指定グループ（`group_id` の省略・`null` は未分類）に現在所属する目標IDの集合と一致しない、または重複している |
| `invalid_goal_input` | 400 | goal 入力全般の不正（JSONデコード失敗など） |
| `goal_group_not_found` | 404 | グループが存在しない、または他ユーザー所有 |
| `goal_group_limit_exceeded` | 400 | 20件上限を超えてグループを作成しようとした |
| `goal_group_invalid_name` | 400 | グループ名が空、30文字超、または制御文字を含む |
| `goal_group_conflict` | 409 | 同一ユーザー内でグループ名が重複している |
| `goal_group_invalid_order` | 400 | `group_ids` が現在所有するグループIDの集合と一致しない、または重複している |

---

## `/internal/me/record-filters` グループ

認証済みユーザーが保存したレコードフィルタをサーバーに保存します。通常レコードと WORLD'S END は `filter_type` で区別します。

サーバーは `filter` の内部フィールドを解釈しません。`filter` が JSON オブジェクトであること、`schema_version` が正の整数であること、圧縮前の保存ペイロードが 8KB 以下であることのみ検証し、gzip 圧縮して保存します。

### RecordFilter オブジェクト

```json
{
  "id": "11111111-1111-1111-1111-111111111111",
  "name": "高難度FC狙い",
  "filter_type": "standard",
  "schema_version": 3,
  "filter": {
    "title": "",
    "difficulties": ["MASTER", "ULTIMA"]
  },
  "created_at": "2026-06-15T12:00:00Z",
  "updated_at": "2026-06-15T12:00:00Z"
}
```

| フィールド | 型 | 説明 |
|---|---|---|
| `id` | string | サーバー生成 UUID |
| `name` | string | 保存名。trim 後 1〜30文字、制御文字不可 |
| `filter_type` | `"standard"` \| `"worldsend"` | 通常レコードまたは WORLD'S END の区別 |
| `schema_version` | number | フロント側フィルタスキーマのバージョン。正の整数 |
| `filter` | object | フロント側のフィルタ状態 JSON。サーバーでは中身を解釈しない |
| `created_at` | string | 作成日時（ISO 8601） |
| `updated_at` | string | 更新日時（ISO 8601） |

### GET `/internal/me/record-filters`

保存済みレコードフィルタ一覧を返します。`filter_type` クエリで種別を絞り込めます。省略時は全件を返します。ソート順は `updated_at` 降順です。

**クエリパラメータ**

| パラメータ | 型 | 必須 | 説明 |
|---|---|---|---|
| `filter_type` | `"standard"` \| `"worldsend"` | いいえ | 取得対象のフィルタ種別 |

**レスポンス**: 200 OK

```json
{
  "filters": [
    {
      "id": "11111111-1111-1111-1111-111111111111",
      "name": "高難度FC狙い",
      "filter_type": "standard",
      "schema_version": 3,
      "filter": {
        "title": "",
        "difficulties": ["MASTER", "ULTIMA"]
      },
      "created_at": "2026-06-15T12:00:00Z",
      "updated_at": "2026-06-15T12:00:00Z"
    }
  ]
}
```

### POST `/internal/me/record-filters`

レコードフィルタを新規保存します。1ユーザーあたり最大100件です。同じユーザーから同時に作成しても上限を超えません。

**リクエストボディ**

```json
{
  "name": "高難度FC狙い",
  "filter_type": "standard",
  "schema_version": 3,
  "filter": {
    "title": "",
    "difficulties": ["MASTER", "ULTIMA"]
  }
}
```

**レスポンス**: 201 Created（作成された RecordFilter オブジェクト）

### PUT `/internal/me/record-filters/:id`

指定IDの保存済みレコードフィルタを完全上書き更新します。他ユーザーのフィルタを指定した場合は `record_filter_not_found` を返します。更新中に同じフィルタが削除された場合も `record_filter_not_found` を返し、削除済みのフィルタを作り直しません。

**リクエストボディ**: POST と同じ

**レスポンス**: 200 OK（更新後の RecordFilter オブジェクト）

### DELETE `/internal/me/record-filters/:id`

指定IDの保存済みレコードフィルタを削除します。他ユーザーのフィルタを指定した場合は `record_filter_not_found` を返します。

**レスポンス**: 204 No Content

### RecordFilter API エラーコード

| エラーコード | HTTP | 説明 |
|---|---|---|
| `record_filter_not_found` | 404 | 指定したフィルタが存在しない（他ユーザーのフィルタも含む） |
| `record_filter_limit_exceeded` | 400 | 100件上限を超えて作成しようとした |
| `invalid_record_filter_input` | 400 | `name` / `filter_type` / `schema_version` / `filter` / サイズ制限のいずれかが不正 |
| `invalid_record_filter_id` | 400 | `:id` が UUID 形式ではない |

---

## `/internal/users` グループ

### GET `/internal/users/`
- **認証**: Firebase Bearer 必須（ADMIN権限必須）
- **説明**: ADMIN専用のエンドポイントです。プライベートアカウント、プレイヤー未紐付けアカウントを含む全ユーザーの一覧を取得します。
- **クエリパラメータ**:
    - `page` (任意): ページ番号 (デフォルト: 1)。正の整数として解釈でき、かつ `(page - 1) * 100` が符号付き64bit整数の最大値を超える場合は 422 Unprocessable Entity (`validation_failed`)。桁数が大きすぎて整数型に収まらない正整数も同様です。未指定・数値形式でない値・0以下は1に補正します。
    - `name` (任意): ユーザー名またはプレイヤー名の前方一致検索
    - `is_suspicious` (任意): 不審アカウントなら `true`、それ以外なら `false`
    - `is_private` (任意): 非公開アカウントなら `true`、公開アカウントなら `false`
    - `account_type` (任意): アカウント種別（`PLAYER` / `EDITOR` / `ADMIN` / `EXTDEV`）
    - 指定された検索条件をすべて満たすユーザーに絞ってからページ分割します。クエリ文字列の形式が不正な場合や、`is_suspicious`、`is_private`、`account_type` に不正な値（空文字列を含む）を指定した場合は 422 Unprocessable Entity (`validation_failed`) を返します。
- **レスポンス**: `AdminUserListResponse` の配列を返します。

#### レスポンス例

```json
[
  {
    "username": "user1",
    "account_type": "ADMIN",
    "created_at": "2025-11-27T12:00:00+09:00",
    "updated_at": "2025-11-28T22:23:32+09:00",
    "player_name": "player1",
    "rating": 17.25,
    "overpower_value": 9500.00,
    "is_suspicious": false,
    "is_private": false
  },
  {
    "username": "user2",
    "account_type": "PLAYER",
    "created_at": "2025-11-20T09:30:00+09:00",
    "updated_at": "2025-11-21T08:15:00+09:00",
    "player_name": null,
    "rating": null,
    "overpower_value": null,
    "is_suspicious": true,
    "is_private": true
  }
]
```

#### AdminUserListResponse スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `username` | string | ユーザー名 |
| `account_type` | string | アカウント種別（`PLAYER` / `EDITOR` / `ADMIN` / `EXTDEV`） |
| `created_at` | string | ユーザー作成日時 (ISO8601) |
| `updated_at` | string | ユーザー更新日時 (ISO8601) |
| `player_name` | string \| null | プレイヤー名（未連携の場合は `null`） |
| `rating` | number \| null | 保存済みスコアから算出したレーティング（未連携または未計算の場合は `null`） |
| `overpower_value` | number \| null | オーバーパワー値（未連携の場合は null） |
| `is_suspicious` | boolean | 不審アカウントフラグ |
| `is_private` | boolean | プライベートアカウントかどうか |

---

### GET `/internal/users/:username`
- **クラスエンブレム**: `player.class_emblem` / `player.class_emblem_base` はマスタ名（`"1"`〜`"5"`、`"inf"`）を文字列で返します。未設定または解決できない場合は `null` です。内部APIの `PlayerDTO` に数値IDの2項目は含まれません。プロフィールのみの取得と各 `view` でも同じ形式です。
- **ポゼッション**: `player.possession` はポゼッション名（`"normal"` / `"silver"` / `"gold"` / `"platina"` / `"rainbow"` / `"kiwami"`）を文字列で返します。DBの数値IDである `possession_id` は返しません。
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしは1分60回/IP
- **パスパラメータ**: `username` - 対象ユーザーのユーザー名
- **クエリパラメータ**:
    - `view` (任意): `rating` を指定すると、`records` は `updated_at`/`best`/`best_candidate`/`new`/`new_candidate` のみを返します（`standard`/`worldsend`/`course` は返しません）。`record` を指定すると、`records` は `updated_at`/`standard`/`worldsend`/`course` のみを返します。省略時は全レコードを返します。それ以外の値は 422 Unprocessable Entity (`validation_failed`) を返します。
- **レスポンス**: ユーザープロファイルとプレイヤーレコードを一括で返します。`view=rating` 以外では、`records.standard` と `records.worldsend` に未プレイ譜面を、`records.course` に未プレイコースを常に補完します。未プレイ補完データは `is_played=false` となり、`updated_at` / `clear_lamp` は `null` になります。非公開設定のユーザーは本人または承認済みフレンド以外 404 を返します。プレイヤー未連携の場合は `200 OK` で `player` と `records` が `null` になります。
  - `player.overpower_value` は保存済みの楽曲OP合計です。
  - `player.overpower_percent` はレスポンス時点の通常楽曲マスタとプレイヤーの未解禁設定から随時計算されます。曲追加、削除状態変更、譜面定数変更により、プレイヤーデータ再登録なしで割合のみ変動する場合があります。
  - `player.official_overpower` と `player.official_overpower_percent` はCHUNITHM-NETから取得した公式OP・公式OP%です。公式OP%の記録開始前は `null` になります。

#### レスポンス例

```json
{
  "username": "sample_user",
  "player": {
    "name": "プレイヤー名",
    "level": 217,
    "rating": 17.29,
    "class_emblem": "inf",
    "class_emblem_base": "4",
    "possession": "rainbow",
    "last_played_at": "2025-11-02T16:42:00+09:00",
    "overpower_value": 96123.91,
    "overpower_percent": 76.27,
    "official_overpower": 96120.12,
    "official_overpower_percent": 76.26,
    "honors": [
      { "slot": 1, "name": "称号名（上段）", "type_name": "gold", "image_url": "https://..." },
      { "slot": 2, "name": "称号名（中段）", "type_name": "platina", "image_url": "https://..." },
      { "slot": 3, "name": "称号名（下段）", "type_name": "rainbow", "image_url": "" }
    ],
    "created_at": "2025-11-27T12:00:00+09:00",
    "updated_at": "2025-11-27T12:00:00+09:00"
  },
  "records": {
    "updated_at": "2025-11-28T22:23:32+09:00",
    "best": [...],
    "best_candidate": [...],
    "new": [...],
    "new_candidate": [...],
    "standard": [
      {
        "is_played": true,
        "is_op_target": true,
        "updated_at": "2025-11-28T22:23:32+09:00",
        "difficulty": "MASTER",
        "id": "d3b6f3dd66b06bf4",
        "title": "New York Back Raise",
        "artist": "saaa + kei_iwata + stuv + わかどり",
        "const": 14.3,
        "is_const_unknown": false,
        "score": 1009975,
        "rating": 16.45,
        "overpower": 86.21,
        "overpower_percent": 99.6647,
        "img": "9f060e856cb7ad10",
        "clear_lamp": "ABSOLUTE",
        "combo_lamp": "ALL JUSTICE",
        "full_chain": null,
        "slot": null
      }
    ],
    "worldsend": [],
    "course": []
  },
  "updated_at": "2025-11-28T22:23:32+09:00"
}
```

#### UserProfileWithRecordsDTO スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `username` | string | ユーザー名 |
| `player` | PlayerDTO \| null | プレイヤー情報。未連携の場合は `null` |
| `records` | UserRecordResponseDTO \| null | スロット別レコード。未連携の場合は `null` |
| `updated_at` | string \| null | プレイヤーデータの最終更新日時 (ISO8601)。未連携の場合は `null` |

#### プレイヤー未連携時のレスポンス例

```json
{
  "username": "sample_user",
  "player": null,
  "records": null,
  "updated_at": null
}
```

---

### GET `/internal/users/:username/comment`
- **フィーチャーフラグ**: `profile_comment` が有効な環境だけルートを登録します。無効なときは未登録パスと同じ 404 (`not_found`) です。現在の定義では `develop` と `staging` が有効、`production` が無効です
- **認証**: Firebase Bearer 任意
- **パスパラメータ**: `username` - 対象ユーザーのユーザー名
- **ミドルウェア・レート制限**: `GET /internal/users/:username/profile` と同じ（任意認証・匿名レート制限）
- **レスポンス**: 200 OK

```json
{
  "comment": "よろしくお願いします"
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `comment` | string \| null | 保存済みのコメント。未設定は `null` |

公開ユーザーは誰でも閲覧できます。非公開ユーザーは本人または相互フレンドのみ閲覧でき、許可されていない相手には存在しない場合と同じ404を返します。プレイヤー未連携でも閲覧できます。

コメントは独立したリソースです。既存の `/internal/me` や `/internal/users/:username`、`/profile` などのレスポンスには追加しません。コメント変更では既存の `/updated-at` は更新されないため、コメントはこのエンドポイントから別途取得してください。外部APIの対象には含めません。

- **主なエラー**:
  - 400 Bad Request (`username_empty` / `username_too_short` / `username_too_long` / `username_invalid_char`): ユーザー名の形式不正
  - 401 Unauthorized (`invalid_token`): 指定された認証情報が不正
  - 404 Not Found (`user_not_found`): 存在しないユーザー、または閲覧できない非公開ユーザー
  - 429 Too Many Requests (`too_many_requests`): レート制限超過
  - 500 Internal Server Error (`internal_error`): 取得失敗

### GET `/internal/me/rating-rank/neighbors`

- **認証**は Firebase Bearer 必須です。認証した本人が基準です。
- **レスポンス**の `self` に本人の行、`above` と `below` に前後の行の配列を返します。行の例は `{"rank":1234,"calculated_rating":"16.4216","best_average":"16.5000","new_average":"16.3040","username":"example","player_name":"EXAMPLE"}` です。計算レートと枠平均は小数点以下4桁の文字列です。保存済みの枠平均がない場合、その項目は `null` です。
- `above` と `below` は計算レートの降順で、本人の前後それぞれ最大5人を返します。同レートは同順位で、表示順は固定です。不審フラグ付きのプレイヤーは集計と前後一覧から除外します。本人のリクエストでは、除外後の集計に基づく参考順位と前後一覧を返します。
- 閲覧権限のないプレイヤーと下側の補完行は、同じ形式で順位、計算レート、ベスト枠平均、新曲枠平均を返します。ユーザー名とプレイヤー名は省略します。`below` は補完を含めて常に5行です。
- 本人がプレイヤー未連携またはレート未計算の場合は `{"self":null,"above":[],"below":[]}` を返します。

### GET `/internal/me/overpower-rank/neighbors`

- **認証**は Firebase Bearer 必須です。認証した本人が基準です。
- **レスポンス**の `self` に本人の行、`above` と `below` に前後の行の配列を返します。行の例は `{"rank":1234,"calculated_overpower":"98765.123","username":"example","player_name":"EXAMPLE"}` です。計算 OVER POWER は小数点以下3桁の文字列です。
- `above` と `below` は保存済みの計算 OVER POWER の降順で、本人の前後それぞれ最大5人を返します。同値は同順位で、表示順は固定です。不審フラグ付きのプレイヤーは集計と前後一覧から除外します。本人のリクエストでは、除外後の集計に基づく参考順位と前後一覧を返します。
- 閲覧権限のないプレイヤーと下側の補完行は、同じ形式で順位と計算 OVER POWER を返します。ユーザー名とプレイヤー名は省略します。`below` は補完を含めて常に5行です。
- 本人がプレイヤー未連携または計算 OVER POWER が未保存の場合は `{"self":null,"above":[],"below":[]}` を返します。

### GET `/internal/users/:username/profile/rating-rank`

- **認証**: Firebase Bearer (任意)。非公開ユーザーの順位は本人または承認済みフレンドだけが取得できます。それ以外の閲覧者と、対象ユーザーが存在しない場合には 404 を返します。
- **パスパラメータ**: `username` - 対象ユーザーのユーザー名
- **レスポンス**: `{"rating_rank": 123, "overpower_rank": 456, "total_users": 8060}`。各順位は、対象ユーザーより対応する保存値が高いプレイヤー数に 1 を加えた値です。公開・非公開を問わず、指標が保存されているプレイヤーを集計し、不審フラグ付きのプレイヤーは除外します。不審フラグ付きの本人には除外後の集計に基づく参考順位を返し、第三者には両順位を `null` で返します。同値は同順位です。対象がプレイヤー未連携、または対象指標が未計算の場合、その順位は `null` です。`total_users` はプレイヤー未連携も含む全ユーザー数です。feature-flag `rank_total_users` が無効な環境（production）、対象がプレイヤー未連携の場合、不審フラグ付きの対象を第三者が閲覧した場合は省略します。

### GET `/internal/users/:username/profile`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしで1分間60回/IP
- **パスパラメータ**: `username` - 対象ユーザーのユーザー名
- **レスポンス**: ユーザー名とプレイヤー情報のみを返します。非公開設定のユーザーは本人または承認済みフレンド以外 404 を返します。プレイヤー未連携の場合は `200 OK` で `player` が `null` になります。

#### レスポンス例

```json
{
  "username": "sample_user",
  "player": {
    "name": "プレイヤー名",
    "level": 50,
    "rating": 16.5,
    "class_emblem": "3",
    "class_emblem_base": "1",
    "possession": "rainbow",
    "last_played_at": "2024-12-01T15:30:00Z",
    "overpower_value": 1234.56,
    "overpower_percent": 98.76,
    "official_overpower": 1230.12,
    "official_overpower_percent": 98.72,
    "honors": [
      {
        "slot": 1,
        "name": "称号名",
        "type_name": "gold",
        "image_url": "https://example.com/honor.png"
      }
    ],
    "created_at": "2024-01-01T00:00:00Z",
    "updated_at": "2024-12-20T10:00:00Z"
  }
}
```

#### UserProfileDTO スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `username` | string | ユーザー名 |
| `player` | object \| null | プレイヤー情報。スキーマは `PlayerDTO` と同一。未連携の場合は `null` |

#### プレイヤー未連携時のレスポンス例

```json
{
  "username": "sample_user",
  "player": null
}
```

### GET `/internal/users/:username/updated-at`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしで1分間60回/IP
- **パスパラメータ**: `username` - 対象ユーザーのユーザー名
- **レスポンス**: `profile.updated_at` と `rating/record` 系の元になるレコード最終更新日時のうち新しい方と、上位%表示に使っている公開中の統計変更世代 `stats_revision` を返します。非公開設定のユーザーは本人または承認済みフレンド以外 404 を返します。プレイヤー未連携の場合は `200 OK` で `updated_at` が `null` になります。

#### レスポンス例

```json
{
  "updated_at": "2026-04-18T12:34:56Z",
  "stats_revision": 42
}
```

#### プレイヤー未連携時のレスポンス例

```json
{
  "updated_at": null,
  "stats_revision": 42
}
```

#### UserUpdatedAtDTO スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `updated_at` | string \| null | `players.updated_at` と `player_records` / `player_worldsend_records` の `updated_at` の最大値 (ISO8601)。プレイヤー未連携の場合は `null` |
| `stats_revision` | integer | 公開中の上位%統計スナップショットの変更世代。譜面統計バッチの再集計ごとに変わり、未集計・未取得時は `0`。フロントエンドのレコードキャッシュ更新判定に使用する |

### GET `/internal/users/:username/rating`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしで1分間60回/IP
- **パスパラメータ**: `username` - 対象ユーザーのユーザー名
- **レスポンス**: レーティング枠のみを返します。非公開設定のユーザーは本人または承認済みフレンド以外 404 を返します。プレイヤー未連携の場合は各配列が空、`meta.updated_at` が `null` になります。

#### レスポンス例

```json
{
  "rating": 17.1234,
  "best_average": 17.2345,
  "new_average": 16.9567,
  "best": [
    {
      "updated_at": "2024-12-20T10:00:00Z",
      "difficulty": "MASTER",
      "id": "0000000000000001",
      "title": "楽曲名",
      "artist": "アーティスト名",
      "const": 14.5,
      "is_const_unknown": false,
      "score": 1009500,
      "justice_count": null,
      "rating": 17.14,
      "overpower": 5.67,
      "overpower_percent": 98.2857,
      "img": "https://example.com/jacket.png",
      "clear_lamp": "CLEAR",
      "combo_lamp": "FULL COMBO",
      "full_chain": null,
      "slot": "best"
    }
  ],
  "best_candidate": [],
  "new": [],
  "new_candidate": [],
  "meta": {
    "updated_at": "2024-12-20T10:00:00Z"
  }
}
```

#### UserRatingDTO スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `rating` | number \| null | BEST枠とNEW枠から計算したプレイヤーRATING（小数点以下4桁） |
| `best_average` | number \| null | BEST枠の平均RATING（小数点以下4桁） |
| `new_average` | number \| null | NEW枠の平均RATING（小数点以下4桁） |
| `best` | PlayerRecordDTO[] | ベスト枠レコード |
| `best_candidate` | PlayerRecordDTO[] | ベスト候補枠レコード |
| `new` | PlayerRecordDTO[] | 新曲枠レコード |
| `new_candidate` | PlayerRecordDTO[] | 新曲候補枠レコード |
| `meta` | UserRatingMetaDTO | メタ情報 |

#### UserRatingMetaDTO スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `updated_at` | string \| null | レーティング枠レコードの最終更新日時 (ISO8601)。対象レコードが存在しない場合は `player.updated_at`、プレイヤー未連携の場合は `null` |

#### プレイヤー未連携時のレスポンス例

```json
{
  "rating": null,
  "best_average": null,
  "new_average": null,
  "best": [],
  "best_candidate": [],
  "new": [],
  "new_candidate": [],
  "meta": {
    "updated_at": null
  }
}
```

### GET `/internal/users/:username/rating-op-history`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしで1分間60回/IP
- **概要**: CHUNITHM-NETから取得した公式RATING・公式OVER POWER・公式OP%の履歴を、現在値を先頭に新しい順で返します。計算RATING・計算OVER POWER・計算OP%は含みません。非公開設定のユーザーは本人または承認済みフレンド以外 404 を返します。
- **制限**: 履歴はプレイヤーごとに最大500件で、レスポンス先頭の現行値を含めると最大501件です。
- **パスパラメータ**: `username` - 対象ユーザーのユーザー名
- **レスポンス**: 200 OK

```json
{
  "entries": [
    {
      "rating": 17.25,
      "overpower": 12345.67,
      "overpower_percent": 98.76,
      "data_collected_at": "2026-08-08T12:00:00Z"
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `entries` | array | 公式指標のスナップショット配列（現在値を先頭に新しい順） |
| `entries[].rating` | number | 公式RATING |
| `entries[].overpower` | number | 公式OVER POWER |
| `entries[].overpower_percent` | number \| null | 公式OP%。記録開始前の履歴は `null` |
| `entries[].data_collected_at` | string | CHUNITHM-NETからのデータ取得完了日時（ISO8601） |

- **主なエラー**:
  - 404 Not Found (`player_metric_history_not_found`): プレイヤー未連携などにより履歴が存在しない
  - 404 Not Found (`user_not_found`): ユーザーが存在しない、または非公開設定で閲覧できない

### GET `/internal/users/:username/record`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしで1分間60回/IP
- **概要**: 指定されたユーザーのレコード枠のみを取得します。非公開設定のユーザーは本人または承認済みフレンド以外 404 を返します。プレイヤー未連携の場合は `200 OK` で `standard` / `worldsend` が空配列、`meta.updated_at` が `null` になります。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `username` | string | ユーザー名 |

- **レスポンス**: `standard` と `worldsend` に未プレイ譜面を、`course` に未プレイコースを常に補完した `UserRecordDTO` を返します。未プレイ補完データは `is_played=false` となり、`updated_at` / `clear_lamp` は `null` になります。

```json
{
  "standard": [
    {
      "updated_at": "2024-12-20T10:00:00Z",
      "difficulty": "MASTER",
      "id": "0000000000000001",
      "title": "楽曲名",
      "artist": "アーティスト名",
      "const": 14.5,
      "is_const_unknown": false,
      "score": 1009500,
      "rating": 17.14,
      "overpower": 5.67,
      "overpower_percent": 98.2857,
      "img": "https://example.com/jacket.png",
      "clear_lamp": "CLEAR",
      "combo_lamp": "FULL COMBO",
      "full_chain": null,
      "slot": "best"
    }
  ],
  "worldsend": [
    {
      "updated_at": "2024-12-20T10:00:00Z",
      "id": "0000000000000002",
      "title": "楽曲名",
      "artist": "アーティスト名",
      "level_star": 5,
      "attribute": "狂",
      "notes": 2000,
      "score": 1000000,
      "justice_count": null,
      "img": "https://example.com/jacket.png",
      "clear_lamp": "CLEAR",
      "combo_lamp": null,
      "full_chain": null
    }
  ],
  "meta": {
    "updated_at": "2024-12-20T10:00:00Z"
  }
}
```

#### UserRecordDTO スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `standard` | PlayerRecordDTO[] | 通常譜面の全レコード |
| `worldsend` | WorldsendRecordDTO[] | WORLD'S END の全レコード |
| `course` | CourseRecordDTO[] | コースの全レコード |
| `meta` | UserRecordMetaDTO | メタ情報 |

#### UserRecordMetaDTO スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `updated_at` | string \| null | レコードの最終更新日時 (ISO8601)。通常譜面・WORLD'S END の両方にレコードが存在しない場合は `player.updated_at`、プレイヤー未連携の場合は `null` |

#### プレイヤー未連携時のレスポンス例

```json
{
  "standard": [],
  "worldsend": [],
  "meta": {
    "updated_at": null
  }
}
```

### GET `/internal/users/:username/record/play-history`

- **認証**: Firebase Bearer 必須
- **レートリミット**: 内部APIの認証済み参照系と共有（全エンドポイント合計で1分間300回/ユーザー）
- **概要**: 対象ユーザーの直近プレイ履歴を、登録時の新しい順で最大50件返します。通常楽曲またはWORLD'S END譜面に現行マスタで紐付く場合だけ `title` を返します。`difficulty` は保存時の難易度（WORLD'S END は `WORLDSEND`）を返し、解決できない古いデータでは `null` になります。非公開設定のユーザーは本人または承認済みフレンド以外 404 を返します。
- **レスポンスヘッダー**: `Cache-Control: private, no-store`

```json
{
  "entries": [
    {
      "title": "楽曲名",
      "difficulty": "MASTER",
      "score": 1005000,
      "clear_lamp": "CLEAR",
      "combo_lamp": "FULL COMBO",
      "full_chain": null,
      "played_at": "2026-11-26T12:34:56Z"
    },
    {
      "title": null,
      "difficulty": null,
      "score": 990000,
      "clear_lamp": null,
      "combo_lamp": null,
      "full_chain": null,
      "played_at": "2026-11-26T12:30:00Z"
    }
  ]
}
```

#### PlayerPlayHistoryResponse スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `entries` | PlayerPlayHistoryEntry[] | 登録時の受信順（新しい順）のプレイ履歴 |
| `entries[].title` | string \| null | 現行マスタと紐付いた楽曲タイトル。未解決の場合は `null` |
| `entries[].difficulty` | `BASIC` / `ADVANCED` / `EXPERT` / `MASTER` / `ULTIMA` / `WORLDSEND` \| null | 譜面難易度。未解決の場合は `null` |
| `entries[].score` | integer | プレイ時のスコア |
| `entries[].clear_lamp` | string \| null | プレイ時のクリアランプ。NONE相当は `null` |
| `entries[].combo_lamp` | string \| null | プレイ時のコンボランプ。NONE相当は `null` |
| `entries[].full_chain` | string \| null | プレイ時のフルチェイン。NONE相当は `null` |
| `entries[].played_at` | string | プレイ日時（ISO8601） |

- **主なエラー**:
  - 400 Bad Request (`username_empty` / `username_too_short` / `username_too_long` / `username_invalid_char`): `username` が不正
  - 401 Unauthorized (`missing_token` / `invalid_token`): Firebase認証が必要
  - 403 Forbidden (`forbidden`): EDITOR または ADMIN 権限が必要
  - 404 Not Found (`user_not_found`): ユーザーが存在しない、または非公開設定で閲覧できない
  - 429 Too Many Requests (`too_many_requests`): レート制限超過
  - 500 Internal Server Error (`internal_error`): 取得失敗

### GET `/internal/users/:username/record/songs/:id`

- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしで1分間60回/IP
- **概要**: 指定した通常楽曲に属するユーザーレコードを、未プレイ譜面を含めて返します。
- **クエリパラメータ**:
  - `difficulty` (任意): `BASIC` / `ADVANCED` / `EXPERT` / `MASTER` / `ULTIMA`。大文字小文字は区別しません。指定した難易度の譜面が曲に存在しない場合は `400 invalid_difficulty` を返します。
- **レスポンス**: `standard` は最大5件です。`meta.updated_at` は返却したプレイ済みレコードの最終更新日時で、該当レコードがなければ `null` です。

```json
{
  "standard": [
    {
      "is_played": true,
      "difficulty": "MASTER",
      "id": "0000000000000001",
      "score": 1009500,
      "updated_at": "2026-06-20T10:00:00Z"
    }
  ],
  "meta": {
    "updated_at": "2026-06-20T10:00:00Z"
  }
}
```

### GET `/internal/users/:username/record/worldsend-songs/:id`

- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしで1分間60回/IP
- **概要**: 指定した WORLD'S END 楽曲のユーザーレコードを返します。
- **レスポンス**: プレイヤー連携済みの場合は、未プレイでも `is_played=false` の `worldsend` オブジェクトを返します。プレイヤー未連携の場合は `worldsend` が `null` です。

プレイヤー未連携時のレスポンス例:

```json
{
  "worldsend": null,
  "meta": {
    "updated_at": null
  }
}
```

両APIともユーザーや楽曲が存在しない場合、非公開ユーザーの場合、パスと楽曲種別が一致しない場合は `404` を返します。`id` の形式不正は `422 validation_failed` です。`username` の形式不正は `400`（`username_empty` / `username_too_short` / `username_too_long` / `username_invalid_char`）を返します。

### GET `/internal/songs/updated-at`
- **認証**: Firebase Bearer (任意)
- **メンテナンスゲート**: 例外。メンテナンス中も認証なしで取得できます。
- **レートリミット**: 認証なしで1分間60回/IP
- **レスポンス**: 楽曲データ（`songs`, `charts`, `worldsend_charts`）の `updated_at` の最大値と、楽曲データの変更世代 `revision` を返します。楽曲情報キャッシュの更新判定には `revision` を使用してください。
- 楽曲データの変更は、短い遅延の後に反映される場合があります。反映のタイミングは[楽曲カタログキャッシュ](master_data_preload_policy.md#楽曲カタログキャッシュ)を参照してください。

#### 利用契約と移行

- キャッシュの更新判定は `revision` の一致・不一致で行ってください。`revision` は楽曲・譜面の変更ごとに必ず変わります。大小は比較しないでください（小さくなる場合があります）。
- `updated_at` は表示・互換用です。以前は「リクエスト時点のDB上の最大値」でしたが、「返却時点で反映済みの楽曲データに対応する値」に変わりました。形式は変わりません。秒精度のため、同じ秒内に重ねた変更などでは値が変わらず、更新判定に使うと変更を見逃します。
- `updated_at` と `revision` は、楽曲データの反映より先に進みません。`revision` の変化を検知してから取得した楽曲一覧（`GET /internal/songs` など）は、その `revision` 以降のデータです。
- 移行方法: `revision` を保存し、前回と異なる場合に楽曲一覧を再取得してください。`revision` を保存していない既存キャッシュは、初回に再取得して移行します。

#### レスポンス例

```json
{
  "updated_at": "2026-04-09T12:34:56Z",
  "revision": 128
}
```

#### SongUpdatedAtDTO スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `updated_at` | string \| null | 公開中の楽曲データに対応する `songs`, `charts`, `worldsend_charts` の `updated_at` の最大値 (ISO8601)。対象データが存在しない場合は `null`。表示・互換用 |
| `revision` | integer | 公開中の楽曲データの変更世代。楽曲・譜面の変更ごとに必ず変わる。キャッシュの更新判定に使用し、一致・不一致だけを比較する |

### GET `/internal/courses/updated-at`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしで1分間60回/IP
- **レスポンス**: `courses.updated_at` の最大値のみを返します。コースマスタキャッシュの更新判定に使用できます。削除済みコースも含みます。

#### レスポンス例

```json
{
  "updated_at": "2026-07-14T12:34:56Z"
}
```

#### CourseUpdatedAtDTO スキーマ

`updated_at` は秒精度です。同じ秒に行われたコース変更は、この値だけでは検知できない場合があります。

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `updated_at` | string \| null | `courses.updated_at` の最大値 (ISO8601)。コースが0件の場合は `null` |

### コーストラック共通仕様

コースの一覧・詳細レスポンスには `tracks` を常に含めます。トラック未設定の場合は `null` ではなく空配列 `[]` を返します。一覧では各トラックの定義を返し、詳細では各トラックに現在の楽曲カタログから算出した `candidates` も返します。

#### トラック定義

```json
{
  "track_no": 1,
  "selection_type": "FIXED",
  "charts": [
    {
      "id": "0123456789abcdef",
      "difficulty": "MASTER"
    }
  ]
}
```

| フィールド | 型 | 説明 |
| --- | --- | --- |
| `track_no` | integer | トラック番号（`1`〜`3`）。 |
| `selection_type` | string | `FIXED`、`RANDOM_FILTER`、`RANDOM_POOL` のいずれか。 |
| `filter` | object \| 省略 | `RANDOM_FILTER` の選択条件。少なくとも1つの条件を指定する。 |
| `filter.min_level` | string \| 省略 | 表記レベルの下限。指定時は下限を含む（例: `14+` は14.5〜14.9）。 |
| `filter.max_level` | string \| 省略 | 表記レベルの上限。指定時は上限を含む。 |
| `filter.genres` | string[] \| 省略 | ジャンル条件。配列内はOR、レベル条件とはANDで評価する。未知のジャンルは指定できない。 |
| `charts` | object[] \| 省略 | 直接登録する譜面。各要素は `id`（楽曲の公開ID）と `difficulty`（通常譜面は `BASIC` / `ADVANCED` / `EXPERT` / `MASTER` / `ULTIMA`、WORLD'S ENDは `WORLDSEND`）を持つ。 |

選択種別ごとの制約は次のとおりです。

- `FIXED` は `charts` に通常譜面またはWORLD'S END譜面を1譜面指定します。
- `RANDOM_POOL` は `charts` に1譜面以上を指定します。通常譜面とWORLD'S END譜面を混在でき、同じ `id` と `difficulty` の組を重複して指定できません。
- `RANDOM_FILTER` は通常譜面だけを対象とし、`filter` で選択します。`min_level`、`max_level`、`genres` のうち少なくとも1つを指定します。下限と上限はそれぞれ独立に指定でき、指定した境界値を含みます。

`RANDOM_FILTER` は通常譜面のみを対象とします。`FIXED` と `RANDOM_POOL` は通常譜面とWORLD'S END譜面を同じ参照形式で扱え、`RANDOM_POOL` では混在できます。通常譜面・WORLD'S END譜面とも、公開APIでの取得では `charts` から削除済み楽曲を除外します。公開できる譜面がない場合もトラック番号は残り、`charts` は省略されます。編集者向けAPIでの取得では登録済みの参照が残り、同じコースに再保存できます。一方、詳細の `candidates` は現在のカタログから生成し、削除済み楽曲を選択種別にかかわらず除外します。同名の楽曲は曲ごとに異なる公開IDで表現します。

#### 詳細レスポンスの候補

`GET /internal/courses/:id`、`GET /internal/editor/courses/:id`、`GET /v1/courses/:id` の詳細レスポンスでは、`tracks` のすべての要素に `candidates` を含めます。候補がない場合も `null` ではなく `[]` を返します。

```json
{
  "track_no": 1,
  "selection_type": "RANDOM_FILTER",
  "filter": {
    "min_level": "14+",
    "genres": ["ゲキマイ", "東方Project"]
  },
  "candidates": [
    {
      "id": "0123456789abcdef",
      "title": "サンプル楽曲",
      "difficulty": "MASTER",
      "const": 14.7,
      "is_const_unknown": false,
      "jacket": "jacket_identifier"
    }
  ]
}
```

`RANDOM_POOL` のWORLD'S END例です。曲名が同じでも楽曲IDが異なるため、別の候補として扱います。

```json
{
  "track_no": 2,
  "selection_type": "RANDOM_POOL",
  "charts": [
    {
      "id": "1111111111111111",
      "difficulty": "WORLDSEND"
    },
    {
      "id": "2222222222222222",
      "difficulty": "WORLDSEND"
    }
  ],
  "candidates": [
    {
      "id": "1111111111111111",
      "title": "同名楽曲",
      "difficulty": "WORLDSEND",
      "jacket": "jacket_a",
      "attribute": "光",
      "level_star": 3,
      "notes": 1200
    },
    {
      "id": "2222222222222222",
      "title": "同名楽曲",
      "difficulty": "WORLDSEND",
      "jacket": null,
      "attribute": null,
      "level_star": null,
      "notes": null
    }
  ]
}
```

| フィールド | 型 | 説明 |
| --- | --- | --- |
| `candidates` | object[] | 現在の楽曲カタログに基づく候補譜面。削除済み楽曲は含まない。 |
| `candidates[].id` | string | 楽曲の公開ID。 |
| `candidates[].title` | string | 楽曲タイトル。 |
| `candidates[].difficulty` | string | 難易度（通常譜面は `BASIC` / `ADVANCED` / `EXPERT` / `MASTER` / `ULTIMA`、WORLD'S ENDは `WORLDSEND`）。 |
| `candidates[].const` | number | 通常譜面の譜面定数。WORLD'S END候補には含めない。 |
| `candidates[].is_const_unknown` | boolean | 通常譜面の譜面定数が不明かどうか。WORLD'S END候補には含めない。 |
| `candidates[].jacket` | string \| null | ジャケット画像識別子。未設定の場合は `null`。 |
| `candidates[].attribute` | string \| null | WORLD'S END属性。WORLD'S END候補では常に含め、未設定は `null`。通常譜面候補には含めない。 |
| `candidates[].level_star` | number \| null | WORLD'S END星数。WORLD'S END候補では常に含め、未設定は `null`。通常譜面候補には含めない。 |
| `candidates[].notes` | number \| null | WORLD'S ENDノーツ数。WORLD'S END候補では常に含め、未設定は `null`。通常譜面候補には含めない。 |

### GET `/internal/courses`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしで1分間60回/IP
- **概要**: 有効なコースマスタ一覧を取得します。削除済みコースは含みません。各コースに `tracks` を含み、未設定の場合は `[]` です。
- **レスポンス**: 200 OK

```json
{
  "courses": [
    {
      "id": "0123456789abcdef",
      "idx": "50020",
      "name": "CLASS I COURSE",
      "class": "1",
      "tracks": []
    }
  ]
}
```

### GET `/internal/courses/:id`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしで1分間60回/IP
- **概要**: 有効なコースマスタ1件を取得します。`tracks` と、各トラックの現在の候補 `candidates` を含みます。`tracks` が未設定の場合は `[]` です。
- **主なエラー**:
  - 404 Not Found (`not_found`): コースが存在しない、または削除済み

### GET `/internal/courses/:id/stats`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしは1分60回/IP
- **パスパラメータ**:
  - `id` - コースの表示用ID
- **概要**: 指定コースのプレイヤー統計を、ベスト枠平均レーティング帯ごとに取得します。統計は譜面統計バッチが再集計した時点の内容です。削除済みコースは集計対象外のため取得できません。
- **レスポンス**: 200 OK

```json
{
  "course_id": "0000000000000001",
  "stats": [
    {
      "rating_band": "ALL",
      "combo": {
        "none": 70,
        "fc": 22,
        "aj": 8
      },
      "clear": {
        "failed": 35,
        "clear": 65
      },
      "average_score": 2954321.5,
      "median_score": 2961000,
      "player_count": 100
    },
    {
      "rating_band": "15.0",
      "combo": {
        "none": 6,
        "fc": 0,
        "aj": 0
      },
      "clear": {
        "failed": 6,
        "clear": 0
      },
      "average_score": null,
      "median_score": null,
      "player_count": 6
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `course_id` | string | コースの表示用ID |
| `stats` | array | レーティング帯別統計。レーティング帯の表示順に並び、集計済みなら先頭要素は `rating_band: "ALL"`。プレイ済みプレイヤーがいない帯の要素は含まない。未集計、または誰もプレイしていないコースでは空配列 |
| `stats[].rating_band` | string | レーティング帯のラベル（`ALL`、`-14.9`、`15.0` など） |
| `stats[].combo.none` / `fc` / `aj` | number | コンボランプ別の人数。理論値（3,030,000点）は `aj` に含める |
| `stats[].clear.failed` / `clear` | number | 未クリア・クリア済みの人数 |
| `stats[].average_score` | number \| null | クリア済み記録の平均スコア。クリア済み記録が0件の場合は `null` |
| `stats[].median_score` | number \| null | クリア済み記録の中央値。クリア済み記録が0件の場合は `null` |
| `stats[].player_count` | number | プレイ済み人数（未クリアを含む） |

コースには公式のランク区分がないため、譜面統計の `rank` に相当する項目はありません。集計規則は [譜面統計バッチの集計仕様](chart_statistics_aggregation.md) を参照してください。

- **主なエラー**:
  - 422 Unprocessable Entity (`validation_failed`): `id` の形式が不正
  - 404 Not Found (`not_found`): コースが存在しない、または削除済み
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### POST `/internal/courses`
- **認証**: Firebase Bearer (ADMIN)
- **概要**: コースを追加します。`class` の `6` は `inf` に正規化します。
- **リクエストボディ**:

```json
{
  "idx": "50020",
  "name": "CLASS I COURSE",
  "class": "1"
}
```

| フィールド | 型 | 必須 | バリデーション |
| ---------- | -- | ---- | -------------- |
| `idx` | string | ✓ | 公式インデックス。最大32文字。前後空白除去後に空不可。既存値と重複不可 |
| `name` | string | ✓ | コース名。最大255文字。前後空白除去後に空不可 |
| `class` | string | ✓ | コースクラス。`1`〜`5` / `inf` / `extra`。最大16文字 |

- **レスポンス**: 201 Created。文字列の外部識別子 `id` と編集者向けフィールド（`is_deleted` / `updated_at`）を含むメタデータのみのコースオブジェクトを返します。作成レスポンスには `tracks` を含めません。
- **主なエラー**:
  - 409 Conflict (`duplicate_official_idx`): `idx` 重複
  - 422 Unprocessable Entity (`validation_failed`): 入力不正、または未知の `class`

### PUT `/internal/courses/:id`
- **認証**: Firebase Bearer (EDITOR+)
- **概要**: コース名称とクラスを更新します。`idx` は変更できません。
- **並行更新**: 同じコースの編集・削除・復元は行ロックの取得順に処理します。名称・クラスの編集は削除状態を保持し、削除・復元は名称・クラスを保持します。
- **リクエストボディ**: `{ "name": "...", "class": "..." }`
- **レスポンス**: 200 OK。名称・クラスのメタデータを返します。`tracks` は含めません。
- **主なエラー**:
  - 404 Not Found (`not_found`): コースが存在しない
  - 422 Unprocessable Entity (`validation_failed`): 入力不正、または未知の `class`

### PUT `/internal/courses/:id/tracks`
- **認証**: Firebase Bearer (EDITOR+)
- **概要**: コースの3トラックを置き換えます。リクエストは一覧レスポンスと同じトラック定義を使用します。
- **リクエストボディ**: `{ "tracks": [ ... ] }`
  - `tracks` は必須の配列です。`null`、省略、または不正な形は受け付けません。空配列以外では3要素を指定します。
  - 3要素を指定し、`track_no` `1`〜`3` をそれぞれ1回ずつ含めます。
  - 空配列 `[]` はトラック設定を明示的にクリアします。
- **レスポンス**: 204 No Content

コース更新日時は秒精度です。同じ秒に行われた連続更新を `updated_at` だけでは検知できない場合があります。
- **主なエラー**:
  - 400 Bad Request (`bad_request`): JSON構文不正、または未知のフィールド
  - 404 Not Found (`not_found`): コースが存在しない、または論理削除済み
  - 422 Unprocessable Entity (`validation_failed`): `tracks` の形、トラック定義、譜面、ジャンルなどが不正。そのコースに未登録の削除済み楽曲の譜面を指定した場合も含む

### DELETE `/internal/courses/:id`
- **認証**: Firebase Bearer (ADMIN)
- **概要**: コースを論理削除します。
- **並行更新**: 同じコースの編集・復元とは行ロックの取得順に処理します。削除は名称・クラスを保持します。
- **レスポンス**: 204 No Content
- **主なエラー**:
  - 404 Not Found (`not_found`): コースが存在しない

### POST `/internal/courses/:id/restore`
- **認証**: Firebase Bearer (EDITOR+)
- **概要**: 論理削除したコースを復元します。
- **並行更新**: 同じコースの編集・削除とは行ロックの取得順に処理します。復元は名称・クラスを保持します。
- **レスポンス**: 204 No Content
- **主なエラー**:
  - 404 Not Found (`not_found`): コースが存在しない

### GET `/internal/editor/courses`
- **認証**: Firebase Bearer (EDITOR+)
- **概要**: 削除済みを含むコース一覧を取得します。各要素に文字列の外部識別子 `id`、`is_deleted` / `updated_at`、および `tracks` を含みます。トラック未設定の場合は `tracks: []` です。

### GET `/internal/editor/courses/:id`
- **認証**: Firebase Bearer (EDITOR+)
- **概要**: 削除済みを含むコース詳細を取得します。`tracks` と、各トラックの現在の候補 `candidates` を含みます。`tracks` が未設定の場合は `[]` です。
- **主なエラー**:
  - 404 Not Found (`not_found`): コースが存在しない

### GET `/internal/users/:username/record/courses`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしで1分間60回/IP
- **パスパラメータ**: `username` - 対象ユーザーのユーザー名
- **レスポンス**: 未プレイコースを常に補完した対象ユーザーのコースレコード一覧を返します。非公開設定のユーザーは本人または承認済みフレンド以外 404 を返します。プレイヤー未連携の場合は `courses` が空配列です。

#### レスポンス例

```json
{
  "courses": [
    {
      "id": "0123456789abcdef",
      "idx": "50020",
      "name": "CLASS I COURSE",
      "class": "1",
      "is_played": true,
      "score": 3029000,
      "top_percent": 3.42,
      "is_clear": true,
      "combo_lamp": "FULL COMBO",
      "updated_at": "2026-07-10T08:00:00Z"
    }
  ],
  "meta": {
    "updated_at": "2026-07-14T10:00:00Z"
  }
}
```

#### CourseRecordListResponse スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `courses` | CourseRecordDTO[] | コースレコード配列 |
| `meta` | UserRecordMetaDTO | メタ情報 |

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `meta.updated_at` | string \| null | COURSE マスタ更新日時（`courses.updated_at` 最大値）と、対象プレイヤーの COURSE レコード更新日時（`player_course_records.updated_at` 最大値）のうち新しい方。どちらもなければ `null`。プレイヤー未連携でもマスタ側のみ存在すればその値を返す |

各要素の `courses[i].updated_at` は当該プレイ済みレコードの更新日時であり、`meta.updated_at` とは独立する。未プレイ補完データでは `null`。

### GET `/internal/users/:username/record/courses/:id`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしで1分間60回/IP
- **概要**: 指定したコースのユーザーレコード1件を返します。未プレイの場合やプレイヤー未連携の場合も、有効なコースであれば `is_played=false` のオブジェクトを返します。
- **レスポンス**: `CourseRecordDTO`
- **主なエラー**:
  - 404 Not Found (`user_not_found`): ユーザーが存在しない、または非公開で閲覧できない
  - 404 Not Found (`not_found`): コースが存在しない

### GET `/internal/users/:username/record/courses/:id/history`
- **認証**: Firebase Bearer（任意）
- **レート制限**: 認証なしの場合 1分間60回/IP
- **概要**: パスで指定したユーザーについて、コースの現行ベストと過去のベストを新しい順で取得します。公開範囲はコースレコード取得と同じで、公開ユーザーは未認証で参照でき、非公開ユーザーは本人または承認済みフレンドが参照できます。
- **パスパラメータ**:
  - `username`: 対象ユーザー名
  - `id`: コースの表示用ID
- **レスポンス**: 200 OK。形式は GET `/v1/courses/:id/score-history` と同一です。
- **主なエラー**:
  - 400 Bad Request (`username_empty` / `username_too_short` / `username_too_long` / `username_invalid_char`): `username` が不正
  - 422 Unprocessable Entity (`validation_failed`): `id` の形式が不正
  - 404 Not Found (`not_found`): コースが存在しない、または削除済み
  - 404 Not Found (`score_history_not_found`): スコア履歴が存在しない（未プレイ、またはプレイヤー未連携）
  - 404 Not Found (`user_not_found`): ユーザーが存在しない、または非公開設定で閲覧できない

#### UserRecordResponseDTO スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `updated_at` | string | `player_records` と `player_worldsend_records` の `updated_at` の最大値（ISO8601）。両方にレコードが存在しない場合は `player.updated_at` |
| `best` | PlayerRecordDTO[] | ベスト枠レコード |
| `best_candidate` | PlayerRecordDTO[] | ベスト候補枠レコード |
| `new` | PlayerRecordDTO[] | 新曲枠レコード |
| `new_candidate` | PlayerRecordDTO[] | 新曲候補枠レコード |
| `standard` | PlayerRecordDTO[] | 通常譜面の全レコード |
| `worldsend` | WorldsendRecordDTO[] | WORLD'S END の全レコード |
| `course` | CourseRecordDTO[] | コースの全レコード |

#### PlayerRecordDTO スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `is_played` | boolean | プレイ済みかどうか（未プレイ補完データは `false`） |
| `is_op_target` | boolean | 同一楽曲内でプレイヤーのOVER POWER合計に採用される通常譜面レコードかどうか。判定は全通常プレイ済みレコードを母集団に行い、未プレイ補完データは常に `false` |
| `updated_at` | string \\| null | 更新日時 (ISO8601)。未プレイ補完データは `null` |
| `difficulty` | string | 難易度名称 |
| `id` | string | 楽曲表示用ID |
| `title` | string | 楽曲タイトル |
| `artist` | string | アーティスト名 |
| `const` | number | 譜面定数 |
| `is_const_unknown` | boolean | 譜面定数が不明か |
| `score` | number | スコア |
| `top_percent` | number \| null | ChuniSupport内（`ALL`帯・全プレイ記録）での上位%（小数点以下2桁、`0.01`〜`100.00`）。未プレイまたは統計未集計時は `null`（内部API `/internal` のみ） |
| `justice_count` | number \| null | JUSTICE数。スコアが1,010,000の場合はノーツ数不明でも `0`。それ以外はALL JUSTICEかつノーツ数がある場合のみ `round(notes * (1010000 - score) / 10000)` で算出し、条件を満たさない場合は `null` |
| `rating` | number | 単曲レーティング（譜面定数とスコアから計算） |
| `overpower` | number | 単曲OVER POWER（譜面定数・スコア・コンボランプから計算） |
| `overpower_percent` | number | 譜面別理論値OVER POWERに対する単曲OVER POWER達成割合（%） |
| `img` | string | 楽曲画像ID |
| `clear_lamp` | string \\| null | クリアランプ名称。未プレイ補完データは `null` |
| `combo_lamp` | string \| null | コンボランプ名称（マスタ値が「NONE」の場合は `null`） |
| `full_chain` | string \| null | フルチェイン名称（マスタ値が「NONE」の場合は `null`） |
| `slot` | string \| null | スロット名称（マスタ値が「none」の場合は `null`） |

#### WorldsendRecordDTO スキーマ

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `is_played` | boolean | プレイ済みかどうか（未プレイ補完データは `false`） |
| `updated_at` | string \| null | 更新日時 (ISO8601)。未プレイ補完データは `null` |
| `id` | string | 楽曲表示用ID |
| `title` | string | 楽曲タイトル |
| `artist` | string | アーティスト名 |
| `level_star` | number \| null | WORLD'S END レベル |
| `attribute` | string \| null | WORLD'S END 属性 |
| `notes` | number \| null | ノーツ数 |
| `score` | number | スコア |
| `top_percent` | number \| null | ChuniSupport内（`ALL`帯・全プレイ記録）での上位%（小数点以下2桁、`0.01`〜`100.00`）。未プレイまたは統計未集計時は `null`（内部API `/internal` のみ） |
| `justice_count` | number \| null | JUSTICE数。スコアが1,010,000の場合はノーツ数不明でも `0`。それ以外はALL JUSTICEかつノーツ数がある場合のみ `round(notes * (1010000 - score) / 10000)` で算出し、条件を満たさない場合は `null` |
| `img` | string | 楽曲画像ID |
| `clear_lamp` | string \| null | クリアランプ名称。未プレイ補完データは `null` |
| `combo_lamp` | string \| null | コンボランプ名称（マスタ値が「NONE」の場合は `null`） |
| `full_chain` | string \| null | フルチェイン名称（マスタ値が「NONE」の場合は `null`） |

- **主なエラー**:
  - 401 Unauthorized (`invalid_token`): Bearerトークンが指定されているが不正
  - 404 Not Found (`user_not_found`): ユーザーが見つからない（非公開・プレイヤー未連携を含む）

### PATCH `/internal/users/:username/permission`

- **認証**: Firebase Bearer 必須
- **権限**: ADMIN
- **パスパラメータ**: `username` - 変更対象ユーザーのユーザー名
- **概要**: 対象ユーザーの権限を変更します。他ユーザーのADMINへの昇格、他のADMINの降格も可能です。自分自身を `EDITOR` / `EXTDEV` / `PLAYER` に降格することはできません。同じ権限の指定は成功します。
- **リクエストボディ**: `Content-Type: application/json`

```json
{
  "permission": "EDITOR"
}
```

`permission` は必須で、`PLAYER` / `EDITOR` / `ADMIN` / `EXTDEV` のいずれかを大文字で指定します。入力候補は `GET /internal/master/permissions` で取得できます。

- **レスポンス**: 204 No Content
- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式、または権限名が不正
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 403 Forbidden (`forbidden`): ADMIN権限が不足、または自分自身の降格
  - 404 Not Found (`user_not_found`): ユーザーが存在しない
  - 409 Conflict (`conflict`): 保存時に権限などの更新前提が一致しない

### PATCH `/internal/users/:username/suspicious`

- **認証**: Firebase Bearer 必須
- **権限**: ADMIN
- **パスパラメータ**: `username` - 変更対象ユーザーのユーザー名
- **概要**: 対象ユーザーの不審アカウントフラグを変更します。`is_private` はこのAPIでは変更しません。
- **リクエストボディ**: `Content-Type: application/json`

```json
{
  "is_suspicious": true
}
```

`is_suspicious` は必須の真偽値です。

不審アカウントのプレイヤーは譜面統計（`/internal/songs/:id/stats/:difficulty` など）、ベスト枠採用率、コース統計の集計から除外されます。フラグの変更は次回の譜面統計バッチ実行時に反映されます。

- **レスポンス**: 204 No Content
- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式が不正
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 403 Forbidden (`forbidden`): ADMIN権限が不足
  - 404 Not Found (`user_not_found`): ユーザーが存在しない
  - 409 Conflict (`conflict`): 保存時の更新前提が一致しない

### DELETE `/internal/users/:username`
- **認証**: Firebase Bearer 必須
- **権限**: ADMIN 権限が必要
- **パスパラメータ**: `username` - 削除対象ユーザーのユーザー名
- **レスポンス**: 204 No Content

**説明**: 指定されたユーザー名のユーザーを物理削除します。関連する目標を同一トランザクション内で先に削除し、目標グループ・プレイヤー・レコード・APIトークンなどの関連データも外部キー制約により削除されます。Firebase UID が連携されている場合は Firebase ユーザー削除も試行します（失敗時はサーバーログに記録し、APIレスポンスは成功を維持します）。

- **主なエラー**:
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 403 Forbidden (`forbidden`): ADMIN権限が不足
  - 404 Not Found (`user_not_found`): ユーザーが存在しない
  - 400 Bad Request (`operation_failed`): 操作失敗（詳細は非公開）

---

## `/internal/songs` グループ

### GET `/internal/songs`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしは1分60回/IP
- **概要**: WORLD'S END以外の現行楽曲を譜面情報付きで取得します。応答に削除状態を含まないため、権限にかかわらず削除済み楽曲は返しません。削除済み楽曲は `GET /internal/editor/songs` で取得します。
- **レスポンス**: 200 OK

**レスポンス例**:
```json
{
  "songs": [
    {
      "id": "0123456789abcdef",
      "title": "楽曲名",
      "wiki_page_title": "楽曲名",
      "reading": "ガッキョクメイ",
      "name_folder_code": "NUMBER",
      "artist": "アーティスト名",
      "genre": "ジャンル名",
      "bpm": 180,
      "release": "2024-01-15T00:00:00Z",
      "jacket": "img_filename",
      "official_idx": "123",
      "maxop": 82.5,
      "is_maxop_unknown": false,
      "op_target_difficulty": "MASTER",
      "is_new": true,
      "unlock_required": false,
      "charts": {
        "BASIC": {
          "const": 3.0,
          "is_const_unknown": false,
          "notes": 500,
          "notes_designer": "譜面作者A"
        },
        "MASTER": {
          "const": 13.5,
          "is_const_unknown": false,
          "notes": 1800,
          "notes_designer": "譜面作者B"
        }
      }
    }
  ]
}
```

**レスポンスフィールド（トップレベル）**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `songs` | SongDTO[] | 楽曲情報の配列 |

**SongDTO**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | 楽曲の表示用ID（16進数16文字） |
| `title` | string | 楽曲名 |
| `wiki_page_title` | string \| null | Wikiのページタイトル（未設定の場合null） |
| `reading` | string \| null | 楽曲名の読み |
| `name_folder_code` | string | 楽曲名順フォルダのコード。`reading` または `title` から自動判定される読み取り専用項目 |
| `artist` | string | アーティスト名 |
| `genre` | string | ジャンル名（IDではなく名称） |
| `bpm` | int \| null | BPM（未設定の場合null） |
| `release` | string \| null | リリース日（ISO8601形式、未設定の場合null） |
| `jacket` | string \| null | ジャケット画像ファイル名（未設定の場合null） |
| `official_idx` | string | 公式インデックス |
| `maxop` | number | その曲の全譜面のうち最も定数が高い譜面で理論値(AJC)を取ったときのOP値 |
| `is_maxop_unknown` | bool | `maxop` が暫定値である可能性があるかどうか。MASTERまたはULTIMAの譜面定数が未確定（`is_const_unknown=true`）の場合に`true` |
| `op_target_difficulty` | string \| null | `maxop` の算出対象となった譜面の難易度。譜面が存在しない場合は `null` |
| `is_new` | bool | 最新の2週間ごとの更新で追加された楽曲かどうか。レーティングの新曲枠の判定には使いません（[rating_calculation.md](rating_calculation.md)） |
| `unlock_required` | bool | 楽曲のプレイに解禁が必要かどうか。初期値はfalse。st1027から値を取得できない場合は既存値を維持。楽曲データ収集バッチは既存楽曲をtrueからfalseへのみ更新する |
| `charts` | Map<string, ChartDTO> | 譜面情報のマップ。キーはBASIC, ADVANCED, EXPERT, MASTER, ULTIMA（大文字）の順序で固定されます。譜面が存在しない難易度はnullとなります |

**ChartDTO**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `const` | float | 譜面定数（小数点以下1桁表記） |
| `is_const_unknown` | bool | 譜面定数が未確定かどうか |
| `notes` | int \| null | ノーツ数（未設定の場合null/省略） |
| `notes_designer` | string \| null | 譜面製作者名（未設定の場合null/省略） |

- **主なエラー**:
  - 401 Unauthorized (`invalid_token`): Bearerトークンが指定されているが不正
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/songs/:id`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしは1分60回/IP
- **パスパラメータ**: `id` - 楽曲の表示用ID
- **概要**: 指定されたDisplayIDの現行楽曲を譜面情報付きで取得します。削除済み楽曲は権限にかかわらず 404 Not Found (`song_not_found`) を返します。削除済み楽曲は `GET /internal/editor/songs/:id` で取得します。
- **レスポンス**: 200 OK

```json
{
  "id": "0123456789abcdef",
  "title": "楽曲名",
  "wiki_page_title": "楽曲名",
  "artist": "アーティスト名",
  "genre": "ジャンル名",
  "bpm": 180,
  "release": "2024-01-15T00:00:00Z",
  "jacket": "img_filename",
  "official_idx": "123",
  "maxop": 82.5,
  "is_maxop_unknown": false,
  "op_target_difficulty": "MASTER",
  "charts": {
    "BASIC": {
      "const": 3.0,
      "is_const_unknown": false,
      "notes": 500
    },
    "MASTER": {
      "const": 13.5,
      "is_const_unknown": false,
      "notes": 1800
    }
  }
}
```

レスポンスフィールドの詳細は GET `/internal/songs` と同様です。

- **主なエラー**:
  - 401 Unauthorized (`invalid_token`): Bearerトークンが指定されているが不正
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/songs/:id/stats/:difficulty`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしは1分60回/IP
- **パスパラメータ**: 
  - `id` - 楽曲の表示用ID
  - `difficulty` - 難易度名（小文字）: `basic`, `advanced`, `expert`, `master`, `ultima`, `worldsend`
- **概要**: 指定楽曲の特定難易度のレーティング帯別統計を取得します。削除済み楽曲はEDITOR以上にだけ返し、その譜面は集計対象外のため統計は空になります。
- **レスポンス**: 200 OK

```json
{
  "song_id": "0000000000000001",
  "stats": [
    {
      "rating_band": "ALL",
      "rank": {
        "aaal": 40,
        "s": 28,
        "sp": 15,
        "ss": 8,
        "ssp": 3,
        "sss": 1,
        "sssp": 0,
        "max": 0
      },
      "combo": {
        "none": 20,
        "fc": 52,
        "aj": 25,
        "ajc": 3
      },
      "clear": {
        "failed": 5,
        "clear": 60,
        "hard": 18,
        "brave": 10,
        "absolute": 5,
        "catastrophy": 2
      },
      "average_score": 1006234.8,
      "median_score": 1007000,
      "player_count": 100
    },
    {
      "rating_band": "15.0",
      "rank": {
        "aaal": 9,
        "s": 5,
        "sp": 2,
        "ss": 1,
        "ssp": 0,
        "sss": 0,
        "sssp": 0,
        "max": 0
      },
      "combo": {
        "none": 3,
        "fc": 10,
        "aj": 4,
        "ajc": 1
      },
      "clear": {
        "failed": 1,
        "clear": 12,
        "hard": 3,
        "brave": 1,
        "absolute": 0,
        "catastrophy": 1
      },
      "average_score": 1007500.5,
      "median_score": 1008000,
      "player_count": 18
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `song_id` | string | 楽曲の識別ID（16桁） |
| `stats` | array | レーティング帯別の統計配列。**先頭要素は必ず `rating_band: "ALL"`（全プレイヤー統計）** |
| `stats[].rating_band` | string | レーティング帯ラベル。`"ALL"`（全体）または個別帯（例: "15.0", "17.7+"） |
| `stats[].rank` | object | クリア済み記録のランク別人数統計（aaal, s, sp, ss, ssp, sss, sssp, max） |
| `stats[].combo` | object | コンボランプ別人数統計（none, fc, aj, ajc）。`aj` は AJC を除く ALL JUSTICE、`ajc` は ALL JUSTICE かつ 1,010,000 点の人数で、両者は排他的です |
| `stats[].clear` | object | クリアランプ別人数統計（failed, clear, hard, brave, absolute, catastrophy） |
| `stats[].average_score` | number\|null | レーティング帯別のクリア済み記録の平均スコア（クリア済み記録が0件の場合はnull） |
| `stats[].median_score` | number\|null | レーティング帯別のクリア済み記録の中央スコア（クリア済み記録が0件の場合はnull） |
| `stats[].player_count` | number | FAILEDを含むレーティング帯別の全プレイヤー数 |

**難易度パラメータについて**:
- パス内では小文字で指定: `basic`, `advanced`, `expert`, `master`, `ultima`, `worldsend`

- **主なエラー**:
  - 400 Bad Request (`invalid_difficulty`): 無効な難易度パラメータ
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 404 Not Found (`chart_not_found`): 指定された難易度の譜面が存在しない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/best-slot-rankings`

- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしは1分60回/IP
- **概要**: 指定したベスト枠平均レート帯について、各譜面がベスト枠に採用されているプレイヤーの割合を降順で取得します。削除済み楽曲、WORLD'S END譜面、採用人数0人の譜面は返しません。
- **クエリパラメータ**:
  - `rating_band` (必須): `/internal/master` の `rating_bands[].label`（例: `17.0`, `17.7+`）。`17.7+` を直接URLへ記述する場合、`+` は `%2B` にエンコードしてください。
  - `limit` (任意): 1～100。デフォルト50
  - `cursor` (任意): 前回レスポンスの `next_cursor`
- **ソート順**: `best_player_percentage` 降順 → `best_player_count` 降順 → 楽曲識別ID昇順 → 難易度名昇順
- **レスポンス**: 200 OK

```json
{
  "rating_band": "17.0",
  "eligible_player_count": 40,
  "ranking": [
    {
      "rank": 1,
      "song": {
        "id": "0000000000000001",
        "title": "楽曲名"
      },
      "chart": {
        "difficulty": "MASTER",
        "const": 14.8,
        "is_const_unknown": false
      },
      "best_player_count": 10,
      "best_player_percentage": 25.0,
      "average_score": 1007500.5
    }
  ],
  "next_cursor": "opaque-cursor"
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `rating_band` | string | 集計に使用したベスト枠平均レート帯のラベル |
| `eligible_player_count` | number | 指定レート帯の集計対象プレイヤー数 |
| `ranking` | array | ベスト枠採用率順の譜面一覧 |
| `ranking[].rank` | number | ランキング順位 |
| `ranking[].song.id` | string | 楽曲の識別ID（16桁） |
| `ranking[].song.title` | string | 楽曲名 |
| `ranking[].chart.difficulty` | string | 難易度（大文字） |
| `ranking[].chart.const` | number | 譜面定数 |
| `ranking[].chart.is_const_unknown` | boolean | 譜面定数が推定値の場合true |
| `ranking[].best_player_count` | number | 指定レート帯でこの譜面をベスト枠に持つプレイヤー数 |
| `ranking[].best_player_percentage` | number | `best_player_count / eligible_player_count * 100`（小数点以下4桁まで。float64で `math.Round(value * 10000) / 10000` を適用） |
| `ranking[].average_score` | number\|null | 指定レート帯でこの譜面をクリアしたプレイヤーの平均スコア（クリア済み記録が0件の場合はnull） |
| `next_cursor` | string\|null | 次ページ取得用カーソル（内部形式に依存しない文字列。クライアント側で解釈しないでください） |

採用率の丸めはfloat64の計算結果を使用し、十進数としての厳密な四捨五入は保証しません。例えば `25.12345` は `25.1234` になります。

- **主なエラー**:
  - 422 Unprocessable Entity (`validation_failed`): `rating_band`、`limit`、`cursor` が不正
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/songs/:id/best-slot-stats/:difficulty`

- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしは1分60回/IP
- **概要**: 指定した通常譜面について、ベスト枠平均レート帯別の採用人数、集計対象人数、採用率を取得します。WORLD'S ENDは対象外です。
- **パスパラメータ**:
  - `id`: 楽曲の表示用ID
  - `difficulty`: `basic`, `advanced`, `expert`, `master`, `ultima`
- **レスポンス**: 200 OK

```json
{
  "song_id": "0000000000000001",
  "stats": [
    {
      "rating_band": "ALL",
      "best_player_count": 520,
      "eligible_player_count": 1640,
      "best_player_percentage": 31.7073
    },
    {
      "rating_band": "17.0",
      "best_player_count": 10,
      "eligible_player_count": 40,
      "best_player_percentage": 25.0
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `song_id` | string | 楽曲の識別ID（16桁） |
| `stats` | array | レート帯の表示順に並んだ統計。先頭は `ALL` |
| `stats[].rating_band` | string | ベスト枠平均レート帯のラベル |
| `stats[].best_player_count` | number | この譜面をベスト枠に持つプレイヤー数 |
| `stats[].eligible_player_count` | number | レート帯の集計対象プレイヤー数 |
| `stats[].best_player_percentage` | number\|null | ベスト枠採用率。集計対象が0人の場合はnull。ランキングと同じfloat64の計算で小数点以下4桁へ丸めます |

- **主なエラー**:
  - 400 Bad Request (`invalid_difficulty`): 無効な難易度またはWORLD'S END
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 404 Not Found (`chart_not_found`): 指定された難易度の譜面が存在しない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/users/:username/record/songs/:id/:difficulty/history`
- **認証**: Firebase Bearer（任意）
- **レート制限**: 認証なしの場合 1分間60回/IP
- **概要**: パスで指定したユーザーについて、通常譜面の現行ベストと過去のベストを新しい順で取得します。公開ユーザーは未認証で参照でき、非公開ユーザーは本人または承認済みフレンドが参照できます。
- **パスパラメータ**:
  - `username`: 対象ユーザー名
  - `id`: 楽曲の表示用ID
  - `difficulty`: `expert`, `master`, `ultima`
- **レスポンス**: 200 OK。形式は GET `/v1/songs/:id/score-history/:difficulty` と同一です。
- **主なエラー**:
  - 400 Bad Request (`username_empty` / `username_too_short` / `username_too_long` / `username_invalid_char`): `username` が不正
  - 400 Bad Request (`invalid_difficulty`): 無効な難易度パラメータ
  - 400 Bad Request (`score_history_unsupported_difficulty`): 履歴対象外の難易度
  - 422 Unprocessable Entity (`validation_failed`): `id` の形式が不正
  - 404 Not Found (`song_not_found`): 楽曲が存在しない、削除済み、または通常楽曲ではない
  - 404 Not Found (`score_history_not_found`): スコア履歴が存在しない
  - 404 Not Found (`user_not_found`): ユーザーが存在しない、または非公開設定で閲覧できない

### POST `/internal/songs`
- **認証**: Firebase Bearer 必須
- **権限**: ADMIN 権限が必要
- **概要**: 新規楽曲（WORLD'S ENDを除く）を追加します。`id` はサーバーが自動生成します。
- **リクエスト**: JSON オブジェクト

```json
{
  "official_idx": "1234567890",
  "title": "楽曲タイトル",
  "wiki_page_title": "楽曲タイトル",
  "reading": "ガッキョクタイトル",
  "artist": "アーティスト名",
  "genre": "POPS & ANIME",
  "bpm": 180,
  "released_at": "2024-01-01",
  "jacket": "ce21ae87308e7599",
  "is_new": true,
  "unlock_required": false,
  "charts": [
    {
      "difficulty": "MASTER",
      "const": 14.9,
      "is_const_unknown": false,
      "notes": 1234,
      "notes_designer": "デザイナー名"
    }
  ]
}
```

| フィールド | 型 | 必須 | 説明 |
|---|---|---|---|
| `official_idx` | string | ✅ | 公式ID（半角数字1〜10桁） |
| `title` | string | ✅ | 楽曲タイトル |
| `wiki_page_title` | string \| null | - | Wikiのページタイトル（1〜300文字、省略可。空文字は不可） |
| `reading` | string | - | 楽曲名の読み（最大300文字、省略可） |
| `artist` | string | ✅ | アーティスト名 |
| `genre` | string | ✅ | ジャンル名（マスターデータと一致する必要あり） |
| `bpm` | int | - | BPM（省略可） |
| `released_at` | string | - | リリース日（`YYYY-MM-DD` 形式、省略可） |
| `jacket` | string | - | ジャケット画像識別子（最大20文字、拡張子なし、省略可） |
| `is_new` | bool | - | 最新の2週間ごとの更新で追加された楽曲かどうか（省略時はfalse） |
| `unlock_required` | bool | - | 楽曲のプレイに解禁が必要かどうか（省略時はfalse） |
| `charts` | array | - | 譜面情報配列（省略可） |
| `charts[].difficulty` | string | ✅ | 難易度（`BASIC` / `ADVANCED` / `EXPERT` / `MASTER` / `ULTIMA`） |
| `charts[].const` | float64 | ✅ | 譜面定数（1.0～16.0、0.1刻み） |
| `charts[].is_const_unknown` | bool | ✅ | 定数が不明な場合 `true`（`const` には暫定値を設定） |
| `charts[].notes` | int | - | ノーツ数（省略可） |
| `charts[].notes_designer` | string | - | ノーツデザイナー名（最大100文字、省略可） |

- **レスポンス**: `201 Created` — 作成された楽曲情報（EditorSong形式）

レスポンスフィールドの詳細は GET `/internal/editor/songs/:id` と同様です。

- **エラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式が不正
  - 422 Unprocessable Entity (`validation_failed`): バリデーションエラー（ジャンル、譜面定数、ノーツ数などの不正を含む）
  - 400 Bad Request (`invalid_difficulty`): 難易度が無効
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（ADMIN権限が必要）
  - 409 Conflict (`duplicate_official_idx`): `official_idx` が既に存在する
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### PUT `/internal/songs`
- **認証**: Firebase Bearer 必須
- **権限**: EDITOR または ADMIN 権限が必要
- **概要**: 通常楽曲（WORLD'S ENDを除く）の楽曲情報と譜面情報を一括更新します。`create_ultima` を指定すると、既存曲への ULTIMA 譜面追加も同じトランザクションで行えます。
- **リクエスト**: JSON配列

```json
[
  {
    "id": "0123456789abcdef",
    "title": "楽曲タイトル",
    "wiki_page_title": "楽曲タイトル",
    "reading": "ガッキョクタイトル",
    "artist": "アーティスト名",
    "genre": "POPS & ANIME",
    "bpm": 180,
    "released_at": "2024-01-01",
    "jacket": "jacket_img_name",
    "is_new": true,
    "unlock_required": false,
    "charts": {
      "EXPERT": {
        "const": 14.5,
        "is_const_unknown": false,
        "notes": 1234,
        "notes_designer": "譜面作者A"
      }
    }
  }
]
```

**リクエストフィールド（UpdateSongRequest）**:

| フィールド | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `id` | string | ✓ | 楽曲の表示用ID（16文字の16進数文字列） |
| `title` | string | ✓ | 楽曲名 |
| `wiki_page_title` | string \| null | | Wikiのページタイトル（1〜300文字）。省略した場合は既存値を維持し、nullの場合はDBをNULLに更新。空文字は不可（空にする場合はnullを指定） |
| `reading` | string \| null | | 楽曲名の読み（300文字以下、nullの場合DBをNULLに更新） |
| `artist` | string | ✓ | アーティスト名 |
| `genre` | string \| null | | ジャンル名（マスタに存在する必要がある） |
| `bpm` | int \| null | | BPM（正の整数、nullの場合DBをNULLに更新） |
| `released_at` | string \| null | | リリース日（YYYY-MM-DD形式、nullの場合DBをNULLに更新） |
| `jacket` | string \| null | | ジャケット画像ファイル名（nullの場合DBをNULLに更新） |
| `is_new` | bool \| null | | 最新の2週間ごとの更新で追加された楽曲かどうか。省略またはnullの場合は既存値を維持 |
| `unlock_required` | bool \| null | | 楽曲のプレイに解禁が必要かどうか。省略またはnullの場合は既存値を維持。trueに設定した値は、楽曲データ収集バッチがst1027からfalseを取得できた場合に上書きされる（バッチがfalseからtrueへ更新することはない） |
| `create_ultima` | bool | | `true` の場合、`charts.ULTIMA` を未登録の ULTIMA 譜面として追加する。省略時は既存譜面の更新。 |
| `charts` | Map<string, UpdateChartRequest> | | 更新する譜面情報のマップ |

**UpdateChartRequest**:

| フィールド | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `const` | float | ✓ | 譜面定数（1.0～16.0、0.1刻み） |
| `is_const_unknown` | bool | ✓ | 譜面定数が未確定かどうか |
| `notes` | int \| null | | ノーツ数（0以上、nullの場合DBをNULLに更新） |
| `notes_designer` | string \| null | | 譜面製作者名（100文字以下、nullの場合DBをNULLに更新） |

**注意事項**:
- リクエスト配列内で `id` が重複している場合はエラーになります。
- WORLD'S END楽曲（`is_worldsend = 1`）の `id` を指定した場合、このエンドポイントでは更新できずエラーになります。
- マスタに存在しないジャンル名を指定するとエラーになります。
- `charts` のキーは難易度名（`BASIC`, `ADVANCED`, `EXPERT`, `MASTER`, `ULTIMA`）を指定します。
- `create_ultima: true` には `charts` 内に ULTIMA が1件必要です。論理削除済みの楽曲は復活後に追加できます。追加済みの譜面は通常の更新で編集してください。
- ポインタ型フィールド（`genre`, `bpm`, `released_at`, `jacket`, `notes`, `notes_designer`）にnullを指定すると、DBの該当カラムがNULLに更新されます。
- `wiki_page_title` は他の項目と異なり、省略すると既存値が維持されます（Wikiのページタイトルを扱わないクライアントが既存値を消さないようにするため）。

- **レスポンス**: 204 No Content（成功時）

- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式不正（JSONパースエラー）
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（PLAYER権限ではアクセス不可）
  - 404 Not Found (`song_not_found`): 指定した `id` の通常楽曲が存在しない
  - 404 Not Found (`chart_not_found`): 指定した難易度の譜面が存在しない
  - 409 Conflict (`ultima_already_exists`): 追加先に ULTIMA 譜面がすでにある
  - 422 Unprocessable Entity (`validation_failed`): バリデーションエラー（`id` の重複、存在しないジャンル名・難易度名を含む）
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### DELETE `/internal/songs/:id`
- **認証**: Firebase Bearer 必須
- **権限**: ADMIN 権限が必要
- **パスパラメータ**: `id` - 楽曲の表示用ID
- **概要**: 指定されたDisplayIDの楽曲を論理削除します。物理削除ではなく、`is_deleted` フラグを `true` に設定します。
- **レスポンス**: 204 No Content（成功時）

- **主なエラー**:
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（ADMIN権限が必要）
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### DELETE `/internal/songs/:id/charts/ULTIMA`
- **認証**: Firebase Bearer 必須
- **権限**: ADMIN 権限が必要
- **パスパラメータ**: `id` - 楽曲の表示用ID
- **概要**: 有効な通常楽曲から ULTIMA 譜面だけを物理削除します。スコア・成績履歴・プレイログ・コース・ULTIMA の未解禁設定から参照されている場合は拒否します。
- **レスポンス**: 204 No Content（成功時）
- **主なエラー**
  - 422 Unprocessable Entity (`validation_failed`): 楽曲IDの形式が不正
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足
  - 404 Not Found (`song_not_found`): 対象の有効な通常楽曲がない
  - 404 Not Found (`chart_not_found`): ULTIMA 譜面が未登録
  - 409 Conflict (`ultima_in_use`): ULTIMA 譜面が参照されている

### POST `/internal/songs/:id/restore`
- **認証**: Firebase Bearer 必須
- **権限**: EDITOR または ADMIN 権限が必要
- **パスパラメータ**: `id` - 楽曲の表示用ID
- **概要**: 指定されたDisplayIDの削除済み楽曲を復活させます。`is_deleted` フラグを `false` に設定します。
- **レスポンス**: 204 No Content（成功時）

- **主なエラー**:
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（PLAYER権限ではアクセス不可）
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/worldsend-songs`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしは1分60回/IP
- **概要**: 現行の WORLD'S END 楽曲を譜面情報付きで取得します。WORLD'S END は1曲1譜面が保証されています。応答に削除状態を含まないため、権限にかかわらず削除済み楽曲は返しません。削除済み楽曲は `GET /internal/editor/worldsend-songs` で取得します。
- **レスポンス**: 200 OK

```json
{
  "songs": [
    {
      "id": "0123456789abcdef",
      "title": "楽曲名",
      "wiki_page_title": "楽曲名(WORLD'S END)",
      "reading": "ガッキョクメイ",
      "name_folder_code": "NUMBER",
      "artist": "アーティスト名",
      "genre": "ジャンル名",
      "bpm": 180,
      "release": "2024-01-15",
      "jacket": "img_filename",
      "official_idx": "123",
      "is_new": true,
      "unlock_required": false,
      "charts": {
        "WORLDSEND": {
          "attribute": "狂",
          "level_star": 5,
          "notes": 2000
        }
      }
    }
  ]
}
```

**WorldsendSongDTO フィールド**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | 楽曲の表示用ID |
| `title` | string | 楽曲名 |
| `wiki_page_title` | string \| null | Wikiのページタイトル（未設定の場合null） |
| `reading` | string \| null | 楽曲名の読み |
| `name_folder_code` | string | 楽曲名順フォルダのコード。`reading` または `title` から自動判定される読み取り専用項目 |
| `artist` | string | アーティスト名 |
| `genre` | string \| null | ジャンル名（IDではなく名称） |
| `bpm` | int \| null | BPM |
| `release` | string \| null | リリース日（YYYY-MM-DD形式） |
| `jacket` | string \| null | ジャケット画像ファイル名 |
| `official_idx` | string | 公式インデックス |
| `is_new` | bool | 最新の2週間ごとの更新で追加された楽曲かどうか |
| `unlock_required` | bool | 楽曲のプレイに解禁が必要かどうか。初期値はfalse。st1027から値を取得できない場合は既存値を維持。楽曲データ収集バッチは既存楽曲をtrueからfalseへのみ更新する |
| `charts` | Map<string, WorldsendChartDTO> | 譜面情報のマップ。キーは "WORLDSEND" 固定（1曲1譜面） |

**WorldsendChartDTO**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `attribute` | string \| null | WORLD'S END 属性（光、蔵、改、狂、etc.） |
| `level_star` | int \| null | WORLD'S END レベル（1～5） |
| `notes` | int \| null | ノーツ数 |
| `notes_designer` | string \| null | 譜面製作者名 |

- **主なエラー**:
  - 401 Unauthorized (`invalid_token`): Bearerトークンが指定されているが不正
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/worldsend-songs/:id`
- **認証**: Firebase Bearer (任意)
- **レートリミット**: 認証なしは1分60回/IP
- **パスパラメータ**: `id` - 楽曲の表示用ID
- **概要**: 指定された DisplayID の現行 WORLD'S END 楽曲を譜面情報付きで取得します。削除済み楽曲は権限にかかわらず 404 Not Found (`song_not_found`) を返します。削除済み楽曲は `GET /internal/editor/worldsend-songs/:id` で取得します。
- **レスポンス**: 200 OK

```json
{
  "id": "0123456789abcdef",
  "title": "楽曲名",
  "wiki_page_title": "楽曲名(WORLD'S END)",
  "artist": "アーティスト名",
  "genre": "ジャンル名",
  "bpm": 180,
  "release": "2024-01-15",
  "jacket": "img_filename",
  "official_idx": "123",
  "charts": {
    "WORLDSEND": {
      "attribute": "狂",
      "level_star": 5,
      "notes": 2000,
      "notes_designer": "譜面作者A"
    }
  }
}
```

- **主なエラー**:
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/users/:username/record/worldsend-songs/:id/history`
- **認証**: Firebase Bearer（任意）
- **レート制限**: 認証なしの場合 1分間60回/IP
- **概要**: パスで指定したユーザーについて、WORLD'S END譜面の現行ベストと過去のベストを新しい順で取得します。公開ユーザーは未認証で参照でき、非公開ユーザーは本人または承認済みフレンドが参照できます。
- **パスパラメータ**:
  - `username`: 対象ユーザー名
  - `id`: WORLD'S END楽曲の表示用ID
- **レスポンス**: 200 OK。形式は GET `/v1/worldsend-songs/:id/score-history` と同一です。
- **主なエラー**:
  - 400 Bad Request (`username_empty` / `username_too_short` / `username_too_long` / `username_invalid_char`): `username` が不正
  - 422 Unprocessable Entity (`validation_failed`): `id` の形式が不正
  - 404 Not Found (`song_not_found`): 楽曲が存在しない、削除済み、またはWORLD'S END楽曲ではない
  - 404 Not Found (`score_history_not_found`): スコア履歴が存在しない
  - 404 Not Found (`user_not_found`): ユーザーが存在しない、または非公開設定で閲覧できない

### POST `/internal/worldsend-songs`
- **認証**: Firebase Bearer 必須
- **権限**: ADMIN 権限が必要
- **概要**: 新規 WORLD'S END 楽曲を追加します。`id` はサーバーが自動生成します。
- **リクエスト**: JSON オブジェクト

```json
{
  "official_idx": "1234567890",
  "title": "楽曲タイトル",
  "wiki_page_title": "楽曲タイトル",
  "reading": "ガッキョクタイトル",
  "artist": "アーティスト名",
  "genre": "POPS & ANIME",
  "bpm": 180,
  "released_at": "2024-01-01",
  "jacket": "ce21ae87308e7599",
  "is_new": true,
  "unlock_required": false,
  "chart": {
    "attribute": "red",
    "level_star": 5,
    "notes": 567,
    "notes_designer": "デザイナー名"
  }
}
```

| フィールド | 型 | 必須 | 説明 |
|---|---|---|---|
| `official_idx` | string | ✅ | 公式ID（半角数字1〜10桁） |
| `title` | string | ✅ | 楽曲タイトル |
| `wiki_page_title` | string \| null | - | Wikiのページタイトル（1〜300文字、省略可。空文字は不可） |
| `reading` | string | - | 楽曲名の読み（最大300文字、省略可） |
| `artist` | string | ✅ | アーティスト名 |
| `genre` | string | ✅ | ジャンル名（マスターデータと一致する必要あり） |
| `bpm` | int | - | BPM（省略可） |
| `released_at` | string | - | リリース日（`YYYY-MM-DD` 形式、省略可） |
| `jacket` | string | - | ジャケット画像識別子（最大20文字、拡張子なし、省略可） |
| `is_new` | bool | - | 最新の2週間ごとの更新で追加された楽曲かどうか（省略時はfalse） |
| `unlock_required` | bool | - | 楽曲のプレイに解禁が必要かどうか（省略時はfalse） |
| `chart` | object | - | 譜面情報（省略可、省略時は空の譜面データを作成） |
| `chart.attribute` | string | - | アトリビュート（省略可） |
| `chart.level_star` | int | - | レベル星数（1〜5、省略可） |
| `chart.notes` | int | - | ノーツ数（省略可） |
| `chart.notes_designer` | string | - | ノーツデザイナー名（最大100文字、省略可） |

- **レスポンス**: `201 Created` — 作成された WORLD'S END 楽曲情報（EditorWorldsendSong形式）

レスポンスフィールドの詳細は GET `/internal/editor/worldsend-songs/:id` と同様です。

- **エラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式が不正
  - 422 Unprocessable Entity (`validation_failed`): バリデーションエラーまたはジャンルが無効
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（ADMIN権限が必要）
  - 409 Conflict (`duplicate_official_idx`): `official_idx` が既に存在する
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### PUT `/internal/worldsend-songs`
- **認証**: Firebase Bearer 必須
- **権限**: EDITOR または ADMIN 権限が必要
- **概要**: WORLD'S END 楽曲および譜面情報を一括更新します。既存データの修正専用で、新規追加・削除は行いません。
- **リクエスト**: JSON配列

```json
[
  {
    "id": "0123456789abcdef",
    "title": "楽曲タイトル",
    "wiki_page_title": "楽曲タイトル",
    "reading": "ガッキョクタイトル",
    "artist": "アーティスト名",
    "genre": "POPS & ANIME",
    "bpm": 180,
    "released_at": "2024-01-01",
    "jacket": "jacket_img_name",
    "is_new": true,
    "unlock_required": false,
    "charts": {
      "WORLDSEND": {
        "attribute": "狂",
        "level_star": 5,
        "notes": 2000,
        "notes_designer": "譜面作者A"
      }
    }
  }
]
```

**リクエストフィールド（UpdateWorldsendSongRequest）**:

| フィールド | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `id` | string | ✓ | 楽曲の表示用ID（16文字の16進数文字列） |
| `title` | string | ✓ | 楽曲名 |
| `wiki_page_title` | string \| null | | Wikiのページタイトル（1〜300文字）。省略した場合は既存値を維持し、nullの場合はDBをNULLに更新。空文字は不可（空にする場合はnullを指定） |
| `reading` | string \| null | | 楽曲名の読み（300文字以下、nullの場合DBをNULLに更新） |
| `artist` | string | ✓ | アーティスト名 |
| `genre` | string \| null | | ジャンル名（マスタに存在する必要がある） |
| `bpm` | int \| null | | BPM（正の整数、nullの場合DBをNULLに更新） |
| `released_at` | string \| null | | リリース日（YYYY-MM-DD形式、nullの場合DBをNULLに更新） |
| `jacket` | string \| null | | ジャケット画像ファイル名（nullの場合DBをNULLに更新） |
| `is_new` | bool | ✓ | 最新の2週間ごとの更新で追加された楽曲かどうか |
| `unlock_required` | bool \| null | | 楽曲のプレイに解禁が必要かどうか。省略またはnullの場合は既存値を維持。trueに設定した値は、楽曲データ収集バッチがst1027からfalseを取得できた場合に上書きされる（バッチがfalseからtrueへ更新することはない） |
| `charts` | Map<string, UpdateWorldsendChartRequest> | | 更新する譜面情報のマップ。キーは `WORLDSEND` のみ指定可能 |

**UpdateWorldsendChartRequest**:

| フィールド | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `attribute` | string \| null | | WORLD'S END 属性（光、蔵、改、狂、etc.） |
| `level_star` | int \| null | | WORLD'S END レベル（1〜5、nullの場合DBをNULLに更新） |
| `notes` | int \| null | | ノーツ数（0以上、nullの場合DBをNULLに更新） |
| `notes_designer` | string \| null | | 譜面製作者名（100文字以下、nullの場合DBをNULLに更新） |

**注意事項**:
- `charts` を省略または `null` にした場合、譜面情報は更新されません（楽曲情報のみ更新されます）
- `charts` を指定する場合は `WORLDSEND` キーのみ指定可能です（大文字固定）
- `charts` で `WORLDSEND` 以外のキーを指定するとエラーになります
- リクエスト配列内で `id` が重複している場合はエラーになります
- マスタに存在しないジャンル名を指定するとエラーになります
- ポインタ型フィールド（`genre`, `bpm`, `released_at`, `jacket`, `attribute`, `level_star`, `notes`, `notes_designer`）にnullを指定すると、DBの該当カラムがNULLに更新されます
- `wiki_page_title` は他の項目と異なり、省略すると既存値が維持されます（Wikiのページタイトルを扱わないクライアントが既存値を消さないようにするため）。

- **レスポンス**: 204 No Content（成功時）

- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式不正（JSONパースエラー）
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（PLAYER権限ではアクセス不可）
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 422 Unprocessable Entity (`validation_failed`): バリデーションエラー
  - 500 Internal Server Error (`internal_error`): 楽曲・譜面・マスタ不整合などのサーバー内部エラー

### DELETE `/internal/worldsend-songs/:id`
- **認証**: Firebase Bearer 必須
- **権限**: ADMIN 権限が必要
- **パスパラメータ**: `id` - 楽曲の表示用ID
- **概要**: 指定された DisplayID の WORLD'S END 楽曲を論理削除します。物理削除ではなく、`is_deleted` フラグを `true` に設定します。
- **レスポンス**: 204 No Content（成功時）

- **主なエラー**:
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（ADMIN権限が必要）
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### POST `/internal/worldsend-songs/:id/restore`
- **認証**: Firebase Bearer 必須
- **権限**: EDITOR または ADMIN 権限が必要
- **パスパラメータ**: `id` - 楽曲の表示用ID
- **概要**: 指定された DisplayID の削除済み WORLD'S END 楽曲を復活させます。`is_deleted` フラグを `false` に設定します。
- **レスポンス**: 204 No Content（成功時）

- **主なエラー**:
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（PLAYER権限ではアクセス不可）
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

---

## `/internal/honors` グループ

### GET `/internal/honors`
- **認証**: Firebase Bearer 必須
- **権限**: ADMIN 権限が必要
- **概要**: 称号マスタをID昇順で全件取得します。
- **レスポンス**: 200 OK

```json
{
  "honors": [
    {
      "id": 1,
      "name": "称号名",
      "type_name": "gold",
      "image_url": "https://example.com/honor.png",
      "created_at": "2025-11-27T12:00:00+09:00"
    }
  ]
}
```

### GET `/internal/honors/:id`
- **認証**: Firebase Bearer 必須
- **権限**: ADMIN 権限が必要
- **パスパラメータ**: `id` - 称号ID
- **概要**: 指定IDの称号を取得します。
- **レスポンス**: 200 OK (`HonorDTO`)

### POST `/internal/honors`
- **認証**: Firebase Bearer 必須
- **権限**: ADMIN 権限が必要
- **概要**: 称号を新規追加します。`type_name` は `GET /internal/master/honor-types` の `name` を指定します。
- **リクエストボディ**:

```json
{
  "name": "称号名",
  "type_name": "gold",
  "image_url": "https://example.com/honor.png"
}
```

- **レスポンス**: 201 Created (`HonorDTO`)

### PUT `/internal/honors/:id`
- **認証**: Firebase Bearer 必須
- **権限**: ADMIN 権限が必要
- **パスパラメータ**: `id` - 称号ID
- **概要**: 指定IDの称号を更新します。`type_name` は `GET /internal/master/honor-types` の `name` を指定します。
- **リクエストボディ**: `POST /internal/honors` と同一
- **レスポンス**: 200 OK (`HonorDTO`)

### DELETE `/internal/honors/:id`
- **認証**: Firebase Bearer 必須
- **権限**: ADMIN 権限が必要
- **パスパラメータ**: `id` - 称号ID
- **概要**: 指定IDの称号を物理削除します。プレイヤーに割り当て済みの称号は削除できません。
- **レスポンス**: 204 No Content

**HonorDTO**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | int | 称号ID |
| `name` | string | 称号名 |
| `type_name` | string | 称号タイプ名 |
| `image_url` | string | 称号画像URL。未設定時は空文字 |
| `created_at` | string \| null | 作成日時 |

- **主なエラー**:
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（ADMIN権限が必要）
  - 404 Not Found (`not_found`): 称号が見つからない
  - 409 Conflict (`conflict`): 重複する称号、または割り当て済み称号の削除
  - 422 Unprocessable Entity (`validation_failed`): 入力値が不正
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

---

## `/internal/editor/songs` グループ

### GET `/internal/editor/songs`
- **認証**: Firebase Bearer 必須
- **権限**: EDITOR または ADMIN 権限が必要
- **概要**: 編集者向けに、WORLD'S END以外の全楽曲を削除済みも含めて取得します。
- **レスポンス**: 200 OK

**レスポンスフィールド（トップレベル）**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `songs` | EditorSongDTO[] | 楽曲情報の配列 |

**EditorSongDTO**:

`EditorSongDTO` は `SongDTO` を embed（埋め込み）したDTOです。レスポンスJSONでは `SongDTO` の全フィールド（`id`, `title`, `wiki_page_title`, `reading`, `name_folder_code`, `artist`, `genre`, `bpm`, `release`, `jacket`, `official_idx`, `maxop`, `is_maxop_unknown`, `op_target_difficulty`, `is_new`, `unlock_required`）がトップレベルにそのまま展開されます。さらに編集者向けとして、楽曲自体の `updated_at`、論理削除状態を表す `is_deleted`、および譜面ごとの `updated_at` を含む `charts` を返します。

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `is_deleted` | bool | 論理削除済みかどうか |
| `updated_at` | string \| null | 楽曲の更新日時 (ISO8601) |
| `charts` | object | 難易度ごとの譜面情報。キーは `BASIC` / `ADVANCED` / `EXPERT` / `MASTER` / `ULTIMA` |

`charts` の各値は `EditorChartDTO \| null` です。譜面が存在しない難易度は `null` になります。

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `const` | number | 譜面定数 |
| `is_const_unknown` | bool | 譜面定数が不明かどうか |
| `notes` | int \| null | ノーツ数 |
| `notes_designer` | string \| null | ノーツデザイナー名 |
| `updated_at` | string \| null | 譜面の更新日時 (ISO8601) |

`SongDTO` の各フィールドの詳細は GET `/internal/songs` の `SongDTO` を参照してください。

- **主なエラー**:
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（PLAYER権限ではアクセス不可）
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/editor/songs/:id`
- **認証**: Firebase Bearer 必須
- **権限**: EDITOR または ADMIN 権限が必要
- **パスパラメータ**: `id` - 楽曲の表示用ID
- **概要**: 編集者向けに、指定されたDisplayIDの通常楽曲を取得します。削除済みも取得対象です。
- **レスポンス**: 200 OK (`EditorSongDTO`)

- **主なエラー**:
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（PLAYER権限ではアクセス不可）
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/editor/worldsend-songs`
- **認証**: Firebase Bearer 必須
- **権限**: EDITOR または ADMIN 権限が必要
- **概要**: 編集者向けに、全 WORLD'S END 楽曲を削除済みも含めて取得します。
- **レスポンス**: 200 OK

**レスポンスフィールド（トップレベル）**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `songs` | EditorWorldsendSongDTO[] | WORLD'S END 楽曲情報の配列 |

**EditorWorldsendSongDTO**:

`EditorWorldsendSongDTO` は `WorldsendSongDTO` を embed（埋め込み）したDTOです。レスポンスJSONでは `WorldsendSongDTO` の全フィールド（`id`, `title`, `wiki_page_title`, `reading`, `name_folder_code`, `artist`, `genre`, `bpm`, `release`, `jacket`, `official_idx`, `is_new`, `unlock_required`）がトップレベルにそのまま展開されます。さらに編集者向けとして、楽曲自体の `updated_at`、論理削除状態を表す `is_deleted`、および WORLD'S END 譜面の `updated_at` を含む `charts` を返します。

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `is_deleted` | bool | 論理削除済みかどうか |
| `updated_at` | string \| null | 楽曲の更新日時 (ISO8601) |
| `charts` | object | WORLD'S END 譜面情報。`WORLDSEND` キーのみを持ちます |

`charts.WORLDSEND` は `EditorWorldsendChartDTO` です。

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `attribute` | string \| null | WORLD'S END 属性 |
| `level_star` | int \| null | WORLD'S END レベル |
| `notes` | int \| null | ノーツ数 |
| `notes_designer` | string \| null | ノーツデザイナー名 |
| `updated_at` | string \| null | 譜面の更新日時 (ISO8601) |

`WorldsendSongDTO` の各フィールドの詳細は GET `/internal/worldsend-songs` の `WorldsendSongDTO` を参照してください。

- **主なエラー**:
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（PLAYER権限ではアクセス不可）
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/editor/worldsend-songs/:id`
- **認証**: Firebase Bearer 必須
- **権限**: EDITOR または ADMIN 権限が必要
- **パスパラメータ**: `id` - 楽曲の表示用ID
- **概要**: 編集者向けに、指定されたDisplayIDの WORLD'S END 楽曲を取得します。削除済みも取得対象です。
- **レスポンス**: 200 OK (`EditorWorldsendSongDTO`)

- **主なエラー**:
  - 401 Unauthorized (`unauthorized`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足（PLAYER権限ではアクセス不可）
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

---

## 楽曲・譜面データの報告

ログイン済みユーザーが楽曲・譜面データの誤りや不足を報告し、EDITOR 以上が審査します。報告した時点では楽曲・譜面を変更しません。採用・却下した報告は削除し、履歴は残しません。

報告できる項目（`field`）は次のとおりです。

| `field` | 対象 | `value` の形式 |
| ------- | ---- | -------------- |
| `title` | 楽曲名 | 前後の空白を除いて1〜300文字 |
| `notes` | ノーツ数 | 1以上の整数を表す文字列（例: `"2017"`）。`0` は未登録を表すため受け付けません |
| `notes_designer` | 譜面製作者 | 前後の空白を除いて1〜100文字 |

`value` は項目によらず文字列で送ります。前後の空白を除き、ノーツ数は先頭の0を除いた表記に正規化して保存します。報告時点の登録値と同じ値は受け付けません。

### POST `/internal/songs/:id/reports`
- **認証**: Firebase Bearer 必須（strict認証）。ロールは問いません
- **概要**: 通常楽曲（WORLD'S END以外）への報告を受け付けます。削除済み楽曲は存在しない楽曲として扱います。
- **リクエストボディ**:

```json
{
  "field": "notes",
  "difficulty": "MASTER",
  "value": "2017"
}
```

`difficulty` は譜面の項目（`notes` / `notes_designer`）でだけ指定し、`BASIC` / `ADVANCED` / `EXPERT` / `MASTER` / `ULTIMA` のいずれかを大文字で送ります。`title` では省略します。`notes_designer` は `BASIC` / `ADVANCED` を指定できません（譜面製作者が存在しないため）。

- **レスポンス**: 201 Created

```json
{
  "id": "0123456789abcdef"
}
```

- **主なエラー**:
  - 400 Bad Request (`validation_failed`): リクエスト形式不正（未知のフィールド、`value` が文字列でないなど）
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 404 Not Found (`song_not_found`): 楽曲が存在しない、または削除済み
  - 404 Not Found (`chart_not_found`): 指定した難易度の譜面が存在しない
  - 422 Unprocessable Entity (`validation_failed`): 楽曲IDの形式不正、未知の項目・難易度、項目と難易度の組み合わせ不正、値の形式不正、登録値と同じ値
  - 429 Too Many Requests (`too_many_requests`): レート制限超過

### POST `/internal/worldsend-songs/:id/reports`
- **認証**: Firebase Bearer 必須（strict認証）。ロールは問いません
- **概要**: WORLD'S END楽曲への報告を受け付けます。1曲1譜面のため `difficulty` は受け付けません（送ると400）。それ以外は `POST /internal/songs/:id/reports` と同じです。
- **リクエストボディ**:

```json
{
  "field": "notes_designer",
  "value": "譜面製作者名"
}
```

- **レスポンス**: 201 Created（`POST /internal/songs/:id/reports` と同じ形式）

### GET `/internal/editor/song-reports`
- **認証**: Firebase Bearer 必須
- **権限**: EDITOR または ADMIN 権限が必要
- **概要**: 未処理の報告を、報告日時の古い順（同時刻は `id` 順）にすべて返します。未処理の報告だけを保持するため、ページングはありません。
- **レスポンス**: 200 OK

```json
{
  "reports": [
    {
      "id": "0123456789abcdef",
      "song": {
        "id": "fedcba9876543210",
        "title": "楽曲名",
        "is_worldsend": false
      },
      "difficulty": "MASTER",
      "field": "notes",
      "reported_value": null,
      "current_value": "2017",
      "proposed_value": "2018",
      "reporter_username": "username",
      "created_at": "2026-12-21T12:00:00Z"
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | 報告のID |
| `song` | object | 対象楽曲の `id`・`title`（現在の楽曲名）・`is_worldsend` |
| `difficulty` | string \| null | 通常譜面は難易度名、WORLD'S END譜面は `WORLDSEND`、楽曲の項目（`title`）は `null` |
| `field` | string | 報告された項目 |
| `reported_value` | string \| null | 報告時点の登録値。`null` は未登録（ノーツ数の `0` も未登録として `null`） |
| `current_value` | string \| null | 現在の登録値。`null` の扱いは `reported_value` と同じです。`reported_value` と異なる場合は、報告後に値が変更されています |
| `proposed_value` | string | 提案値 |
| `reporter_username` | string \| null | 報告者のユーザー名。非公開ユーザーの場合も返します。`null` は楽曲バッチなどシステムからの報告 |
| `created_at` | string | 報告日時 |

### POST `/internal/editor/song-reports/:id/accept`
- **認証**: Firebase Bearer 必須
- **権限**: EDITOR または ADMIN 権限が必要
- **概要**: 提案値を楽曲・譜面に反映し、報告を削除します。反映と削除は同じトランザクションで行い、反映に失敗した場合は報告を残します。現在の登録値が報告時点から変わっていても、確認せずに提案値で上書きします。対象楽曲が削除済みの場合は採用できません（却下は可能です）。
- **レスポンス**: 204 No Content
- **主なエラー**:
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足
  - 404 Not Found (`not_found`): 報告が存在しない（IDの形式不正を含む）
  - 404 Not Found (`song_not_found`): 対象楽曲が削除済み（報告は残ります）

### DELETE `/internal/editor/song-reports/:id`
- **認証**: Firebase Bearer 必須
- **権限**: EDITOR または ADMIN 権限が必要
- **概要**: 楽曲・譜面を変更せずに報告を削除します。
- **レスポンス**: 204 No Content
- **主なエラー**:
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 403 Forbidden (`forbidden`): 権限不足
  - 404 Not Found (`not_found`): 報告が存在しない（IDの形式不正を含む）

## `/internal/master` グループ

### GET `/internal/master`

- **認証**: 不要
- **概要**: フロントエンド向けにマスタデータ（楽曲名順フォルダ、ジャンル、難易度、アカウント種別、バージョン、レーティング帯、成果種別、クラスエンブレム、クリアランプ、コンボランプ、フルチェインランプ、スロット、称号タイプ、ポゼッション）を返却します。
- `achievement_types` は目標APIの `achievement_type` を表示・入力補助するための辞書として利用します。
- **レスポンス**: 200 OK

```json
{
  "name_folders": [
    { "code": "ABCD", "name": "ABCD", "sort_order": 1 },
    { "code": "EFGH", "name": "EFGH", "sort_order": 2 }
  ],
  "genres": [
    { "id": 1, "name": "POPS & ANIME", "short_name": "P&A" },
    { "id": 2, "name": "niconico", "short_name": "nico" },
    { "id": 3, "name": "東方Project", "short_name": "東方" }
  ],
  "difficulties": [
    { "id": 1, "name": "BASIC" },
    { "id": 2, "name": "ADVANCED" },
    { "id": 3, "name": "EXPERT" },
    { "id": 4, "name": "MASTER" },
    { "id": 5, "name": "ULTIMA" }
  ],
  "account_types": [
    { "id": 1, "name": "PLAYER" },
    { "id": 2, "name": "EDITOR" },
    { "id": 3, "name": "ADMIN" },
    { "id": 4, "name": "EXTDEV" }
  ],
  "versions": [
    { "id": 1, "name": "CHUNITHM", "short_name": "ORI", "released_at": "2015-07-16" },
    { "id": 2, "name": "CHUNITHM PLUS", "short_name": "ORI+", "released_at": "2016-02-04" },
    { "id": 3, "name": "CHUNITHM AIR", "short_name": "AIR", "released_at": "2016-08-25" }
  ],
  "rating_bands": [
    { "id": 1, "label": "～14.9", "min_inclusive": null, "max_exclusive": 15.0, "sort_order": 1 },
    { "id": 2, "label": "15.0", "min_inclusive": 15.0, "max_exclusive": 15.1, "sort_order": 2 },
    { "id": 28, "label": "17.6", "min_inclusive": 17.6, "max_exclusive": 17.7, "sort_order": 28 },
    { "id": 29, "label": "17.7+", "min_inclusive": 17.7, "max_exclusive": null, "sort_order": 29 }
  ],
  "achievement_types": [
    { "id": 1, "name": "rank_count" },
    { "id": 2, "name": "score_count" },
    { "id": 3, "name": "avg_score" }
  ],
  "class_emblems": [
    { "id": 1, "name": "1" },
    { "id": 2, "name": "2" },
    { "id": 3, "name": "3" },
    { "id": 4, "name": "4" },
    { "id": 5, "name": "5" },
    { "id": 6, "name": "inf" }
  ],
  "class_emblem_bases": [
    { "id": 1, "name": "1" },
    { "id": 2, "name": "2" },
    { "id": 3, "name": "3" },
    { "id": 4, "name": "4" },
    { "id": 5, "name": "5" },
    { "id": 6, "name": "inf" }
  ],
  "clear_lamps": [
    { "id": 1, "name": "FAILED" },
    { "id": 2, "name": "CLEAR" },
    { "id": 3, "name": "HARD" },
    { "id": 4, "name": "BRAVE" },
    { "id": 5, "name": "ABSOLUTE" },
    { "id": 6, "name": "CATASTROPHY" }
  ],
  "combo_lamps": [
    { "id": 1, "name": "NONE" },
    { "id": 2, "name": "FULL COMBO" },
    { "id": 3, "name": "ALL JUSTICE" }
  ],
  "full_chains": [
    { "id": 1, "name": "NONE" },
    { "id": 2, "name": "FULL CHAIN GOLD" },
    { "id": 3, "name": "FULL CHAIN PLATINUM" },
    { "id": 4, "name": "FULL CHAIN RAINBOW" }
  ],
  "slots": [
    { "id": 1, "name": "none" },
    { "id": 2, "name": "best" },
    { "id": 3, "name": "best_candidate" },
    { "id": 4, "name": "new" },
    { "id": 5, "name": "new_candidate" }
  ],
  "honor_types": [
    { "id": 1, "name": "normal" },
    { "id": 2, "name": "copper" },
    { "id": 3, "name": "silver" },
    { "id": 4, "name": "gold" },
    { "id": 5, "name": "platina" },
    { "id": 6, "name": "rainbow" }
  ],
  "possessions": [
    { "id": 1, "name": "normal" },
    { "id": 2, "name": "silver" },
    { "id": 3, "name": "gold" },
    { "id": 4, "name": "platina" },
    { "id": 5, "name": "rainbow" },
    { "id": 6, "name": "kiwami" }
  ]
}
```

**レスポンスフィールド**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `name_folders` | NameFolderDTO[] | 楽曲名順フォルダ一覧（sort_order昇順）。内部数値IDは返さない |
| `genres` | GenreDTO[] | ジャンル一覧（表示順） |
| `difficulties` | MasterItemDTO[] | 難易度一覧（sort_order順） |
| `account_types` | MasterItemDTO[] | アカウント種別一覧（ID順） |
| `versions` | VersionDTO[] | バージョン一覧（取得時点で稼働開始済みのバージョンをリリース日昇順。稼働開始は稼働日の日本時間7:00。[日付の切り替わり](chunithm_specs/date_boundary.md)） |
| `rating_bands` | RatingBandDTO[] | レーティング帯マスタ一覧（sort_order順） |
| `achievement_types` | MasterItemDTO[] | 成果種別一覧（ID順）。`name` には `achievement_types.code` の値が入ります |
| `class_emblems` | MasterItemDTO[] | クラスエンブレム一覧（sort_order順）。`class_emblem` に対応するマスタ名を含む |
| `class_emblem_bases` | MasterItemDTO[] | クラスエンブレムベース一覧（sort_order順）。`class_emblem_base` に対応するマスタ名を含む |
| `clear_lamps` | MasterItemDTO[] | クリアランプ一覧（sort_order順）。`PlayerRecordDTO.clear_lamp` の取りうる値 |
| `combo_lamps` | MasterItemDTO[] | コンボランプ一覧（sort_order順）。`PlayerRecordDTO.combo_lamp` の取りうる値 |
| `full_chains` | MasterItemDTO[] | フルチェインランプ一覧（sort_order順）。`PlayerRecordDTO.full_chain` の取りうる値 |
| `slots` | MasterItemDTO[] | スロット一覧（ID順）。`PlayerRecordDTO.slot` の取りうる値 |
| `honor_types` | MasterItemDTO[] | 称号タイプ一覧（ID順）。`HonorDTO.type_name` の取りうる値 |
| `possessions` | MasterItemDTO[] | ポゼッション一覧（ID順）。`name` は `PlayerDTO.possession` などで返すポゼッション名に対応 |

**MasterItemDTO**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | int | マスタID |
| `name` | string | マスタ名称。`achievement_types` の場合は表示名ではなく成果種別コード |

**GenreDTO**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | int | ジャンルID |
| `name` | string | ジャンル名称 |
| `short_name` | string | 表示幅を抑えるための超ショート名（CHUNITHM Wikiの略記。例: `P&A`） |

**VersionDTO**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | int | バージョンID |
| `name` | string | バージョン名称 |
| `short_name` | string | 表示幅を抑えるための超ショート名（例: `CRY+`） |
| `released_at` | string | リリース日（`YYYY-MM-DD`形式） |

**RatingBandDTO**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | int | レーティング帯ID |
| `label` | string | 表示ラベル（例: "15.0", "17.7+"） |
| `min_inclusive` | number\|null | 下限（未設定の場合は下限なし） |
| `max_exclusive` | number\|null | 上限（未設定の場合は上限なし） |
| `sort_order` | int | 表示順 |

- **主なエラー**:
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/master/permissions`

- **認証**: Firebase Bearer 必須
- **権限**: ADMIN
- **概要**: アカウントタイプマスタの権限名をマスタのID昇順で返します。数値IDは含みません。権限変更APIの `permission` の入力候補として利用します。
- **レスポンス**: 200 OK

```json
{
  "permissions": ["PLAYER", "EDITOR", "ADMIN", "EXTDEV"]
}
```

- **主なエラー**:
  - 401 Unauthorized (`missing_token` / `invalid_token`): 認証が必要
  - 403 Forbidden (`forbidden`): ADMIN権限が不足

### GET `/internal/master/name-folders`

- **認証**: 不要
- **概要**: 楽曲名順フォルダマスタを `sort_order` 昇順で返します。`GET /internal/master` の `name_folders` と同じ一覧です。
- **レスポンス**: 200 OK。データがない場合は `{"name_folders": []}` を返します。

```json
{
  "name_folders": [
    { "code": "ABCD", "name": "ABCD", "sort_order": 1 },
    { "code": "EFGH", "name": "EFGH", "sort_order": 2 }
  ]
}
```

**NameFolderDTO**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `code` | string | 大文字の固定識別コード。内部数値IDは公開しない |
| `name` | string | 表示名 |
| `sort_order` | int | 表示順（1〜17） |

コードと表示名は、表示順に以下の17件です。

| code | name |
| ---- | ---- |
| A | あ行 |
| KA | か行 |
| SA | さ行 |
| TA | た行 |
| NA | な行 |
| HA | は行 |
| MA | ま行 |
| YA | や行 |
| RA | ら行 |
| WA | わ行 |
| ABCD | ABCD |
| EFGH | EFGH |
| IJKL | IJKL |
| MNOP | MNOP |
| QRST | QRST |
| UVWXYZ | UVWXYZ |
| NUMBER | 数字 |

通常楽曲と WORLD'S END 楽曲は必ず1つのフォルダに所属し、楽曲レスポンスでは `name_folder_code` を返します。この項目は読み取り専用で、楽曲の登録・更新リクエストには含めません。所属は楽曲の登録時と `title` / `reading` の変更時に自動判定し、楽曲収集バッチによる更新時も同期します。DBの初期値は「数字」フォルダです。既存楽曲の初回設定も通常の楽曲収集バッチで行い、読み・曲名が変わらない楽曲も正しい所属へ更新します。`reading` の前後空白を除去した結果が空なら `title` を使い、選んだ文字列の前後空白を除去して NFKC 正規化した先頭文字で判定します。API 起動時に既存楽曲の所属を補完しません。

### GET `/internal/master/genres`

- **認証**: 不要
- **概要**: `/internal/master` の `genres` を単独で取得します。フロントエンドが内部マスタ全体に依存せず、ジャンル一覧だけを分離取得するためのエンドポイントです。ゲームの正規表示順（`sort_order` 昇順）で返します。
- **レスポンス**: 200 OK。データがない場合は `{"genres": []}` を返します。

```json
{
  "genres": [
    { "id": 1, "name": "POPS & ANIME", "short_name": "P&A" },
    { "id": 2, "name": "niconico", "short_name": "nico" },
    { "id": 3, "name": "東方Project", "short_name": "東方" }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `genres` | GenreDTO[] | ジャンル一覧（表示順）。GenreDTO は `GET /internal/master` と同一 |

- **主なエラー**:
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/master/versions`

- **認証**: 不要
- **概要**: `/internal/master` の `versions` を単独で取得します。フロントエンドが内部マスタ全体に依存せず、バージョン一覧だけを分離取得するためのエンドポイントです。取得時点で稼働開始済みのバージョンのみを返します。稼働開始は稼働日の日本時間7:00です（[日付の切り替わり](chunithm_specs/date_boundary.md)）。フロントエンドの「今日」とスコア履歴のバージョン境界も、同じ7:00を使ってください。
- **レスポンス**: 200 OK。レスポンス形式は後述の `GET /v1/master/versions` と同一です。

- **主なエラー**:
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/internal/master/honor-types`

- **認証**: 不要
- **概要**: `/internal/master` の `honor_types` を単独で取得します。管理者向け称号CRUDの `type_name` 入力候補として利用します。
- **レスポンス**: 200 OK

```json
{
  "honor_types": [
    { "id": 1, "name": "normal" },
    { "id": 2, "name": "copper" },
    { "id": 3, "name": "silver" }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `honor_types` | MasterItemDTO[] | 称号タイプ一覧（ID昇順） |

- **主なエラー**:
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

---

## 公開API `/v1`

公開APIはAPIトークン認証を使用します。トークンは `Authorization: Bearer <token>` ヘッダーで送信してください。

各エンドポイントの「非公開ユーザーは本人または承認済みフレンドが参照できます」は、`public_only=false` のトークンでの扱いです。`public_only=true` のトークンでは、本人やフレンドであっても非公開ユーザーを参照できず、未認証と同じ404になります（`POST /internal/auth/api-tokens` を参照）。

### GET `/v1/master/versions`
- **認証**: APIトークン必須
- **概要**: バージョン一覧をリリース日昇順で返します。クライアントがバージョン辞書だけを独立取得する用途を想定しており、`id` は含みません。取得時点で稼働開始済みのバージョンのみを返します。稼働開始は稼働日の日本時間7:00です（[日付の切り替わり](chunithm_specs/date_boundary.md)）。
- **レスポンス**: 200 OK

```json
{
  "versions": [
    { "name": "CHUNITHM", "short_name": "ORI", "released_at": "2015-07-16" },
    { "name": "CHUNITHM PLUS", "short_name": "ORI+", "released_at": "2016-02-04" },
    { "name": "CHUNITHM AIR", "short_name": "AIR", "released_at": "2016-08-25" }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `versions` | VersionSummaryDTO[] | バージョン一覧（取得時点で稼働開始済みのバージョンをリリース日昇順。稼働開始は稼働日の日本時間7:00） |

**VersionSummaryDTO**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `name` | string | バージョン名称 |
| `short_name` | string | 表示幅を抑えるための超ショート名（例: `CRY+`） |
| `released_at` | string | リリース日 |

- **主なエラー**:
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/v1/songs`
- **認証**: APIトークン必須
- **概要**: WORLD'S END以外の全楽曲を取得します（削除済み楽曲は除外）。
- **レスポンス**: 200 OK

```json
{
  "songs": [
    {
      "id": "0000000000000001",
      "title": "楽曲名",
      "reading": "ガッキョクメイ",
      "name_folder_code": "NUMBER",
      "artist": "アーティスト名",
      "genre": "ジャンル名",
      "bpm": 180,
      "release": "2024-01-15",
      "jacket": "jacket_001.png",
      "official_idx": "123",
      "maxop": 86.25,
      "is_maxop_unknown": false,
      "op_target_difficulty": "MASTER",
      "is_new": true,
      "charts": {
        "MASTER": {
          "const": 14.5,
          "is_const_unknown": false,
          "notes": 1500,
          "notes_designer": "譜面作者A"
        },
        "BASIC": {
          "const": 8.5,
          "is_const_unknown": false,
          "notes": 450,
          "notes_designer": "譜面作者B"
        }
      }
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `songs` | array | 楽曲オブジェクトの配列 |
| `songs[].id` | string | 楽曲の識別ID（16桁） |
| `songs[].title` | string | 楽曲名 |
| `songs[].reading` | string\|null | 楽曲名の読み |
| `songs[].name_folder_code` | string | 楽曲名順フォルダのコード |
| `songs[].artist` | string | アーティスト名 |
| `songs[].genre` | string\|null | ジャンル名 |
| `songs[].bpm` | number\|null | BPM |
| `songs[].release` | string\|null | リリース日（YYYY-MM-DD形式） |
| `songs[].jacket` | string\|null | ジャケット画像ファイル名 |
| `songs[].official_idx` | string | 公式インデックス |
| `songs[].maxop` | number | その曲の全譜面のうち最も定数が高い譜面で理論値(AJC)を取ったときのOP値 |
| `songs[].is_maxop_unknown` | bool | `maxop` が暫定値である可能性があるかどうか。MASTERまたはULTIMAの譜面定数が未確定（`is_const_unknown=true`）の場合に`true` |
| `songs[].op_target_difficulty` | string\|null | `maxop` の算出対象となった譜面の難易度。譜面が存在しない場合は `null` |
| `songs[].is_new` | boolean | 最新の2週間ごとの更新で追加された楽曲かどうか。レーティングの新曲枠の判定には使いません |
| `songs[].charts` | Map<string, ChartDTO> | 譜面情報のマップ。キーはBASIC, ADVANCED, EXPERT, MASTER, ULTIMA（大文字）の順序で固定されます。譜面が存在しない難易度はnullとなります |
| `songs[].charts[key].const` | number | 譜面定数（小数点以下1桁表記） |
| `songs[].charts[key].is_const_unknown` | boolean | 定数が推定値の場合true |
| `songs[].charts[key].notes` | number\|null | ノーツ数 |
| `songs[].charts[key].notes_designer` | string\|null | 譜面製作者名 |

- **主なエラー**:
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### PUT `/v1/songs`
- **認証**: APIトークン必須
- **権限**: `read_write` APIトークンかつEDITORまたはADMIN権限が必要（`read`トークンは利用不可）
- **概要**: 通常楽曲（WORLD'S ENDを除く）の楽曲情報と譜面情報を一括更新します。既存データの修正専用で、新規追加・削除は行いません。
- **リクエスト**: JSON配列。形式は PUT `/internal/songs` と同じですが、`wiki_page_title` と `create_ultima` は指定できません（指定すると `bad_request`）。v1 API での更新時、Wikiのページタイトルは既存値が維持されます。`is_new` を省略またはnullにした場合も既存値が維持されます。

```json
[
  {
    "id": "0123456789abcdef",
    "title": "楽曲タイトル",
    "reading": "ガッキョクタイトル",
    "artist": "アーティスト名",
    "genre": "POPS & ANIME",
    "bpm": 180,
    "released_at": "2024-01-01",
    "jacket": "jacket_img_name",
    "charts": {
      "MASTER": {
        "const": 14.5,
        "is_const_unknown": false,
        "notes": 1234,
        "notes_designer": "譜面作者A"
      }
    }
  }
]
```

- **レスポンス**: 204 No Content（成功時）
- **主なエラー**:
  - 400 Bad Request (`bad_request`): リクエスト形式不正（JSONパースエラー）
  - 400 Bad Request (`validation_failed`): バリデーションエラー
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 403 Forbidden (`forbidden`): 権限不足（`read`トークンまたはPLAYER権限ではアクセス不可）
  - 404 Not Found (`song_not_found`): 指定した `id` の通常楽曲が存在しない
  - 404 Not Found (`chart_not_found`): 指定した難易度の譜面が存在しない
  - 422 Unprocessable Entity (`validation_failed`): `id` の重複、存在しないジャンル名・難易度名
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### PATCH `/v1/songs/chart-constant`
- **認証**: APIトークン必須
- **権限**: `read_write` APIトークンかつEDITORまたはADMIN権限が必要（`read`トークンは利用不可）
- **概要**: 通常楽曲の既存譜面について、公式ID、難易度名の先頭3文字を指定し、譜面定数と定数不明状態（`is_const_unknown`）を更新します。定数が確定した場合は `is_const_unknown: false`、確定済みの定数を未確定に戻す場合（例: 算出元データの取り消し）は `is_const_unknown: true` と暫定の譜面定数を送ります。

```json
{
  "official_idx": "1234567890",
  "difficulty": "MAS",
  "const": 14.7,
  "is_const_unknown": false
}
```

| フィールド | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `official_idx` | string | ✅ | 公式ID（最大10文字） |
| `difficulty` | string | ✅ | 難易度名の先頭3文字。`BAS` / `ADV` / `EXP` / `MAS` / `ULT`（大文字・小文字を区別しない） |
| `const` | number | ✅ | 譜面定数（1.0～16.0、小数第1位まで）。`is_const_unknown` が `true` の場合は暫定値として保存します |
| `is_const_unknown` | boolean | ✅ | 定数不明状態。`false` で確定、`true` で未確定として保存します |

- **公式レベルとの整合**: `const` は対象譜面の公式表示レベル帯に収まる必要があります。10以上は "15" なら 15.0〜15.4、"15+" なら 15.5〜15.9、10未満は "9" なら 9.0、"9+" なら 9.5 だけです。公式表示レベルは現在保存されている譜面定数から判定します（楽曲バッチが新規譜面・大型更新時に公式レベル帯へ揃えるため）。
- **レスポンス**: 200 OK（成功時）。更新後の楽曲オブジェクトを返します。
- **主なエラー**:
  - 400 Bad Request (`bad_request`): JSON形式またはContent-Typeが不正
  - 400 Bad Request (`validation_failed`): 必須項目、文字数などが不正
  - 400 Bad Request (`invalid_difficulty`): 難易度が不正
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 403 Forbidden (`forbidden`): 権限不足
  - 404 Not Found (`song_not_found`): 公式IDに対応する通常楽曲が存在しない
  - 404 Not Found (`chart_not_found`): 対象難易度の譜面が存在しない
  - 422 Unprocessable Entity (`validation_failed`): 譜面定数の範囲または刻みが不正
  - 422 Unprocessable Entity (`chart_constant_out_of_level`): 譜面定数が公式表示レベル帯から外れている

### GET `/v1/worldsend-songs`
- **認証**: APIトークン必須
- **概要**: 全 WORLD'S END 楽曲を取得します（削除済み楽曲は除外）。WORLD'S END は1曲1譜面が保証されています。
- **レスポンス**: 200 OK

```json
{
  "songs": [
    {
      "id": "0123456789abcdef",
      "title": "楽曲名",
      "reading": "ガッキョクメイ",
      "name_folder_code": "NUMBER",
      "artist": "アーティスト名",
      "genre": "ジャンル名",
      "bpm": 180,
      "release": "2024-01-15",
      "jacket": "https://example.com/jacket.png",
      "official_idx": "123",
      "is_new": true,
      "charts": {
        "WORLDSEND": {
          "attribute": "狂",
          "level_star": 5,
          "notes": 2000
        }
      }
    }
  ]
}
```

**WorldsendSongDTO フィールド**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | 楽曲ID |
| `title` | string | 楽曲名 |
| `reading` | string \| null | 楽曲名の読み |
| `name_folder_code` | string | 楽曲名順フォルダのコード |
| `artist` | string | アーティスト名 |
| `genre` | string \| null | ジャンル名（IDではなく名称） |
| `bpm` | int \| null | BPM |
| `release` | string \| null | リリース日（YYYY-MM-DD形式） |
| `jacket` | string \| null | ジャケット画像URL |
| `official_idx` | string | 公式インデックス |
| `is_new` | bool | 最新の2週間ごとの更新で追加された楽曲かどうか |
| `charts` | Map<string, WorldsendChartDTO> | 譜面情報のマップ。キーは "WORLDSEND" 固定（1曲1譜面） |

**WorldsendChartDTO**:

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `attribute` | string \| null | WORLD'S END 属性（光、蔵、改、狂、etc.） |
| `level_star` | int \| null | WORLD'S END レベル（1～5） |
| `notes` | int \| null | ノーツ数 |
| `notes_designer` | string \| null | 譜面製作者名 |

- **主なエラー**:
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/v1/worldsend-songs/:id`
- **認証**: APIトークン必須
- **パスパラメータ**: `id` - 楽曲ID
- **概要**: 指定されたIDの WORLD'S END 楽曲を譜面情報付きで取得します。
- **レスポンス**: 200 OK

```json
{
  "id": "0123456789abcdef",
  "title": "楽曲名",
  "artist": "アーティスト名",
  "genre": "ジャンル名",
  "bpm": 180,
  "release": "2024-01-15",
  "jacket": "https://example.com/jacket.png",
  "official_idx": "123",
  "charts": {
    "WORLDSEND": {
      "attribute": "狂",
      "level_star": 5,
      "notes": 2000
    }
  }
}
```

- **主なエラー**:
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/v1/songs/:id`
- **認証**: APIトークン必須
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | 楽曲ID |

- **概要**: 指定楽曲の詳細を取得します。
- **レスポンス**: 200 OK

```json
{
  "id": "0000000000000001",
  "title": "楽曲名",
  "artist": "アーティスト名",
  "genre": "ジャンル名",
  "bpm": 180,
  "release": "2024-01-15T00:00:00Z",
  "jacket": "https://example.com/jacket.png",
  "official_idx": "123",
  "maxop": 86.25,
  "is_maxop_unknown": false,
  "charts": {
    "MASTER": {
      "const": 14.5,
      "is_const_unknown": false,
      "notes": 1500
    }
  }
}
```

- **主なエラー**:
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/v1/songs/:id/stats/:difficulty`
- **認証**: APIトークン必須
- **概要**: 指定楽曲の特定難易度のレーティング帯別統計を取得します。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | 楽曲ID |
| `difficulty` | string | 難易度名（小文字）: `basic`, `advanced`, `expert`, `master`, `ultima`, `worldsend` |

- **レスポンス**: 200 OK

レスポンス形式は GET `/internal/songs/:id/stats/:difficulty` と同様です。

- **主なエラー**:
  - 400 Bad Request (`invalid_difficulty`): 無効な難易度パラメータ
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 404 Not Found (`song_not_found`): 楽曲が見つからない
  - 404 Not Found (`chart_not_found`): 指定された難易度の譜面が存在しない
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/v1/songs/:id/score-history/:difficulty`
- **認証**: APIトークン必須
- **概要**: 指定楽曲の指定難易度のスコア履歴を取得します。各譜面の現行ベストと過去のベストを新しい順で返します。非公開ユーザーは本人または承認済みフレンドが参照できます。
- **制限**: 履歴は譜面ごとに最大50件で、レスポンス先頭の現行ベストを含めると最大51件です。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | 楽曲ID |
| `difficulty` | string | 難易度名（小文字）: `expert`, `master`, `ultima` |

- **クエリパラメータ**:

| パラメータ | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `username` | string | ✓ | 対象ユーザー名 |

- **レスポンス**: 200 OK

```json
{
  "entries": [
    {
      "score": 1009000,
      "clear_lamp": "ABSOLUTE",
      "combo_lamp": "ALL JUSTICE",
      "full_chain": "FULL CHAIN GOLD",
      "updated_at": "2026-04-27T12:34:56Z"
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `entries` | array | スコア履歴エントリの配列（新しい順） |
| `entries[].score` | number | スコア |
| `entries[].clear_lamp` | string \| null | クリアランプ名称。未設定または解決できない場合は `null` |
| `entries[].combo_lamp` | string \| null | コンボランプ名称。未設定または解決できない場合は `null` |
| `entries[].full_chain` | string \| null | フルチェイン名称。未設定または解決できない場合は `null` |
| `entries[].updated_at` | string | 更新日時（ISO8601） |

- **主なエラー**:
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 400 Bad Request (`validation_failed`): `username` 未指定
  - 400 Bad Request (`invalid_difficulty`): 難易度名として解釈できない値、または WORLD'S END
  - 400 Bad Request (`score_history_unsupported_difficulty`): 指定された難易度が `expert`, `master`, `ultima` 以外
  - 422 Unprocessable Entity (`validation_failed`): `id` の形式が不正
  - 404 Not Found (`song_not_found`): 楽曲が存在しない、削除済み、または通常楽曲ではない
  - 404 Not Found (`score_history_not_found`): スコア履歴が存在しない（未プレイ）
  - 404 Not Found (`user_not_found`): ユーザーが存在しない、または非公開設定で閲覧できない

### GET `/v1/worldsend-songs/:id/score-history`
- **認証**: APIトークン必須
- **概要**: 指定WORLD'S END楽曲のスコア履歴を取得します。非公開ユーザーは本人または承認済みフレンドが参照できます。
- **制限**: 履歴は譜面ごとに最大50件で、レスポンス先頭の現行ベストを含めると最大51件です。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | WORLD'S END楽曲ID |

- **クエリパラメータ**:

| パラメータ | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `username` | string | ✓ | 対象ユーザー名 |

- **レスポンス**: 200 OK（スキーマは通常譜面のスコア履歴と同一）
- **主なエラー**:
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 400 Bad Request (`validation_failed`): `username` 未指定
  - 422 Unprocessable Entity (`validation_failed`): `id` の形式が不正
  - 404 Not Found (`song_not_found`): 楽曲が存在しない、削除済み、またはWORLD'S END楽曲ではない
  - 404 Not Found (`score_history_not_found`): スコア履歴が存在しない（未プレイ）
  - 404 Not Found (`user_not_found`): ユーザーが存在しない、または非公開設定で閲覧できない

### GET `/v1/users/:username/rating-op-history`
- **認証**: APIトークン必須
- **概要**: CHUNITHM-NETから取得した公式RATING・公式OVER POWER・公式OP%の履歴を、現在値を先頭に新しい順で返します。公開ユーザーは有効なAPIトークンで参照でき、非公開ユーザーは本人または承認済みフレンドが参照できます。
- **制限**: 履歴はプレイヤーごとに最大500件で、レスポンス先頭の現行値を含めると最大501件です。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `username` | string | 対象ユーザー名 |

- **レスポンス**: 200 OK（スキーマはinternal APIの公式RATING・公式OVER POWER・公式OP%履歴と同一）
- **主なエラー**:
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 404 Not Found (`player_metric_history_not_found`): プレイヤー未連携などにより履歴が存在しない
  - 404 Not Found (`user_not_found`): ユーザーが存在しない、または非公開設定で閲覧できない

### GET `/v1/users/:username/rating`
- **認証**: APIトークン必須
- **概要**: 指定されたユーザーの計算RATINGとレーティング枠だけを返す軽量APIです。レスポンスに `standard`、`worldsend`、`course` は含みません。非公開設定のユーザーは本人または承認済みフレンド以外 404 を返します。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `username` | string | 対象ユーザー名 |

- **レスポンス**: 200 OK

```json
{
  "rating": 17.1234,
  "best_average": 17.2345,
  "new_average": 16.9567,
  "best": [],
  "best_candidate": [],
  "new": [],
  "new_candidate": [],
  "meta": {
    "updated_at": "2026-08-27T12:34:56+09:00"
  }
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `rating` | number \| null | BEST枠とNEW枠から計算したプレイヤーRATING |
| `best_average` | number \| null | BEST枠の平均RATING |
| `new_average` | number \| null | NEW枠の平均RATING |
| `best` | array | ベスト枠レコード |
| `best_candidate` | array | ベスト候補枠レコード |
| `new` | array | 新曲枠レコード |
| `new_candidate` | array | 新曲候補枠レコード |
| `meta.updated_at` | string \| null | レーティング枠レコードの最終更新日時。対象レコードがなければプレイヤー更新日時、プレイヤー未連携なら `null` |

各レコード要素は GET `/v1/users/:username` の `best` / `best_candidate` / `new` / `new_candidate` と同じ形式です。プレイヤー未連携時はRATINGと平均値が `null`、各配列が空になります。

- **主なエラー**:
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 404 Not Found (`user_not_found`): ユーザーが存在しない、または非公開設定で閲覧できない

### GET `/v1/users/:username`
- **クラスエンブレム**: `player.class_emblem` / `player.class_emblem_base` はマスタ名（`"1"`〜`"5"`、`"inf"`）を文字列で返します。未設定または解決できない場合は `null` です。互換性のため `player.class_emblem_id` / `player.class_emblem_base_id` も数値または `null` で返します。
- **ポゼッション**: `player.possession` はポゼッション名（`"normal"` / `"silver"` / `"gold"` / `"platina"` / `"rainbow"` / `"kiwami"`）を文字列で返します。互換性のため `player.possession_id`（1: normal、2: silver、3: gold、4: platina、5: rainbow、6: kiwami）も返します。新規利用では名称のフィールドを参照してください。
- **認証**: APIトークン必須
- **概要**: 指定されたユーザーのプロファイルとスコアレコードを取得します。非公開設定のユーザーは本人（APIトークンの所有者）または承認済みフレンド以外 404 を返します。プレイヤー未連携の場合は `200 OK` で `player` と `records` が `null` になります。
- `player.rating` は保存済みスコアから算出した `calculated_player_rating` です。入力データの公式RATINGではありません。
- `player.official_overpower` と `player.official_overpower_percent` はCHUNITHM-NETから取得した公式OP・公式OP%です。公式OP%の記録開始前は `null` になります。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `username` | string | ユーザー名 |

- **レスポンス**: `records.standard` と `records.worldsend` に未プレイ譜面を、`records.course` に未プレイコースを常に補完して 200 OK を返します。未プレイ補完データは `is_played=false` となり、`updated_at` / `clear_lamp` は `null` になります。

```json
{
  "username": "sample_user",
  "player": {
    "name": "プレイヤー名",
    "level": 50,
    "rating": 16.50,
    "class_emblem_id": 3,
    "class_emblem_base_id": 1,
    "class_emblem": "3",
    "class_emblem_base": "1",
    "possession_id": 5,
    "possession": "rainbow",
    "last_played_at": "2024-12-01T15:30:00Z",
    "overpower_value": 1234.56,
    "overpower_percent": 98.76,
    "official_overpower": 1230.12,
    "official_overpower_percent": 98.72,
    "honors": [
      {
        "slot": 1,
        "name": "称号名",
        "type_name": "gold",
        "image_url": "https://example.com/honor.png"
      }
    ],
    "created_at": "2024-01-01T00:00:00Z",
    "updated_at": "2024-12-20T10:00:00Z"
  },
  "records": {
    "updated_at": "2024-12-20T10:00:00Z",
    "best": [
      {
        "updated_at": "2024-12-20T10:00:00Z",
        "difficulty": "MASTER",
        "id": "0000000000000001",
        "title": "楽曲名",
        "artist": "アーティスト名",
        "const": 14.5,
        "is_const_unknown": false,
        "score": 1009500,
        "rating": 17.14,
        "overpower": 5.67,
        "overpower_percent": 98.2857,
        "img": "https://example.com/jacket.png",
        "clear_lamp": "CLEAR",
        "combo_lamp": "FULL COMBO",
        "full_chain": null,
        "slot": "best"
      }
    ],
    "best_candidate": [],
    "new": [],
    "new_candidate": [],
    "standard": [],
    "worldsend": [],
    "course": []
  },
  "updated_at": "2024-12-20T10:00:00Z"
}
```

#### プレイヤー未連携時のレスポンス例

```json
{
  "username": "sample_user",
  "player": null,
  "records": null,
  "updated_at": null
}
```

- **主なエラー**:
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 404 Not Found (`user_not_found`): ユーザーが見つからない（非公開ユーザー含む）
  - 429 Too Many Requests (`too_many_requests`): レート制限超過、または重い参照処理の同時実行数の上限超過
  - 500 Internal Server Error (`internal_error`): サーバー内部エラー

### GET `/v1/courses`
- **認証**: APIトークン必須
- **概要**: 有効なコースマスタ一覧を取得します。識別子 `id` は内部APIと同じ外部識別子です。各コースに `tracks` を含み、未設定の場合は `[]` です。
- **レスポンス**: 200 OK

```json
{
  "courses": [
    {
      "id": "0123456789abcdef",
      "idx": "50020",
      "name": "CLASS I COURSE",
      "class": "1",
      "tracks": []
    }
  ]
}
```

### GET `/v1/courses/:id`
- **認証**: APIトークン必須
- **概要**: 有効なコースマスタ1件を取得します。`tracks` と、各トラックの現在の候補 `candidates` を含みます。`tracks` が未設定の場合は `[]` です。
- **主なエラー**:
  - 404 Not Found (`not_found`): コースが存在しない、または削除済み

### GET `/v1/courses/:id/score-history`
- **認証**: APIトークン必須
- **概要**: 指定コースのスコア履歴を取得します。現行ベストを先頭に、過去のベストを新しい順で返します。非公開ユーザーは本人または承認済みフレンドが参照できます。
- **制限**: 履歴はコースごとに最大50件で、レスポンス先頭の現行ベストを含めると最大51件です。履歴はスコア登録でコースの成績（スコア・クリア状態・コンボランプ）が変化したときだけ追加されます。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | コースID |

- **クエリパラメータ**:

| パラメータ | 型 | 必須 | 説明 |
| ---------- | -- | ---- | ---- |
| `username` | string | ✓ | 対象ユーザー名 |

- **レスポンス**: 200 OK

```json
{
  "entries": [
    {
      "score": 3010000,
      "is_clear": true,
      "combo_lamp": "ALL JUSTICE",
      "updated_at": "2026-11-01T12:34:56Z"
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `entries` | array | スコア履歴エントリの配列（先頭が現行ベスト、以降は新しい順） |
| `entries[].score` | number | スコア（0〜3,030,000） |
| `entries[].is_clear` | boolean | クリアしたかどうか |
| `entries[].combo_lamp` | string \| null | コンボランプ名称。未設定または解決できない場合は `null` |
| `entries[].updated_at` | string | 更新日時（ISO8601） |

- **主なエラー**:
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 400 Bad Request (`validation_failed`): `username` 未指定
  - 422 Unprocessable Entity (`validation_failed`): `id` の形式が不正
  - 404 Not Found (`not_found`): コースが存在しない、または削除済み
  - 404 Not Found (`score_history_not_found`): スコア履歴が存在しない（未プレイ、またはプレイヤー未連携）
  - 404 Not Found (`user_not_found`): ユーザーが存在しない、または非公開設定で閲覧できない

### GET `/v1/courses/:id/stats`
- **認証**: APIトークン必須
- **概要**: 指定コースのプレイヤー統計を、ベスト枠平均レーティング帯ごとに取得します。
- **パスパラメータ**:

| パラメータ | 型 | 説明 |
| ---------- | -- | ---- |
| `id` | string | コースID |

- **レスポンス**: 200 OK。形式は GET `/internal/courses/:id/stats` と同一です。
- **主なエラー**:
  - 401 Unauthorized (`missing_token`): APIトークン未指定
  - 401 Unauthorized (`invalid_token`): 無効なAPIトークン
  - 422 Unprocessable Entity (`validation_failed`): `id` の形式が不正
  - 404 Not Found (`not_found`): コースが存在しない、または削除済み

### POST `/v1/courses`
- **認証**: `read_write` APIトークンかつADMIN以上
- **概要**: コースを追加します。`class` の `6` は `inf` に正規化します。
- **リクエストボディ**:

```json
{
  "idx": "50020",
  "name": "CLASS I COURSE",
  "class": "1"
}
```

| フィールド | 型 | 必須 | バリデーション |
| ---------- | -- | ---- | -------------- |
| `idx` | string | ✓ | 公式インデックス。最大32文字。前後空白除去後に空不可。既存値と重複不可 |
| `name` | string | ✓ | コース名。最大255文字。前後空白除去後に空不可 |
| `class` | string | ✓ | コースクラス。`1`〜`5` / `inf` / `extra`。最大16文字 |

- **レスポンス**: 201 Created。`id` / `idx` / `name` / `class` を含むメタデータのみのコースオブジェクトを返します。作成レスポンスには `tracks` を含めません。
- **主なエラー**:
  - 400 Bad Request (`bad_request`): JSON不正、未知のフィールド
  - 401 Unauthorized: APIトークン未指定または無効
  - 403 Forbidden (`forbidden`): `read` トークン、またはADMIN権限なし
  - 409 Conflict (`duplicate_official_idx`): `idx` 重複
  - 422 Unprocessable Entity (`validation_failed`): 入力不正、または未知の `class`

### PUT `/v1/courses/:id`
- **認証**: `read_write` APIトークンかつEDITOR以上
- **概要**: コース名称とクラスを更新します。`id` は文字列の外部識別子です。`idx` は変更できません。`class` の `6` は `inf` に正規化します。
- **リクエストボディ**: `{ "name": "CLASS I COURSE", "class": "1" }`。両方必須で、制約は作成時と同じです。
- **並行更新**: 同じコースの編集・削除・復元は行ロックの取得順に処理します。名称・クラスの編集は削除状態を保持します。削除済みのコースも編集できます。
- **レスポンス**: 200 OK。`id` / `idx` / `name` / `class` を含むメタデータのみのコースオブジェクトを返します。更新レスポンスには `tracks` を含めません。
- **主なエラー**:
  - 400 Bad Request (`bad_request`): JSON不正、未知のフィールド（`idx` を含む）
  - 401 Unauthorized: APIトークン未指定または無効
  - 403 Forbidden (`forbidden`): `read` トークン、またはEDITOR以上の権限なし
  - 404 Not Found (`not_found`): コースが存在しない
  - 422 Unprocessable Entity (`validation_failed`): 入力や `id` の形式が不正、または未知の `class`

### PUT `/v1/courses/:id/tracks`
- **認証**: `read_write` APIトークンかつEDITOR以上
- **概要**: コースの3トラックを一括で置き換えます。`id` はコースの外部識別子です。
- **リクエストボディ**: `{ "tracks": [ ... ] }`。トラック定義は [内部APIのトラック更新](#put-internalcoursesidtracks) と同一です。3要素を指定し、`track_no` の `1`〜`3` をそれぞれ1回ずつ含めます。`tracks: []` でトラック設定をクリアします。
- **レスポンス**: 204 No Content
- **主なエラー**:
  - 400 Bad Request (`bad_request`): JSON構文不正、または未知のフィールド
  - 401 Unauthorized: APIトークン未指定または無効
  - 403 Forbidden (`forbidden`): `read` トークン、またはEDITOR以上の権限なし
  - 404 Not Found (`not_found`): コースが存在しない、または論理削除済み
  - 422 Unprocessable Entity (`validation_failed`): `id`、`tracks`、トラック定義、譜面、またはジャンルが不正

### GET `/v1/users/:username/records/courses`
- **認証**: APIトークン必須
- **概要**: 未プレイコースを常に補完した対象ユーザーのコースレコード一覧を取得します。非公開ユーザーは本人または承認済みフレンド以外 404 です。
- **レスポンス**: 200 OK

```json
{
  "updated_at": "2026-07-14T10:00:00Z",
  "courses": [
    {
      "id": "0123456789abcdef",
      "idx": "50020",
      "name": "CLASS I COURSE",
      "class": "1",
      "is_played": true,
      "score": 3029000,
      "is_clear": true,
      "combo_lamp": "FULL COMBO",
      "updated_at": "2026-07-10T08:00:00Z"
    }
  ]
}
```

---

## chunirec互換API `/compat/chunirec/2.0`

chunirec互換APIはchunirec APIとの互換性を持つエンドポイントです。認証方法と、`public_only` トークンでの非公開ユーザーの扱いは`/v1`と同様です。  
なお、楽曲IDにはChuniSupportのIDを使用します。chunirecの楽曲IDとは異なるため、他のchunirec互換APIから取得した楽曲IDを使用してください。

メンテナンス中の利用制限でも既存の互換エラー形式を維持し、文字列の `maintenance_mode` はレスポンス本文へ含めません。本文とヘッダーは「互換APIのメンテナンス応答」を参照してください。

### GET `/compat/chunirec/2.0/music/showall`
- **認証**: APIトークン必須
- **概要**: WORLD'S END以外の全楽曲をchunirec互換形式で取得します（削除済み楽曲は除外）。
- **レスポンス**: 200 OK

```json
[
  {
    "meta": {
      "id": "0000000000000001",
      "title": "楽曲名",
      "genre": "POPS&ANIME",
      "artist": "アーティスト名",
      "release": "2015-07-16",
      "bpm": 180.0
    },
    "data": {
      "MAS": {
        "level": 14.5,
        "const": 14.5,
        "maxcombo": 1234,
        "is_const_unknown": false
      },
      "BAS": {
        "level": 8.0,
        "const": 8.5,
        "maxcombo": 456,
        "is_const_unknown": false
      }
    }
  }
]
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `meta.id` | string | 楽曲の識別ID（16桁） |
| `meta.title` | string | 楽曲名 |
| `meta.genre` | string\|null | ジャンル名（`POPS & ANIME`は`POPS&ANIME`に変換） |
| `meta.artist` | string | アーティスト名 |
| `meta.release` | string\|null | リリース日（YYYY-MM-DD形式） |
| `meta.bpm` | number\|null | BPM |
| `data.BAS` | object\|null | BASIC譜面データ |
| `data.ADV` | object\|null | ADVANCED譜面データ |
| `data.EXP` | object\|null | EXPERT譜面データ |
| `data.MAS` | object\|null | MASTER譜面データ |
| `data.ULT` | object\|null | ULTIMA譜面データ |
| `data.*.level` | number | 表記レベル（.0または.5） |
| `data.*.const` | number | 譜面定数 |
| `data.*.maxcombo` | number\|null | ノーツ数 |
| `data.*.is_const_unknown` | boolean | 定数が推定値の場合true |

- **主なエラー**:
  - 403 Forbidden: APIトークン未指定・無効
  - 503 Service Unavailable: サーバー内部エラー（互換仕様により503へ変換）

### GET `/compat/chunirec/2.0/music/show`
- **認証**: APIトークン必須
- **概要**: 指定された1楽曲のchunirec互換形式の情報を取得します（WORLD'S END除く）。
- **クエリパラメータ**:
  - `id` (string, required): 楽曲のDisplay ID（16桁）
- **レスポンス**: 200 OK

```json
{
  "meta": {
    "id": "0000000000000001",
    "title": "楽曲名",
    "genre": "POPS&ANIME",
    "artist": "アーティスト名",
    "release": "2015-07-16",
    "bpm": 180.0
  },
  "data": {
    "MAS": {
      "level": 14.5,
      "const": 14.5,
      "maxcombo": 1234,
      "is_const_unknown": false
    },
    "BAS": {
      "level": 8.0,
      "const": 8.5,
      "maxcombo": 456,
      "is_const_unknown": false
    }
  }
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `meta.id` | string | 楽曲の識別ID（16桁） |
| `meta.title` | string | 楽曲名 |
| `meta.genre` | string\|null | ジャンル名（`POPS & ANIME`は`POPS&ANIME`に変換） |
| `meta.artist` | string | アーティスト名 |
| `meta.release` | string\|null | リリース日（YYYY-MM-DD形式） |
| `meta.bpm` | number\|null | BPM |
| `data.BAS` | object\|null | BASIC譜面データ |
| `data.ADV` | object\|null | ADVANCED譜面データ |
| `data.EXP` | object\|null | EXPERT譜面データ |
| `data.MAS` | object\|null | MASTER譜面データ |
| `data.ULT` | object\|null | ULTIMA譜面データ |
| `data.*.level` | number | 表記レベル（.0または.5） |
| `data.*.const` | number | 譜面定数 |
| `data.*.maxcombo` | number\|null | ノーツ数 |
| `data.*.is_const_unknown` | boolean | 定数が推定値の場合true |

- **主なエラー**:
  - 404 Not Found: 指定されたIDの楽曲が見つからない
  - 403 Forbidden: APIトークン未指定・無効
  - 503 Service Unavailable: クエリパラメータ`id`が未指定・形式不正、またはサーバー内部エラー（互換仕様により503へ変換）

### GET `/compat/chunirec/2.0/records/showall`
- **認証**: APIトークン必須
- **概要**: 指定されたユーザーの通常譜面の全レコードをchunirec互換形式で取得します。未プレイ譜面とWORLD'S ENDは返しません。
- **クエリパラメータ**:
  - `user_name` (string, optional): 取得対象のユーザー名。未指定の場合はAPIトークン所有者のレコードを返します。
- **レスポンス**: 200 OK

```json
{
  "records": [
    {
      "id": "6a88218b1a936bd3",
      "diff": "EXP",
      "level": 10,
      "title": "B.B.K.K.B.K.K.",
      "const": 10,
      "score": 1003215,
      "rating": 11.32,
      "is_const_unknown": true,
      "is_clear": true,
      "is_fullcombo": false,
      "is_alljustice": false,
      "is_fullchain": false,
      "genre": "VARIETY",
      "updated_at": "1970-01-01T09:00:00+0900",
      "is_played": true
    }
  ]
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `records` | array | 通常譜面のプレイ済みレコード一覧 |
| `records[].id` | string | 楽曲の識別ID（16桁） |
| `records[].diff` | string | 難易度（`BAS`, `ADV`, `EXP`, `MAS`, `ULT`） |
| `records[].level` | number | 表記レベル（.0または.5） |
| `records[].title` | string | 楽曲名 |
| `records[].const` | number | 譜面定数 |
| `records[].score` | number | スコア |
| `records[].rating` | number | 単曲レーティング |
| `records[].is_const_unknown` | boolean | 定数が推定値の場合true |
| `records[].is_clear` | boolean | クリアランプが付いている場合true |
| `records[].is_fullcombo` | boolean | コンボランプがFULL COMBOまたはALL JUSTICEの場合true |
| `records[].is_alljustice` | boolean | コンボランプがALL JUSTICEの場合true |
| `records[].is_fullchain` | boolean | フルチェインランプが付いている場合true |
| `records[].genre` | string | ジャンル名（`POPS & ANIME`は`POPS&ANIME`に変換） |
| `records[].updated_at` | string | レコード更新日時（`YYYY-MM-DDTHH:mm:ss+0900`形式） |
| `records[].is_played` | boolean | 常にtrue |

- **主なエラー**:
  - 404 Not Found: ユーザーが見つからない（非公開ユーザー含む）
  - 429 Too Many Requests: レート制限超過、または重い参照処理の同時実行数の上限超過
  - 403 Forbidden: APIトークン未指定・無効
  - 503 Service Unavailable: サーバー内部エラー（互換仕様により503へ変換）

### GET `/compat/chunirec/2.0/records/profile`
- **認証**: APIトークン必須
- **概要**: 指定されたユーザーのプレイヤープロフィールをchunirec互換形式で取得します。
- **クエリパラメータ**:
  - `user_name` (string, optional): 取得対象のユーザー名。未指定の場合はAPIトークン所有者のプロフィールを返します。
- **レスポンス**: 200 OK

```json
{
  "user_id": 0,
  "player_name": "Ｕ＋ＦＦ３１",
  "title": "邪気眼",
  "title_rarity": "platinum",
  "level": 229,
  "rating": 17.23,
  "rating_max": 17.23,
  "classemblem": "inf",
  "classemblem_base": null,
  "is_joined_team": null,
  "updated_at": "2026-01-24T18:39:52+09:00"
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `user_id` | number | 内部ユーザーIDを公開しないため常に `0` |
| `player_name` | string | プレイヤー名 |
| `title` | string\|null | 1番目の称号（スロット1） |
| `title_rarity` | string\|null | 1番目の称号のレアリティ（normal, copper, silver, gold, platinum, rainbow等）。ChuniSupport内部では"platina"を"platinum"に変換 |
| `level` | number | プレイヤーレベル |
| `rating` | number\|null | 保存済みスコアから算出したレーティング（小数点以下2桁で切り捨てた数値） |
| `rating_max` | number\|null | 最大レーティング（現在はratingと同じ値） |
| `classemblem` | string\|null | クラスエンブレム（"1", "2", "3", "4", "5", "inf"） |
| `classemblem_base` | string\|null | クラスエンブレムベース（"1", "2", "3", "4", "5", "inf"） |
| `is_joined_team` | null | チーム参加状態（ChuniSupportでは保持しないため常にnull） |
| `updated_at` | string | プレイヤーデータの最終更新日時（RFC3339形式） |

- **主なエラー**:
  - 404 Not Found: ユーザーが見つからない（非公開ユーザーを含む）
  - 403 Forbidden: APIトークン未指定・無効
  - 503 Service Unavailable: サーバー内部エラー（互換仕様により503へ変換）

プレイヤー未連携ユーザーでは `200 OK` とJSONの `null` を返します。

### GET `/compat/chunirec/2.0/records/rating_data`
- **認証**: APIトークン必須
- **概要**: 指定されたユーザーのレーティング枠をchunirec互換形式で取得します。枠は `GET /v1/users/:username/rating` と同じです。
- **互換元との違い**: 現行の公式レーティングは「BEST枠30件＋新曲枠20件」のため、互換元のキーに `new`・`new_candidate` を追加しています。RECENT枠はないため、`recent` は既存クライアントでエラーが発生しないよう `value` を `null`、`entries` を `null` 10件で返します。
- **クエリパラメータ**:
  - `user_name` (string, optional): 取得対象のユーザー名。未指定の場合はAPIトークン所有者の枠を返します。
- **レスポンス**: 200 OK

```json
{
  "best": {
    "value": 17.1234,
    "entries": [
      {
        "id": "6a88218b1a936bd3",
        "diff": "MAS",
        "level": 14.5,
        "title": "楽曲名",
        "const": 14.7,
        "score": 1008000,
        "rating": 16.75,
        "is_const_unknown": false,
        "is_clear": true,
        "is_fullcombo": true,
        "is_alljustice": false,
        "is_fullchain": false,
        "genre": "POPS&ANIME",
        "updated_at": "2026-10-03T12:04:05+0900",
        "is_played": true
      },
      null
    ]
  },
  "recent": { "value": null, "entries": [null, null, null, null, null, null, null, null, null, null] },
  "best_candidate": { "entries": [] },
  "best_candidate_sss": { "entries": [] },
  "best_outside": { "entries": [] },
  "new": { "value": 16.5, "entries": [null] },
  "new_candidate": { "entries": [] }
}
```

例の `entries` は省略しています。実際の `best.entries` は30件、`new.entries` は20件で、件数に満たない分は `null` で埋めます。

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `best.value` | number\|null | BEST枠の平均RATING（プレイヤー未連携時は`null`） |
| `best.entries` | array | BEST枠のレコード。常に30件で、足りない分は`null` |
| `recent.value` | null | 常に`null`（現行の公式レーティングにRECENT枠はない） |
| `recent.entries` | array | 常に`null` 10件 |
| `best_candidate.entries` | array | BEST候補枠（SSS+を達成すればBEST枠の下限を上回る譜面）のレコード |
| `best_candidate_sss.entries` | array | BEST候補枠のうち、スコアがSSS（1,007,500）未満で、SSSを達成したときの単曲RATINGがBEST枠の下限を上回るレコード（同値は含まない） |
| `best_outside.entries` | array | `best_candidate.entries` と同じ内容（BEST候補枠はBEST枠外の譜面のため） |
| `new.value` | number\|null | 新曲枠の平均RATING（プレイヤー未連携時は`null`） |
| `new.entries` | array | 新曲枠のレコード。常に20件で、足りない分は`null` |
| `new_candidate.entries` | array | 新曲候補枠のレコード |

各レコードは `GET /compat/chunirec/2.0/records/showall` の `records[]` と同じ形式です。

プレイヤー未連携ユーザーでは `200 OK` で、各 `value` は `null`、`best`・`new`・`recent` の `entries` は全件 `null`、候補枠は空配列を返します。

- **主なエラー**:
  - 404 Not Found: ユーザーが見つからない（非公開ユーザーを含む）
  - 403 Forbidden: APIトークン未指定・無効
  - 503 Service Unavailable: サーバー内部エラー（互換仕様により503へ変換）

---

### GET `/compat/chunirec/2.0/users/show`

Deprecatedです。新規利用には `GET /compat/chunirec/2.0/records/profile` を使用してください。このエンドポイントは既存利用者向けに `rating`・`rating_max` を文字列で返します。それ以外のプロフィール項目とアクセス制御は `records/profile` と同じです。

chunirec の `users/show` はアカウント情報を返すため、互換元のアカウント情報の項目（`user_name`・`lang`・`is_protected`・`user_description`・`default_region`）も追加で返します。ChuniSupport に対応するデータがない項目は `null` です。

- **認証**: APIトークン必須
- **概要**: 指定されたユーザーのプロフィールをchunirec互換形式で取得します。
- **クエリパラメータ**:
  - `user_name` (string, optional): 取得対象のユーザー名。未指定の場合はAPIトークン所有者のプロフィールを返します。
- **レスポンス**: 200 OK

```json
{
  "user_id": 0,
  "player_name": "Ｕ＋ＦＦ３１",
  "title": "邪気眼",
  "title_rarity": "platinum",
  "level": 229,
  "rating": "17.23",
  "rating_max": "17.23",
  "classemblem": "inf",
  "classemblem_base": null,
  "is_joined_team": null,
  "updated_at": "2026-01-24T18:39:52+09:00",
  "user_name": "testuser",
  "lang": null,
  "is_protected": null,
  "user_description": null,
  "default_region": null
}
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `user_id` | number | 内部ユーザーIDを公開しないため常に `0` |
| `user_name` | string | 対象のユーザー名 |
| `lang` | null | 言語設定（ChuniSupportでは保持しないため常にnull） |
| `is_protected` | null | 非公開設定（現在は常にnull） |
| `user_description` | null | 自己紹介（ChuniSupportでは保持しないため常にnull） |
| `default_region` | null | 既定のリージョン（ChuniSupportでは保持しないため常にnull） |
| `player_name` | string | プレイヤー名 |
| `title` | string\|null | 1番目の称号（スロット1） |
| `title_rarity` | string\|null | 1番目の称号のレアリティ（normal, copper, silver, gold, platinum, rainbow等）。ChuniSupport内部では"platina"を"platinum"に変換 |
| `level` | number | プレイヤーレベル |
| `rating` | string\|null | 保存済みスコアから算出したレーティング（小数点以下2桁の文字列） |
| `rating_max` | string\|null | 最大レーティング（現在はratingと同じ値） |
| `classemblem` | string\|null | クラスエンブレム（"1", "2", "3", "4", "5", "inf"） |
| `classemblem_base` | string\|null | クラスエンブレムベース（"1", "2", "3", "4", "5", "inf"） |
| `is_joined_team` | null | チーム参加状態（ChuniSupportでは保持しないため常にnull） |
| `updated_at` | string | プレイヤーデータの最終更新日時（RFC3339形式） |

- **主なエラー**:
  - 404 Not Found: ユーザーが見つからない（非公開ユーザーを含む）
  - 403 Forbidden: APIトークン未指定・無効
  - 503 Service Unavailable: サーバー内部エラー（互換仕様により503へ変換）

プレイヤー未連携ユーザーでは `200 OK` とJSONの `null` を返します。

---

## reiwa互換API `/compat/reiwa/1`

reiwa互換APIは外部ツールとの互換性を持つエンドポイントです。APIトークン認証を使用し、`Authorization: Bearer <token>` ヘッダーで送信してください。

メンテナンス中の利用制限でも既存の互換エラー形式を維持し、文字列の `maintenance_mode` はレスポンス本文へ含めません。本文とヘッダーは「互換APIのメンテナンス応答」を参照してください。

### GET `/compat/reiwa/1/chunirec_all.json`

通常楽曲とWORLD'S END楽曲を楽曲単位の配列で返します。削除済み楽曲は除外します。
`meta.id`はchunisupportの楽曲識別子で、chunirecの楽曲IDとは異なります。
同名の通常楽曲とWORLD'S END楽曲は別要素として返します。

- 認証: APIトークン必須。`Authorization: Bearer <token>`を使用します。
- クエリパラメータ: なし。
- レスポンス: HTTP 200、トップレベル配列。
- エラー形式・レート制限・メンテナンス制御: 他のreiwa互換APIと同じです。クライアント切断はHTTP 499です。
- 静的JSON: 本番は `https://static.chunisupport.net/compat/reiwa/1/chunirec_all.json` から認証不要で取得できます。開発とステージングは別の公開ホストです。エクスポート処理はホストを環境変数から読み、コードには固定しません。静的JSONはバッチ更新時点のデータです。

#### meta

| 項目 | 型 | 通常楽曲 | WORLD'S END |
| --- | --- | --- | --- |
| `id` | string | 楽曲識別子 | 楽曲識別子 |
| `title` | string | 保存された曲名 | 保存された曲名の末尾に `【属性】` を付加 |
| `genre` | string | マスタのジャンル名。`POPS & ANIME` は `POPS&ANIME` に変換 | `WORLD'S END` |
| `artist` | string | アーティスト名 | アーティスト名 |
| `release` | string | リリース日を `YYYY-MM-DD` で表現 | 同左 |
| `bpm` | number | BPM | BPM |
| `img` | string | 拡張子なしのジャケット画像識別子 | 項目を省略 |
| `idx` | string | 公式インデックス。数値化せず文字列で返す | 項目を省略 |

未設定の文字列は空文字、未設定の数値は0を返します。`null`は返しません。
WORLD'S ENDの属性は譜面に保存された値を使用し、星数はタイトルに含めません。
属性が未設定または空文字の場合は、属性の括弧を付けず曲名のみを返します。

#### data

通常楽曲は存在する難易度の `BAS`、`ADV`、`EXP`、`MAS`、`ULT` を返します。
存在しない難易度は項目ごと省略します。空オブジェクトや `null` は返しません。
WORLD'S ENDは `WE` のみを返します。

| 各難易度の項目 | 型 | 通常譜面 | WORLD'S END |
| --- | --- | --- | --- |
| `level` | number | 既存互換APIと同じ表記レベル。定数の小数部が0.5未満なら整数、0.5以上なら整数部+0.5 | 0 |
| `const` | number | 保存された譜面定数 | 0 |
| `maxcombo` | number | ノーツ数。未設定なら0 | ノーツ数。未設定なら0 |
| `is_const_unknown` | number | 定数が推定値なら1、それ以外は0 | 常に0 |

`is_const_unknown`はbooleanではなく整数の0または1です。
WORLD'S ENDの `level` は星数ではありません。

#### 例

```json
[
  {
    "meta": {
      "id": "0000000000000001",
      "title": "通常楽曲",
      "genre": "ORIGINAL",
      "artist": "アーティスト",
      "release": "2026-10-01",
      "bpm": 180,
      "img": "jacket_identifier",
      "idx": "100"
    },
    "data": {
      "MAS": {
        "level": 14.5,
        "const": 14.7,
        "maxcombo": 1000,
        "is_const_unknown": 0
      }
    }
  },
  {
    "meta": {
      "id": "0000000000000002",
      "title": "WORLD'S END楽曲【狂】",
      "genre": "WORLD'S END",
      "artist": "アーティスト",
      "release": "2026-10-01",
      "bpm": 180
    },
    "data": {
      "WE": {
        "level": 0,
        "const": 0,
        "maxcombo": 1500,
        "is_const_unknown": 0
      }
    }
  }
]
```

#### 並び順

通常楽曲を先に、WORLD'S END楽曲を後に返します。
通常楽曲は公式インデックスを数値として昇順に並べ、同値の場合は楽曲識別子の昇順に並べます。
公式インデックスが空または数値として解釈できない通常楽曲は、有効なインデックスを持つ通常楽曲の後に楽曲識別子の昇順で並べます。
WORLD'S END楽曲は楽曲識別子の昇順で並べます。
オブジェクト内のキーの順序は契約に含めません。

---

### GET `/compat/reiwa/1/chunithm_versions.json`

- **認証**: APIトークン必須
- **概要**: 取得時点で稼働開始済みのCHUNITHMバージョン一覧をreiwa互換形式で取得します。稼働開始は稼働日の日本時間7:00です（[日付の切り替わり](chunithm_specs/date_boundary.md)）。レスポンスの `release` は稼働日の日付であり、7:00という時刻ではありません。
- **レスポンス**: 200 OK

```json
[
  {
    "version": "CHUNITHM",
    "release": "2015-07-16"
  },
  {
    "version": "CHUNITHM PLUS",
    "release": "2016-02-04"
  }
]
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `version` | string | CHUNITHMのバージョン名 |
| `release` | string | リリース日（`YYYY-MM-DD`） |

- **ソート順**: リリース日昇順
- **主なエラー**:
  - 403 Forbidden: APIトークン未指定・無効

---

### GET `/compat/reiwa/1/chunithm_record/original`

- **認証**: APIトークン必須
- **概要**: WORLD'S END以外の全楽曲の通常譜面情報を、譜面単位のフラットな配列で取得します（削除済み楽曲は除外）。
- **レスポンス**: 200 OK

```json
[
  {
    "title": "B.B.K.K.B.K.K.",
    "artist": "nora2r",
    "img": "d739ba44da6798a0",
    "genre": "VARIETY",
    "const": 4,
    "level": 4,
    "diff": "BAS",
    "notes": 333,
    "unknown": 0,
    "chunirec_id": "6a88218b1a936bd3",
    "idx": "3",
    "bpm": 170,
    "release": 14370588,
    "version": ""
  }
]
```

| フィールド | 型 | 説明 |
| ---------- | -- | ---- |
| `title` | string | 楽曲タイトル |
| `artist` | string | アーティスト名 |
| `img` | string | ジャケット画像識別子 |
| `genre` | string | ジャンル名（`POPS & ANIME`は`POPS&ANIME`に変換） |
| `const` | number | 譜面定数 |
| `level` | number | 表記レベル（.5区切り、例: 13+ → 13.5） |
| `diff` | string | 難易度（"BAS", "ADV", "EXP", "MAS", "ULT"） |
| `notes` | number | ノーツ数 |
| `unknown` | number | 譜面定数不明フラグ（0: 既知, 1: 不明） |
| `chunirec_id` | string | 楽曲の内部ID |
| `idx` | string | 公式インデックス |
| `bpm` | number | BPM |
| `release` | number | リリース日のJST0時Unixタイムスタンプ÷100 |
| `version` | string | バージョン名から"CHUNITHM "を除去した名称（初代CHUNITHMは空文字） |

- **ソート順**: `idx` を数値として昇順 → 難易度順（BAS → ADV → EXP → MAS → ULT）
- **主なエラー**:
  - 403 Forbidden: APIトークン未指定・無効
  - 503 Service Unavailable: サーバー内部エラー（互換仕様により503へ変換）

---

フロントエンド開発の参考として、主要なDTO型をTypeScriptで定義した例を示します。

```typescript
// ユーザー関連
interface UserDTO {
  username: string;
  account_type: string;
  is_private: boolean;
  last_score_update: string | null;
}

// ユーザー一覧レスポンス（ADMIN用）
interface AdminUserListResponse {
  username: string;
  account_type: string;
  created_at: string;
  updated_at: string;
  player_name: string | null;
  rating: number | null;
  overpower_value: number | null;
  is_suspicious: boolean;
  is_private: boolean;
}

// ユーザー集計レスポンス（ADMIN用）
interface AdminUserStatisticsResponse {
  total_users: number;
  users_with_player_data: number;
  active_player_data_last_30_days: number;
  daily_registrations: { date: string; count: number }[];
}

// プロファイル＋レコード統合レスポンス
interface UserProfileWithRecordsDTO {
  username: string;
  player: PlayerDTO | null;
  records: UserRecordResponseDTO | null;
  updated_at: string | null;
}

interface UserRatingDTO {
  rating: number | null;
  best_average: number | null;
  new_average: number | null;
  best: PlayerRecordDTO[];
  best_candidate: PlayerRecordDTO[];
  new: PlayerRecordDTO[];
  new_candidate: PlayerRecordDTO[];
  meta: UserRatingMetaDTO;
}

interface UserRatingMetaDTO {
  updated_at: string | null;
}

interface UserRecordDTO {
  standard: PlayerRecordDTO[];
  worldsend: WorldsendRecordDTO[];
  meta: UserRecordMetaDTO;
}

interface UserRecordMetaDTO {
  updated_at: string | null;
}

interface PlayerDTO {
  name: string;
  level: number;
  rating: number;
  class_emblem: string | null;
  class_emblem_base: string | null;
  possession: PossessionName;
  last_played_at: string | null;
  overpower_value: number | null;
  overpower_percent: number | null;
  official_overpower: number;
  official_overpower_percent: number | null;
  honors: HonorDTO[];
  created_at: string;
  updated_at: string;
}

// ポゼッション名。DBの数値IDは公開しない
type PossessionName = 'normal' | 'silver' | 'gold' | 'platina' | 'rainbow' | 'kiwami';

// 外部API v1 のプレイヤー情報。後方互換のため数値IDも返す
interface V1PlayerDTO extends PlayerDTO {
  class_emblem_id: number | null;
  class_emblem_base_id: number | null;
  possession_id: number;
}

interface HonorDTO {
  slot: number;
  name: string;
  type_name: string;
  image_url: string;
}

// レコード関連
interface PlayerRecordDTO {
  is_played: boolean;
  is_op_target: boolean;
  updated_at: string | null;
  difficulty: string;
  id: string;
  title: string;
  artist: string;
  const: number;
  is_const_unknown: boolean;
  score: number;
  top_percent: number | null;
  justice_count: number | null;
  rating: number;
  overpower: number;
  overpower_percent: number;
  img: string;
  clear_lamp: string | null;
  combo_lamp: string | null;  // マスタ値が「NONE」の場合はnull
  full_chain: string | null;  // マスタ値が「NONE」の場合はnull
  slot: string | null;        // マスタ値が「none」の場合はnull
}

interface UserRecordResponseDTO {
  updated_at: string;
  best: PlayerRecordDTO[];
  best_candidate: PlayerRecordDTO[];
  new: PlayerRecordDTO[];
  new_candidate: PlayerRecordDTO[];
  standard: PlayerRecordDTO[];
  worldsend: WorldsendRecordDTO[];  // WORLD'S END レコード（レーティング計算対象外）
  course: CourseRecordDTO[];
}

// WORLD'S END レコード（スロット分類なし、レーティング計算なし）
interface WorldsendRecordDTO {
  is_played: boolean;
  updated_at: string | null;
  id: string;
  title: string;
  artist: string;
  level_star: number | null;      // WORLD'S END レベル（1～5）
  attribute: string | null;       // WORLD'S END 属性（光、蔵、改、狂、etc.）
  notes: number | null;
  score: number;
  top_percent: number | null;
  justice_count: number | null;
  img: string;
  clear_lamp: string | null;
  combo_lamp: string | null;      // マスタ値が「NONE」の場合はnull
  full_chain: string | null;      // マスタ値が「NONE」の場合はnull
}

interface CourseRecordDTO {
  id: string;
  idx: string;
  name: string;
  class: string;
  is_played: boolean;
  score: number;
  top_percent: number | null;
  is_clear: boolean;
  combo_lamp: string | null;
  updated_at: string | null;
}

// システム状態・メンテナンス
interface SystemStatusResponse {
  status: 'operational' | 'maintenance';
  comment: string;
  updated_at: string;
}

type SystemMaintenanceUpdateRequest =
  | { enabled: true; comment: string }
  | { enabled: false; comment?: string };

// エラーレスポンス
interface ErrorResponse {
  error: {
    status: number;
    code: string;  // エラーコード (例: "invalid_token", "validation_failed", "maintenance_mode")
    message?: string; // validation_failed の場合のみ返却されることがある
    details?: {
      field: string;
      message: string;
    }[];
  }
}

// プレイヤーデータ登録結果
interface PlayerDataResult {
  app_ver: string;
  imported_at: string;
  profile: PlayerDataProfile;
  summary: PlayerDataSummary;
  metric_diffs: PlayerDataMetricDiffs;
  statistics: PlayerDataStatistics;
  counts: PlayerDataCounts;
  changes: PlayerDataRecordChange[];
  skipped_records: SkippedRecord[];
}

interface PlayerDataFloat64Diff {
  before: number | null;
  after: number | null;
  delta: number | null;
}

interface PlayerDataMetricDiffs {
  rating: PlayerDataFloat64Diff;
  overpower_value: PlayerDataFloat64Diff;
  overpower_percent: PlayerDataFloat64Diff;
}

interface PlayerDataProfile {
  name: string;
  level: number;
  rating: number | null;
  class_emblem: string | null;
  class_emblem_base: string | null;
  possession: PossessionName;
  last_played_at: string | null;
  overpower_value: number | null;
  overpower_percent: number | null;
}

interface PlayerDataSummary {
  name: string;
  level: number;
  rating: number | null;
  last_played_at: string | null;
  overpower_value: number | null;
  overpower_percentage: number | null;
}

interface PlayerDataStatistics {
  overall: PlayerDataStatisticsGroup;
  by_difficulty: Record<'BASIC' | 'ADVANCED' | 'EXPERT' | 'MASTER' | 'ULTIMA' | 'WE', PlayerDataStatisticsGroup>;
}

interface PlayerDataStatisticsGroup {
  total_high_score: PlayerDataNumberDiff;
  record_statistics: Record<'aj' | 'fc' | 'clr' | 'fch' | 'max' | 'sss_plus' | 'sss' | 'ss_plus' | 'ss' | 's_plus' | 's', PlayerDataNumberDiff> &
    // 最新登録結果APIのschema version 3以前では項目自体がない
    Partial<Record<'fch_platinum' | 'fch_rainbow' | 'hard' | 'brave' | 'absolute' | 'catastrophy', PlayerDataNumberDiff>>;
}

interface PlayerDataNumberDiff {
  before: number;
  after: number;
  delta: number;
}

interface PlayerDataCounts {
  standard_records_upserted: number;
  worldsend_records_upserted: number;
  standard_records_skipped: number;
  worldsend_records_skipped: number;
  honors_skipped: number;
  standard_records_actually_changed: number;
  worldsend_records_actually_changed: number;
  course_records_upserted: number;
  course_records_skipped: number;
  course_records_actually_changed: number;
}

interface PlayerDataRecordChange {
  record_type: 'standard' | 'worldsend' | 'course';
  change_type: 'new' | 'updated';
  idx: string;
  diff?: string;
  course_class?: string;
  before: PlayerDataRecordState | null;
  after: PlayerDataRecordState;
}

interface PlayerDataRecordState {
  score: number;
  clear_lamp: string | null;
  combo_lamp: string | null;
  full_chain: string | null;
  is_clear?: boolean;
}

interface SkippedRecord {
  record_type: 'standard' | 'worldsend' | 'course' | 'honor';
  reason: string;
  details: string;
}
```

---

## 運用上の注意

- エラーコードと内部理由コードの最新一覧は `docs/error_code_reason_codes.md` を参照してください。
- CORSの許可オリジンは環境ごとに設定ファイルで管理します。
- ユーザーを物理削除すると、ログインはできなくなり、関連データも削除されます。

## chunirecからの記録日時補正

- `POST /internal/me/chunirec-date-correction/preview` と `POST /internal/me/chunirec-date-correction/apply` は Firebase Bearer 認証が必要です。
- 利用者本人のchunirec APIトークンで、国内版（`jp2`）の通常譜面とWORLD’S ENDを確認します。トークンはリクエスト本文に渡し、データベースには保存しません（キャッシュキーにもトークンのSHA-256ハッシュのみを使います）。
- 利用者が自分で発行したトークンを使うため、取得した記録は本人のものとして扱い、本人確認はしません。
- chunirecサーバーへの負荷集中を防ぐため、ChuniSupport側でリクエストを直列化（1秒間隔）し、全利用者合計で15分あたり60回までの独自の上限を設けています。楽曲一覧は6時間、トークンごとの記録は最初の取得から15分間サーバーで再利用し、その間のプレビューのやり直しや確定ではchunirecを呼びません。独自の上限に達した場合は、リセット時刻（最長15分）まで全利用者の呼び出しを止めます。chunirec側から429が返った場合は、そのリクエストにだけ429を返し、他の利用者の呼び出しは止めません。
- 1人で全体の枠を使い切れないよう、両操作は利用者ごとに15分あたり合計6回までです（超えると429）。同時実行は補正API専用の枠で、1利用者あたり2本、全体で2本までです（超えると429）。
- 現行レコードとスコア履歴を秒単位で確認し、異なる譜面が10件以上集まった最古の秒を初回同期の候補とします。その秒にある行のうち、譜面と成績を照合でき、chunirecの記録更新日時がより古い行の日時だけを補正します。日時不明を表すUnix時刻0の行は除外します。初回同期が見つからない場合は補正せず、`initial_sync_at` が `null` のプレビューを返します。
- 成績が一致しない譜面は補正しません。chunirecはクリアランプとFULL CHAINの段階を真偽値でしか持たないため、chunirecの記録からスコア履歴は作りません。

### POST `/internal/me/chunirec-date-correction/preview`

JSON本文の `token` にchunirec APIトークン（前後の空白を除いて1〜256文字）を指定します。成功レスポンスの `initial_sync_at` は判定した日時（該当なしの場合は `null`）、`preview_id` は確定用の識別子、`unknown_date_count` はchunirec側の日時不明件数です。`changes` の各要素は `id`（楽曲ID）、`title`、`difficulty`、`score`、`before`、`after` を持ちます。WORLD’S ENDでは存在する場合に `attribute` も返します。各日時はRFC3339です。

### POST `/internal/me/chunirec-date-correction/apply`

JSON本文に `token` とプレビューで返された `preview_id` を指定します。chunirecの記録（15分以内に取得したものは再利用）で対象レコードを照合し、プレビューと一致した場合に1トランザクションで補正します。成功時は `updated` に補正件数を返します。初回確定時に判定した秒を保存し、以後のプレビューでも同じ秒を使います。すでに補正した行は再適用対象外です。

主なエラーは次のとおりです。

| ステータス | コード | 条件 |
| --- | --- | --- |
| 400 | `bad_request` | `token` が空、256文字を超える、またはchunirec側で無効（401/403） |
| 404 | `player_not_linked` | プレイヤーデータ未連携 |
| 409 | `conflict` | 対象が変わったプレビュー、または適用対象がない |
| 429 | `too_many_requests` | 利用者ごとの上限、全体の独自の上限、またはchunirec APIの上限に達した。全体上限・chunirec APIの上限では `Retry-After` に再試行できるまでの秒数を返す |
| 502 | `internal_error` | chunirecとの通信に失敗した |
