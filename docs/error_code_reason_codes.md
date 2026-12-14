# エラーコード / 内部理由コード一覧

最終更新: 2026-12-14

## 更新ルール

- APIエラーコード（`internal/app/apierror/codes.go`）を追加・変更した場合は、このドキュメントを同時に更新してください。
- 内部理由コード（`reason`）を追加・変更した場合も、このドキュメントを同時に更新してください。
- 公開APIで返す値（`error.code`）と、ログ・運用調査で使う値（`reason`）を混同しないでください。

## APIエラーコード一覧

| コード | 用途 |
| --- | --- |
| `bad_request` | リクエスト形式不正 |
| `internal_error` | サーバー内部エラー |
| `unauthorized` | 認証失敗 |
| `invalid_credentials` | 認証情報不正 |
| `invalid_token` | トークン不正 |
| `invalid_turnstile_token` | Turnstileトークン不正 |
| `token_expired` | トークン期限切れ |
| `missing_token` | トークン欠落 |
| `forbidden` | 権限不足 |
| `firebase_uid_already_linked` | Firebase UID が他ユーザーまたは削除済みユーザーに連携済み |
| `firebase_account_unchanged` | ログイン用アカウントの変更先が現在と同じ |
| `recent_sign_in_required` | recent sign-in を満たす再認証が必要 |
| `registration_failed` | ユーザー登録失敗 |
| `user_not_found` | ユーザー未検出 |
| `operation_failed` | 操作失敗 |
| `player_not_linked` | プレイヤー未連携 |
| `player_not_found` | プレイヤー未検出 |
| `song_not_found` | 楽曲未検出 |
| `chart_not_found` | 譜面未検出 |
| `ultima_already_exists` | 追加先にULTIMA譜面が存在する |
| `ultima_in_use` | 削除対象のULTIMA譜面が参照されている |
| `chart_constant_out_of_level` | 譜面定数が公式の表示レベル帯から外れている |
| `invalid_genre_id` | ジャンルID不正 |
| `invalid_difficulty_id` | 難易度ID不正 |
| `invalid_difficulty` | 難易度指定不正 |
| `duplicate_official_idx` | 公式インデックス重複 |
| `score_history_not_found` | 指定譜面の現行スコア履歴が存在しない |
| `score_history_unsupported_difficulty` | スコア履歴対象外のBASIC / ADVANCEDを指定 |
| `player_metric_history_not_found` | プレイヤー未連携などにより公式RATING・公式OVER POWER・公式OP%履歴が存在しない |
| `data_transfer_player_not_found` | 移行元にプレイヤーデータが存在しない |
| `data_transfer_invalid_file` | 移行ファイルのJSON、Base64URL、gzip、必須項目が不正 |
| `data_transfer_invalid_signature` | 移行ファイルのHMAC署名が一致しない |
| `data_transfer_unsupported_schema` | 移行ファイル形式またはスキーマバージョンが未対応 |
| `data_transfer_invalid_data` | 移行データの値域、件数、重複、順序が不正 |
| `data_transfer_unresolved_reference` | 移行先マスターへ参照を解決できない |
| `data_transfer_destination_not_empty` | 移行先アカウントに移行対象データが存在する |
| `chunirec_user_not_found` | 記録日時補正で指定したchunirecのユーザーが存在しない |
| `chunirec_user_protected` | 記録日時補正で指定したchunirecのユーザーが非公開 |
| `chunirec_score_higher` | 記録日時補正で指定したchunirecのユーザーに、自分の最高スコアを上回る記録がある |
| `validation_failed` | バリデーション失敗 |
| `resource_not_found` | リソース未検出 |
| `conflict` | 競合 |
| `confirmation_required` | 一時保存したプレイヤーデータの確定前に本人確認が必要 |
| `api_token_not_found` | APIトークン未検出 |
| `api_token_limit_exceeded` | APIトークン上限超過（最大10個） |
| `api_token_name_conflict` | APIトークン名重複 |
| `invalid_api_token_name` | APIトークン名不正 |
| `invalid_api_token_id` | APIトークンID不正 |
| `invalid_api_token_permission` | APIトークン権限不正 |
| `payload_too_large` | ペイロード過大 |
| `unsupported_media_type` | Content-Type不正 |
| `method_not_allowed` | HTTPメソッド不正 |
| `not_found` | エンドポイント未検出 |
| `too_many_requests` | レート制限 |
| `service_unavailable` | サービス利用不可 |
| `maintenance_mode` | APIメンテナンス中の利用制限 |
| `username_empty` | ユーザー名空 |
| `username_too_short` | ユーザー名が短すぎる |
| `username_too_long` | ユーザー名が長すぎる |
| `username_invalid_char` | ユーザー名の文字種不正 |
| `username_forbidden` | ユーザー名が禁止語に該当 |
| `username_taken` | ユーザー名が使用済み |
| `comment_too_long` | プロフィールコメントが100コードポイントを超えている（400） |
| `comment_invalid_char` | プロフィールコメントに制御文字・行区切り・段落区切りなどの不正な文字を含む（400） |
| `comment_inappropriate` | プロフィールコメントが内容判定で不適切とされた（400） |
| `comment_moderation_unavailable` | OpenAI Moderation API の障害などでプロフィールコメントの内容を判定できない（502） |
| `goal_not_found` | goal未検出 |
| `goal_limit_exceeded` | goal上限超過 |
| `goal_invalid_title` | goalタイトル不正 |
| `goal_invalid_achievement_type` | goal達成種別不正 |
| `goal_invalid_achievement_params` | goal達成条件不正 |
| `goal_invalid_attributes` | goal属性不正 |
| `goal_invalid_gauge_start` | goalゲージのスタート位置不正 |
| `goal_invalid_order` | goal並び順不正 |
| `invalid_goal_input` | goal入力不正 |
| `goal_group_not_found` | 目標グループ未検出 |
| `goal_group_limit_exceeded` | 目標グループ上限超過（最大20件） |
| `goal_group_invalid_name` | 目標グループ名不正 |
| `goal_group_conflict` | 目標グループ名重複 |
| `goal_group_invalid_order` | 目標グループ並び順不正 |
| `favorite_song_limit_exceeded` | お気に入り楽曲上限超過（最大100件） |
| `record_filter_not_found` | 保存済みレコードフィルタ未検出 |
| `record_filter_limit_exceeded` | 保存済みレコードフィルタ上限超過 |
| `invalid_record_filter_input` | 保存済みレコードフィルタ入力不正 |
| `invalid_record_filter_id` | 保存済みレコードフィルタID不正 |
| `friendship_limit_exceeded` | フレンド枠の上限超過 |
| `friendship_conflict` | 既に申請中またはフレンド成立済み |
| `friend_request_not_found` | 対象のフレンド申請が見つからない |
| `friend_not_found` | 承認済み双方向フレンドではない（不存在・自分自身・片方向を含む） |
| `friend_score_comparison_unavailable` | 承認済みフレンドだが自分または相手がプレイヤー未連携 |
| `song_batch_already_running` | 楽曲バッチが実行中（CLI・管理画面のどちらから起動したものも含む） |
| `song_batch_job_not_found` | 楽曲バッチジョブ未検出 |
| `invalid_song_batch_job_id` | 楽曲バッチジョブID不正 |
| `invalid_song_batch_mode` | 楽曲バッチの実行モード不正 |
| `song_batch_datasource_not_found` | 楽曲バッチのデータソース未検出 |
| `invalid_song_batch_datasource_location` | 楽曲バッチのデータソース取得先の形式不正 |
| `song_batch_datasource_cannot_be_disabled` | 止められない楽曲バッチのデータソースを止めようとした |
| `chart_stats_batch_already_running` | 譜面統計バッチが実行中（CLI・管理画面のどちらから起動したものも含む） |
| `chart_stats_batch_job_not_found` | 譜面統計バッチジョブ未検出 |
| `invalid_chart_stats_batch_job_id` | 譜面統計バッチジョブID不正 |
| `player_data_batch_already_running` | プレイヤーデータ再計算バッチが実行中（CLI・管理画面のどちらから起動したものも含む） |
| `player_data_batch_job_not_found` | プレイヤーデータ再計算バッチジョブ未検出 |
| `invalid_player_data_batch_job_id` | プレイヤーデータ再計算バッチジョブID不正 |

`maintenance_mode` は、互換API以外でメンテナンスゲートまたはログイン時のロール制御が利用を遮断した場合にHTTP 503で返します。レスポンス本文にはメンテナンスコメントを含めません。状態とコメントは `GET /internal/system/status` から取得してください。`/compat/chunirec/2.0` と `/compat/reiwa/1` は既存の互換形式を維持するため、本文のコードは数値の `503` になります。

## 内部理由コード一覧（運用・調査用）

### Goal バリデーションログ（`slog`）

| reason | 発生条件 |
| --- | --- |
| `count_over_dynamic_max` | `count` が属性絞り込み後の譜面数（`rainbow_count` は楽曲数）上限を超過 |
| `remaining_over_dynamic_max` | `remaining` が属性絞り込み後の譜面数（`rainbow_count` は楽曲数）上限を超過 |
| `rating_count_no_reachable_charts` | `rating_count` の指定レートへ理論上到達可能な譜面が0件 |
| `total_score_over_dynamic_max` | `total_score.total` が理論上限超過 |
| `total_score_remaining_over_dynamic_max` | `total_score.remaining` が理論上限超過 |
| `overpower_value_over_dynamic_max` | `overpower_value.total` が理論上限超過 |
| `overpower_value_remaining_over_dynamic_max` | `overpower_value.remaining` が理論上限超過 |

### 退会処理の認証監視ログ（`slog`）

| reason | 発生条件 |
| --- | --- |
| `delete_account_firebase_uid_not_linked` | 退会対象ユーザーに Firebase UID が連携されていない |
| `delete_account_reauth_uid_mismatch` | 再認証トークンの UID と退会対象ユーザーの Firebase UID が一致しない |

### ユーザー名変更の認証監視ログ（`slog`）

| reason | 発生条件 |
| --- | --- |
| `update_username_firebase_uid_not_linked` | ユーザー名変更対象ユーザーに Firebase UID が連携されていない |
| `update_username_reauth_uid_mismatch` | 再認証トークンの UID とユーザー名変更対象ユーザーの Firebase UID が一致しない |

### ログイン用アカウント変更の認証監視ログ（`slog`）

| reason | 発生条件 |
| --- | --- |
| `change_firebase_account_firebase_uid_not_linked` | 変更対象ユーザーに Firebase UID が連携されていない |
| `change_firebase_account_reauth_uid_mismatch` | 再認証トークンの UID と変更対象ユーザーの Firebase UID が一致しない |

### PlayerData `skipped_records[].reason`

| reason | 発生条件 |
| --- | --- |
| `invalid slot {slot}` | 称号スロットキー不正 |
| `slot out of range: {slot}` | 称号スロット範囲外 |
| `honor_type not found: {type}` | 称号タイプ未解決 |
| `failed to create honor` | 称号エンティティ生成失敗 |
| `failed to insert player_honor (bulk)` | 称号一括保存失敗 |
| `failed to resolve chart` | 通常譜面解決失敗 |
| `failed to resolve clear_lamp` | クリアランプ解決失敗 |
| `failed to resolve combo_lamp` | コンボランプ解決失敗 |
| `failed to resolve full_chain` | フルチェイン解決失敗 |
| `failed to resolve slot` | スロット解決失敗 |
| `failed to resolve worldsend chart` | WORLD'S END譜面解決失敗 |
| `failed to resolve course` | コース解決失敗 |
| `score out of range: {score}` | WORLD'S ENDスコア範囲外 |
