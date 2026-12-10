# プレイヤーデータ登録時の差分仕様

## 1. 対象

本書は、プレイヤーデータ登録時に返すスコア差分と通常譜面の集計差分について、現行コードの挙動を定義する。

対象エンドポイントは次の2つである。

- `POST /internal/me/register-data`
- `POST /internal/player-data/commit`

`/internal/player-data/commit` は一時保存した本文を復元した後、`/internal/me/register-data` と同じ `PlayerDataUsecase.Register` を呼ぶ。そのため、両エンドポイントの差分仕様は同一である。登録処理はプレイヤー情報、称号、通常譜面、WORLD'S END、コース、直近のプレイ履歴、レーティング再計算を含む1トランザクションで実行され、失敗時は差分を含めて登録全体が確定しない。

リクエスト形式、認証、バリデーション、エラー仕様を含むAPI全体の仕様は [API.md](./API.md) を参照する。

## 2. レスポンス全体

登録成功時は `PlayerDataResult` を返す。差分に関係するフィールドは `metric_diffs`、`statistics`、`counts`、`changes`、`skipped_records` である。

```json
{
  "app_ver": "0.1.0",
  "imported_at": "2026-06-21T12:00:00Z",
  "profile": {},
  "summary": {},
  "metric_diffs": {},
  "statistics": {},
  "counts": {},
  "changes": [],
  "skipped_records": []
}
```

`changes` と `skipped_records` は該当データがない場合も省略せず、空配列 `[]` を返す。

DBの数値IDはレスポンスに含めない。`profile` のマスタ参照は `class_emblem` / `class_emblem_base` / `possession` の名称で返す。

## 3. レート・OVER POWER・OP%差分 (`metric_diffs`)

`metric_diffs` は、登録前後の計算レート、OVER POWER値、OP%を返す。

```json
{
  "rating": { "before": 16.42, "after": 16.45, "delta": 0.03 },
  "overpower_value": { "before": 96120.123, "after": 96123.91, "delta": 3.787 },
  "overpower_percent": { "before": 76.26789, "after": 76.27011, "delta": 0.00222 }
}
```

各値の `delta` は `after - before` である。初回登録など登録前の計算値が存在しない場合、該当項目の `before` と `delta` は `null` になり、`after` だけを返す。

`overpower_percent.before` は更新前OVER POWER値を登録処理時点の `after` と同じ最大OVER POWER合計で割合へ変換した値である。これにより、マスタデータや未解禁設定による分母の変化を今回のスコア更新差分へ混在させない。`delta` は小数点以下5桁で丸めたパーセントポイント差である。

## 4. レコード単位の差分 (`changes`)

### 4.1 差分の判定対象

入力から解決でき、保存対象になった通常譜面、WORLD'S END、コースについて、保存直前のDB状態と登録予定値を対象ID単位で比較する。コースはスコア、クリア状態、コンボランプIDを比較する。

次の4項目のいずれかが異なる場合だけ、実際に変化したレコードとして扱う。

- スコア
- クリアランプID
- コンボランプID
- フルチェインID

通常譜面の `slot`、`order` と、通常譜面・WORLD'S ENDの `updated_at` は差分判定に含めない。新規行は一括INSERTし、既存行は上記4項目に変更がある場合だけ成績と入力の `updated_at` を一括UPDATEする。枠情報だけが異なる行は枠情報だけを一括UPDATEして `updated_at` を維持し、成績・枠情報が同じ行には書き込まない。

`scores.standard` は公式レーティング枠の完全な写しとして扱う。枠の件数・順位範囲・順位重複を正規化後の保存対象で検証し、成功した場合は同一トランザクション内で保存前と最終状態を比較し、通常譜面の枠がpayloadの内容と一致するよう差分だけを保存する。payloadにない譜面や解決時にスキップされた譜面ではスコア行を残し、枠だけを解除する。空配列でも既存枠をすべて解除する。要素が1件以上あるのに `best` / `new` の要素が1件もないpayloadは、収集時に枠ページを取得できなかったものとしてトランザクション開始前に検証エラーとする。枠の解除は `changes` と実変更件数に含めず、枠だけが変わる既存行の `updated_at` も更新しない。

保存前に対象譜面が存在しない場合は、4項目の値にかかわらず `new` とする。保存前に存在し、4項目のいずれかが異なる場合は `updated` とする。全項目が同じ場合は `changes` に含めない。

### 4.2 要素スキーマ

```json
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
}
```

| フィールド | 型 | 仕様 |
| --- | --- | --- |
| `record_type` | string | 通常譜面は `standard`、WORLD'S ENDは `worldsend`、コースは `course` |
| `change_type` | string | 新規レコードは `new`、既存レコードの更新は `updated` |
| `idx` | string | 楽曲の公式インデックス。マスタから解決できない内部不整合時は楽曲IDまたは譜面IDの文字列 |
| `diff` | string | 通常譜面はマスタ上の大文字難易度名、WORLD'S ENDは常に `WE`。コースでは省略 |
| `course_class` | string | コースの場合のみコースクラスを返す |
| `before` | object \| null | 更新前状態。`new` の場合は `null` |
| `after` | object | 登録後の予定状態 |

通常譜面とWORLD'S ENDの`before`と`after`は`score`、`clear_lamp`、`combo_lamp`、`full_chain`を含む。コースは`score`、`is_clear`、`combo_lamp`を使用する。ランプはマスタの`Name`を返し、`none`相当、未設定、またはマスタから解決できない場合は`null`を返す。

### 4.3 並び順と件数上限

`changes` は次の優先順で昇順に並べる。

1. `idx` の数値
2. `idx` の文字列
3. `record_type`
4. `diff`
5. `change_type`

数値として解釈できる `idx` は、解釈できない `idx` より前に並ぶ。レスポンスに含める詳細は先頭100件までである。実際の変更総数は後述の `counts.*_actually_changed` で確認する。

### 4.4 同一payload内の重複

同一の譜面IDがpayload内に複数回現れた場合は、最後の有効な1件を保存値および差分表示に使用する。正規化は通常譜面とWORLD'S ENDで個別に行う。

## 5. 集計差分 (`statistics`)

`statistics.overall` は保存済みの通常譜面全件を登録前後に集計した結果である。WORLD'S ENDは `overall` に含めない。`by_difficulty` は通常難易度別および WORLD'S END（キー `WE`）の集計を返す。

```json
{
  "overall": {
    "total_high_score": { "before": 2000000, "after": 2010000, "delta": 10000 },
    "record_statistics": {
      "aj": { "before": 1, "after": 1, "delta": 0 },
      "fc": { "before": 2, "after": 3, "delta": 1 },
      "clr": { "before": 2, "after": 3, "delta": 1 },
      "fch": { "before": 0, "after": 0, "delta": 0 },
      "max": { "before": 0, "after": 0, "delta": 0 },
      "sss_plus": { "before": 0, "after": 1, "delta": 1 },
      "sss": { "before": 1, "after": 2, "delta": 1 },
      "ss_plus": { "before": 1, "after": 2, "delta": 1 },
      "ss": { "before": 2, "after": 3, "delta": 1 },
      "s_plus": { "before": 2, "after": 3, "delta": 1 },
      "s": { "before": 2, "after": 3, "delta": 1 }
    }
  },
  "by_difficulty": {
    "BASIC": {},
    "ADVANCED": {},
    "EXPERT": {},
    "MASTER": {},
    "ULTIMA": {},
    "WE": {}
  }
}
```

`by_difficulty` はレコードの有無にかかわらず、`BASIC`、`ADVANCED`、`EXPERT`、`MASTER`、`ULTIMA`、`WE` の6キーを必ず返す。`WE` は WORLD'S END を表し、`overall` には含まれない。各集計値は `before`、`after`、`delta` を持ち、`delta = after - before` で計算する。登録によって達成状態が下がった場合、`delta` は負数になる。

### 5.1 集計項目

| キー | 条件 |
| --- | --- |
| `total_high_score` | 通常譜面スコアの合計 |
| `aj` | コンボランプ名が `ALL JUSTICE` |
| `fc` | コンボランプ名が `FULL COMBO` または `ALL JUSTICE` |
| `clr` | クリアランプ名が `FAILED` 以外 |
| `fch` | フルチェイン名が `FULL CHAIN GOLD`、`FULL CHAIN PLATINUM`、`FULL CHAIN RAINBOW` のいずれか |
| `max` | スコアが1,010,000と等しい |
| `sss_plus` | スコアが1,009,000以上 |
| `sss` | スコアが1,007,500以上 |
| `ss_plus` | スコアが1,005,000以上 |
| `ss` | スコアが1,000,000以上 |
| `s_plus` | スコアが990,000以上 |
| `s` | スコアが975,000以上 |
| `fch_platinum` | フルチェイン名が `FULL CHAIN PLATINUM` または `FULL CHAIN RAINBOW` |
| `fch_rainbow` | フルチェイン名が `FULL CHAIN RAINBOW` |
| `hard` | クリアランプ名が `HARD`、`BRAVE`、`ABSOLUTE`、`CATASTROPHY` のいずれか |
| `brave` | クリアランプ名が `BRAVE`、`ABSOLUTE`、`CATASTROPHY` のいずれか |
| `absolute` | クリアランプ名が `ABSOLUTE` または `CATASTROPHY` |
| `catastrophy` | クリアランプ名が `CATASTROPHY` |

ランク件数はそれぞれのボーダー以上を数える累積値である。たとえば1,009,000点の譜面は `sss_plus`、`sss`、`ss_plus`、`ss`、`s_plus`、`s` のすべてに含まれる。ランプ件数も同様にそのランプ以上を数える。たとえば `ABSOLUTE` の譜面は `clr`、`hard`、`brave`、`absolute` に含まれ、`FULL CHAIN RAINBOW` の譜面は `fch`、`fch_platinum`、`fch_rainbow` に含まれる。

## 6. 件数 (`counts`)

```json
{
  "standard_records_upserted": 1185,
  "worldsend_records_upserted": 120,
  "standard_records_skipped": 2,
  "worldsend_records_skipped": 1,
  "honors_skipped": 0,
  "standard_records_actually_changed": 12,
  "worldsend_records_actually_changed": 3,
  "course_records_upserted": 8,
  "course_records_skipped": 0,
  "course_records_actually_changed": 1
}
```

| フィールド | 仕様 |
| --- | --- |
| `standard_records_upserted` | `scores.standard` で処理を開始した要素数。名称にかかわらず、後続処理でスキップされた要素も含む |
| `worldsend_records_upserted` | `scores.worldsend` で処理を開始した要素数。名称にかかわらず、後続処理でスキップされた要素も含む |
| `standard_records_skipped` | 通常譜面でマスタ解決、スコア範囲、ランプ解決、スロット解決のいずれかに失敗して保存対象外になった件数 |
| `worldsend_records_skipped` | WORLD'S ENDでマスタ解決、スコア範囲、ランプ解決のいずれかに失敗して保存対象外になった件数 |
| `honors_skipped` | 保存対象外になった称号の件数 |
| `standard_records_actually_changed` | 重複正規化後の通常譜面で `new` または `updated` と判定された全件数 |
| `worldsend_records_actually_changed` | 重複正規化後のWORLD'S ENDで `new` または `updated` と判定された全件数 |
| `course_records_upserted` | `scores.course` で処理を開始した要素数。名称にかかわらず、後続処理でスキップされた要素も含む |
| `course_records_skipped` | コースでマスタ解決、スコア範囲、ランプ解決のいずれかに失敗して保存対象外になった件数 |
| `course_records_actually_changed` | 重複正規化後のコースで `new` または `updated` と判定された全件数 |

`*_actually_changed` は100件制限前の件数であるため、`changes` の要素数と一致しない場合がある。また、`*_upserted` は入力要素ごとに加算してから検証するため、スキップや同一譜面の重複がある場合は、実際にDBへ渡すINSERT・UPDATEの行数より大きくなる。変更のない行も入力件数には含まれる。

称号名が `お気に入りからランダム` のスロットは、CHUNITHM-NETのランダム選択機能を表す表示用データとして扱う。この値を称号マスタへ登録せず、そのスロットの保存済み称号も削除・更新しない。また、入力不備によるスキップではないため `honors_skipped` と `skipped_records` には含めない。

## 7. スキップ情報 (`skipped_records`)

保存対象にできなかった通常譜面、WORLD'S END、コース、称号は次の形式で返す。

```json
{
  "record_type": "standard",
  "reason": "failed to resolve chart",
  "details": "idx=9999, diff=MAS, error=..."
}
```

`record_type` は `standard`、`worldsend`、`course`、または `honor` である。`reason` と `details` は失敗箇所が生成する診断用文字列であり、固定のエラーコードではない。スキップされた要素は `changes` と `statistics.after` に含まれない。

## 8. 計算と保存の順序

差分関連処理はトランザクション内で次の順序で行う。

1. 保存済みプレイヤーから登録前の計算レートとOVER POWER値を退避し、プレイヤーを新規作成または更新する。
2. 保存済み通常譜面全件を取得し、`statistics.before` を計算する。
3. payloadのスコアをマスタIDへ変換し、保存できない要素をスキップする。
4. 同一譜面の重複を最後の1件へ正規化する。
5. 保存対象だけの保存前状態を通常譜面・WORLD'S END・コースごとに一括取得する。
6. 保存前状態とupsert予定値を比較し、`changes` と `*_actually_changed` を作る。
7. 通常譜面、WORLD'S END、コースをbulk upsertする。
8. 保存済み通常譜面全件を再取得し、`statistics.after`、OVER POWER、登録時点の最大OVER POWER合計を計算する。
9. 保存済み全スコアからレーティングを再計算し、更新前OVER POWER値を手順8と同じ分母でOP%へ変換して、`metric_diffs` とレスポンスを組み立てる。
10. 最新登録結果をJSON化してgzip圧縮し、スコア更新と同じトランザクションで保存する。

保存前状態の取得は譜面ごとの個別問い合わせではなく一括取得する。集計も登録前後に通常譜面全件を1回ずつ取得して行うため、譜面数に比例したN+1問い合わせは発生しない。

## 9. 初回登録と同時登録

初回登録では保存済み譜面がないため、`statistics.before` の全項目は0となり、保存対象の各譜面は `new` になる。登録前の計算レートとOVER POWER値も存在しないため、`metric_diffs.rating`、`metric_diffs.overpower_value`、`metric_diffs.overpower_percent` の `before` と `delta` は `null` になる。

差分は「保存前状態の取得」と「upsert予定値」の比較で作る。同一プレイヤーに対する複数の登録リクエストを同時実行した場合、別リクエストが取得後に状態を変更すると、返却した差分が最終的なDB更新内容と一致しない可能性がある。現行実装は同一プレイヤーの登録が同時実行されない通常利用を前提とし、排他制御による差分の直列化は行わない。

## 10. 登録結果の保存

登録成功時の結果は `player_latest_updates` にプレイヤーごとに収集日時の新しい順で最大5件保存する。保存内容は `player_id`、`app_ver`、`imported_at`、`profile`、`summary`、`metric_diffs`、`statistics`、`counts`、`changes` に `schema_version` を加えたJSONである。診断用の詳細情報である `skipped_records` は保存しないが、`counts` 内のスキップ件数は保存する。

保存内容の `player_id` と `profile` 内の `player_id` / `class_emblem_id` / `class_emblem_base_id` / `possession_id` は、取得時の本人整合性の検証とマスタ名の解決に使う内部情報である。取得APIでは返却時にこれらのDB数値IDを除去し、`profile.class_emblem` / `profile.class_emblem_base` / `profile.possession` の名称へ変換する。`possession_id` を持たない旧形式は `normal` として扱う。

最新の保存形式はschema version 4であり、`statistics` の各グループに `fch_platinum`、`fch_rainbow`、`hard`、`brave`、`absolute`、`catastrophy` を含む。schema version 3は `metric_diffs.overpower_percent` を含むがランプ別件数を含まない。schema version 1の保存済み結果も取得可能だが `metric_diffs` は含まれず、schema version 2には `rating` と `overpower_value` の差分だけが含まれる。

schema version 3以前の結果を取得する場合は、保存済みの `changes` のうち通常譜面とWORLD'S ENDの登録前後のランプ名から、ランプ別件数の増減を計算して返す。通常譜面は `overall` と `diff` の難易度へ、WORLD'S ENDは `WE` へ集計し、変化した譜面がないグループは増減0とする。登録前後の件数は保存されていないため `before` と `after` は `null` とする。`changes` は最大100件しか保存されないため、通常譜面またはWORLD'S ENDの `changes` の件数が `counts.standard_records_actually_changed` / `counts.worldsend_records_actually_changed` と一致しない結果と、`changes` を解釈できない結果では、ランプ別件数を補わずにそのまま返す。集計は削除済み楽曲を除くが、`changes` には登録時点で削除済みだった楽曲の変更も含まれる場合があり、登録時点の削除状態は保存されていないため、補った増減は近似値である。

JSONはgzip圧縮して `result_gzip` に保存する。入力の `updated_at` をUTCへ正規化した値を `source_updated_at`、サーバーの登録受付日時を `imported_at`、入力本文のSHA-256を `body_hash` として別カラムにも保存する。

同じ `source_updated_at` と本文ハッシュの結果は重複保存せず、同じ収集日時で本文ハッシュが異なる入力は競合として拒否する。6件目以降の古い結果は登録時に削除する。日時はマイクロ秒精度で保存する。保存と古い結果の削除はスコア更新と同じトランザクション内で行い、失敗した場合はプレイヤーデータ登録全体をロールバックする。

保存済みの最新登録結果は、Firebase認証が必要な `GET /internal/me/player-data/latest-update` で本人だけが参照できる。`GET /internal/me/player-data/updates` は同じ形式の結果を新しい順の配列で最大5件返す。プレイヤー連携済みで保存済み結果がない場合、最新結果APIは `204 No Content`、履歴APIは空配列を返す。プレイヤー未連携の場合は `404 player_not_linked` を返す。

## 11. 実装上の参照先

- レスポンスDTO: `internal/dto/api_internal/player_data_dto.go`
- 登録処理: `internal/usecase/player_data_registration.go`
- 差分計算: `internal/usecase/player_data_changes.go`
- 集計条件: `internal/domain/service/player_record_statistics.go`
- DB upsert条件: `internal/infra/repository/player_data_repository_impl.go`
- 最新登録結果の変換: `internal/usecase/player_latest_update.go`
- 最新登録結果テーブル: `migration/mysql/000035_create_player_latest_updates.up.sql`
- 更新履歴への拡張: `migration/mysql/000050_retain_player_update_history.up.sql`
- HTTPエンドポイント: `internal/app/handler/api_internal/me_handler.go`、`internal/app/handler/api_internal/temporary_player_data_handler.go`
