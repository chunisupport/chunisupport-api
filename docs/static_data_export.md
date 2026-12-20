# 静的データのオブジェクトストレージエクスポート

外部利用者向けの静的JSONをS3互換オブジェクトストレージへ保存するワンショットバッチです。
引数なしでは楽曲・譜面・バージョン一覧を出力し、`--chart-stats`を指定すると難易度別の全譜面統計を出力します。
スケジュール機能はAPIプロセスに持たせず、systemd timerやcronなどから用途ごとに起動します。

## 実行コマンド

```shell
# 楽曲・譜面・バージョン一覧
go run ./cmd/export-static-data

# 難易度別の全譜面統計
go run ./cmd/export-static-data --chart-stats
```

本番環境では通常、ビルド済みの `export-static-data` バイナリを実行します。
同じモードが同時に複数起動された場合はMySQLのAdvisory Lockにより、先にロックを取得した1プロセスだけがエクスポートします。
楽曲・譜面・バージョン一覧と全譜面統計は異なるロックを使用するため、互いの実行を妨げません。

## オブジェクトストレージ接続設定

次の値をバッチ専用のEnvironmentFile、またはバッチ実行環境のSecretへ設定します。
秘密情報を `.config/<APP_ENV>.settings.json` やGit管理対象ファイルへ記載してはいけません。
本番ではAPIサーバープロセスと共有せず、バッチ実行ユーザーだけが読める権限（EnvironmentFileの場合は`0600`）にしてください。共有`.env`の使用はローカル開発に限定します。

| 環境変数 | 内容 | 例 |
| --- | --- | --- |
| `OBJECT_STORAGE_ENDPOINT_URL` | その環境のS3互換APIエンドポイント。HTTPSのオリジンのみ指定 | `https://<ACCOUNT_ID>.r2.cloudflarestorage.com` |
| `OBJECT_STORAGE_ACCESS_KEY_ID` | 対象バケットへ書き込み可能な認証情報のAccess Key ID | `...` |
| `OBJECT_STORAGE_SECRET_ACCESS_KEY` | 同じ認証情報のSecret Access Key | `...` |
| `OBJECT_STORAGE_BUCKET_NAME` | その環境の公開用バケット名 | `<bucket>` |
| `CLOUDFLARE_API_TOKEN` | その環境のZoneの`Cache Purge`権限だけを持つAPIトークン | `...` |
| `CLOUDFLARE_ZONE_ID` | その環境の公開ホストが属するCloudflare Zone ID | `<32文字の16進数>` |
| `STATIC_DATA_PUBLIC_BASE_URL` | その環境の公開HTTPSオリジン。パスは指定しない | `https://<public-host>` |

開発、ステージング、本番は、エンドポイント、バケット、Zone、公開ホストが互いに異なります。これらの値はコードにも `.config/<APP_ENV>.settings.json` にも書かず、その環境のEnvironmentFileまたはSecretだけで与えます。`APP_ENV` はログ、タイムゾーン、DBプール用の設定ファイルの選択に使い、公開先の選択には使いません。バイナリは、実行時の環境変数が指すバケットへ書き、同じ実行の `STATIC_DATA_PUBLIC_BASE_URL` のホストと `CLOUDFLARE_ZONE_ID` だけをパージします。

バッチは既存のログ、タイムゾーン、DB接続設定も使用するため、`APP_ENV`、`DB_NAME`、`DB_HOST`、`DB_PORT`、`DB_USER`、`DB_PASS`も必要です。
HTTPサーバー固有の`FIREBASE_CREDENTIALS_FILE`、`TURNSTILE_SECRET_KEY`、`X_API_KEY`、`X_API_KEY_SECRET`、`OPENAI_API_KEY`、`.config/username_forbidden_words.json`は使用しません。`OPENAI_API_KEY` は API サーバーでも `profile_comment` が有効な環境だけで必須です。

CORSとバケットの公開設定はリポジトリに含まれず、Cloudflare側で設定します。公開JSONの `Cache-Control` はアップロード時にオブジェクトへ付与します。`.json` はCloudflareの既定では拡張子キャッシュの対象外です。エッジがキャッシュしている場合、それはゾーンのCache Ruleなどリポジトリ外の設定です。その設定がオリジンの `Cache-Control` を書き換えたり、Browser Cache TTLを上書きしたりすると、ここで付けたヘッダーはブラウザへ届きません。Browser Cache TTLはオリジンのヘッダーを尊重してください。

## 保存するオブジェクト

バケット直下の次の固定キーを、実行のたびに上書きします。

| オブジェクトキー | JSON形式 |
| --- | --- |
| `v1/songs.json` | `GET /v1/songs` と同じ `V1SongsResponse` |
| `v1/worldsend-songs.json` | `GET /v1/worldsend-songs` と同じ `V1WorldsendSongsResponse` |
| `compat/chunirec/2.0/music/showall.json` | `GET /compat/chunirec/2.0/music/showall` と同じchunirec互換楽曲配列 |
| `compat/reiwa/1/chunithm_record/original.json` | `GET /compat/reiwa/1/chunithm_record/original` と同じreiwa互換譜面配列 |
| `compat/reiwa/1/chunirec_all.json` | `GET /compat/reiwa/1/chunirec_all.json` と同じ通常楽曲・WORLD'S END楽曲のreiwa互換配列 |
| `compat/reiwa/1/chunithm_versions.json` | `GET /compat/reiwa/1/chunithm_versions.json` と同じreiwa互換バージョン配列。実行時点で稼働開始済みのバージョンだけを含みます。切り替わりは日本時間7:00です（[日付の切り替わり](chunithm_specs/date_boundary.md)）。稼働日の0:00〜7:00に実行した書き出しには、その新バージョンはまだ入りません |

アップロード時の `Content-Type` は `application/json; charset=utf-8` です。`Cache-Control` は `public, max-age=300, s-maxage=3600` です（`internal/info` の `StaticDataJSONBrowserMaxAge` が5分、`StaticDataJSONEdgeMaxAge` が1時間）。この値は開発、ステージング、本番で同じです。公開ホストやバケットでは分けません。

オブジェクトキーはAPIのバージョン（`v1` や `compat`）を含む固定パスで、内容のハッシュや世代は含みません。実行のたびに同じキーを上書きし、全PUT成功後にそのファイル名までをプレフィックスパージします。パージが消すのはCloudflareのエッジキャッシュだけで、ブラウザが保持しているコピーは消えません。ブラウザの `max-age` を5分にしているのは、リロードのたびにJSON全体を取り直さず、エクスポート後はおおむね5分以内の再取得で新しい内容を使うためです。期限内の再読み込みはネットワークへ行きません。期限後は `ETag` による再検証になり、内容が同じなら本文は再送されません。

エッジの `s-maxage` は1時間です。パージが成功すればエクスポート直後にエッジのコピーは捨てられるので、この1時間は通常の更新遅延にはなりません。パージが失敗するとバッチは終了コード `1` になりますが、それより前のPUTは残ります。Cache Rule が Edge Cache TTL でオリジンの `Cache-Control` を上書きしていない場合、エッジが古いオブジェクトを出し続ける上限は1時間です。この1時間は、楽曲一覧の実行間隔（6時間）より短く、失敗に気づくまでの通知目安（最後の正常終了から12時間）より先にオリジンへ戻すための値です。Edge Cache TTL がオリジンより長い値で上書きされている場合は、パージが失敗したままその設定の時間まで古いJSONが配信されます。`immutable` は付けません。同じURLの中身が変わるためです。

`Cache-Control` はオブジェクトのメタデータです。再PUTされるまで既存オブジェクトの値は変わりません。これまでにアップロードしたオブジェクトには `Cache-Control` を付けていないため、再PUTまでメタデータは空のままです。現行の配信が `Cache-Control: no-store` なのは、このバッチが保存した値ではありません。引数なしの実行は6オブジェクトを毎回すべて上書きし、`--chart-stats` は12オブジェクトを毎回すべて上書きします。片方の実行はもう一方のオブジェクトに触れません。譜面統計バッチ（`cmd/chart-stats-batch`）はこのJSONをアップロードしません。デプロイ後は、各モードの次回の正常終了で、そのモードが書くオブジェクトのヘッダーが置き換わります。ヘッダーだけを付け直す処理はないため、スケジュールを待たずに反映する場合は両モードを1回ずつ実行します。途中のPUTが失敗すると、それより前のオブジェクトだけ新しい `Cache-Control` になり、パージは走りません。次回の正常実行で揃います。

通常楽曲、WORLD'S END楽曲、reiwa互換譜面、またはreiwa互換バージョンが0件の場合は、異常な空JSONで既存オブジェクトを上書きしないようにバッチを失敗させます。

6種類のJSONはオブジェクトストレージへの書き込み開始前に生成します。ただし、各オブジェクトのPUTは単一トランザクションではありません。
途中のPUTが失敗した場合、それより前のオブジェクトだけが新しい内容になります。次回の正常実行ですべて揃います。

6オブジェクトのPUTがすべて成功した後、各公開JSONのファイル名まで含むプレフィックスを1回のCloudflare APIリクエストでパージします。

パージは`POST /zones/{zone_id}/purge_cache`へ、`{"prefixes":["<公開ホスト>/v1/songs.json", ...]}`の形式で送信します。`{zone_id}` は `CLOUDFLARE_ZONE_ID`、公開ホストは `STATIC_DATA_PUBLIC_BASE_URL` のホストです。プレフィックスにはスキーム・クエリ・フラグメントを含めません。

これにより、Originなどのキャッシュキーヘッダーやクエリの値によらず、対象JSONのキャッシュを削除します。ホスト全体やディレクトリ全体の削除は行いません。ただし、同じファイル名を先頭に持つURLもプレフィックスの一致対象になります。

[Cloudflareのプレフィックスパージ仕様](https://developers.cloudflare.com/cache/how-to/purge-cache/purge_by_prefix/)に従い、対象Zoneの`Cache Purge`権限を使用します。全プランで利用でき、1リクエストの上限は100プレフィックスです。本バッチは通常モードで6件、全譜面統計モードで12件を送信します。レート制限はアカウント・プラン単位で共有され、Freeプランは毎分5リクエストです。

途中のPUTが失敗した場合はパージしません。パージAPIの通信失敗、`429`、`5xx`は最大3回まで再試行し、それでも失敗した場合はバッチを失敗させます。

### 難易度別の全譜面統計

`--chart-stats`指定時は、次の固定キーだけを更新します。楽曲・譜面・バージョン一覧の6オブジェクトは更新しません。

| オブジェクトキー | 対象難易度 |
| --- | --- |
| `v1/chart-stats/BASIC.json` | `BASIC` |
| `v1/chart-stats/ADVANCED.json` | `ADVANCED` |
| `v1/chart-stats/EXPERT.json` | `EXPERT` |
| `v1/chart-stats/MASTER.json` | `MASTER` |
| `v1/chart-stats/ULTIMA.json` | `ULTIMA` |
| `v1/chart-stats/WORLDS_END.json` | `WORLD'S END` |

各ファイルは次の形式です。`rating_band`は`ALL`固定で、`rank`、`clear`、`combo`は排他的な件数です。達成率や累積件数は`player_count`を分母として利用側で計算します。`player_count`はFAILEDの記録を含みます。

```json
{
  "generated_at": "2026-09-02T12:00:00+09:00",
  "difficulty": "MASTER",
  "rating_band": "ALL",
  "charts": [
    {
      "song_id": "0123456789abcdef",
      "title": "B.B.K.K.B.K.K.",
      "const": 12.7,
      "is_const_unknown": true,
      "player_count": 19525,
      "rank": { "max": 914, "sssp": 5512, "sss": 2501, "ssp": 0, "ss": 0, "sp": 0, "s": 0, "aaal": 0 },
      "clear": { "failed": 0, "clear": 12000, "hard": 5000, "brave": 1500, "absolute": 800, "catastrophy": 225 },
      "combo": { "none": 0, "fc": 2995, "aj": 2140, "ajc": 914 }
    }
  ]
}
```

表示用の累積件数は次のように算出します。

| 表示列 | 累積件数 |
| --- | --- |
| MAX | `rank.max` |
| SSS+ | `rank.max + rank.sssp` |
| SSS | SSS+以上 + `rank.sss` |
| SS+ | SSS以上 + `rank.ssp` |
| SS | SS+以上 + `rank.ss` |
| S | SS以上 + `rank.sp + rank.s` |
| CATASTROPHY | `clear.catastrophy` |
| ABSOLUTE | CATASTROPHY以上 + `clear.absolute` |
| BRAVE | ABSOLUTE以上 + `clear.brave` |
| HARD | BRAVE以上 + `clear.hard` |
| CLEAR | HARD以上 + `clear.clear` |
| AJ | `combo.aj + combo.ajc` |
| FC | `combo.fc + combo.aj + combo.ajc` |

達成率は各累積件数を`player_count`で割ります。`player_count`が0の場合は率を算出できない値として扱います。

WORLD'S ENDの行は`const`と`is_const_unknown`の代わりに、nullableな`level_star`と`attribute`を持ちます。
論理削除されていない全譜面を出力し、統計行がまだ存在しない譜面も各件数を0として含めます。通常譜面全体またはWORLD'S END譜面全体が0件の場合は既存オブジェクトを上書きしません。

同じ実行で、スコア統計だけを次の固定キーへ別途出力します。

| オブジェクトキー | 対象難易度 |
| --- | --- |
| `v1/chart-scores/BASIC.json` | `BASIC` |
| `v1/chart-scores/ADVANCED.json` | `ADVANCED` |
| `v1/chart-scores/EXPERT.json` | `EXPERT` |
| `v1/chart-scores/MASTER.json` | `MASTER` |
| `v1/chart-scores/ULTIMA.json` | `ULTIMA` |
| `v1/chart-scores/WORLDS_END.json` | `WORLD'S END` |

`scores`はレート帯マスタの表示順で`ALL`と個別レート帯を含み、各帯のクリア済み記録の平均スコアと中央値スコアを表します。クリア済み記録がない帯は両値を`null`とします。通常譜面の行は`song_id`と`scores`を持ち、WORLD'S ENDの行は譜面を識別する`level_star`と`attribute`も持ちます。

```json
{
  "generated_at": "2026-09-02T12:00:00+09:00",
  "difficulty": "MASTER",
  "charts": [
    {
      "song_id": "0123456789abcdef",
      "scores": [
        { "rating_band": "ALL", "average_score": 1007000.5, "median_score": 1008000 },
        { "rating_band": "15.0", "average_score": null, "median_score": null }
      ]
    }
  ]
}
```

12種類のJSONはオブジェクトストレージへの書き込み開始前に生成します。`Content-Type` と `Cache-Control` は楽曲・譜面一覧と同じです。すべてのPUTが成功した後、12の公開JSONそれぞれのファイル名まで含むプレフィックスを1回のCloudflare APIリクエストでパージします。途中のPUTが失敗した場合の整合性とパージの再試行規則は、楽曲・譜面一覧と同じです。

## スケジュールと監視

- 楽曲・譜面・バージョン一覧の実行間隔: 6時間
- 全譜面統計の実行タイミング: 統計バッチによる集計完了後
- 正常終了: 終了コード `0`
- 設定、DB取得、JSON生成、オブジェクトストレージへのアップロード、Cloudflareキャッシュパージの失敗: 終了コード `1`
- 既に別プロセスが実行中: 何も変更せず終了コード `1`

スケジューラー側で終了コード `1` を検知し、最後の正常終了から12時間を超えた場合に通知してください。
