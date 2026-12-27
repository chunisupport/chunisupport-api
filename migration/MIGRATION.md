# データベースマイグレーションとスキーマ

## マイグレーションツール

このプロジェクトでは、データベースのスキーマ管理とマイグレーションのために [**golang-migrate**](https://github.com/golang-migrate/migrate) を使用しています。インストールにはバイナリのダウンロードではなく、以下のコマンドを利用してください。

```plaintext
go install -tags mysql github.com/golang-migrate/migrate/v4/cmd/migrate@latest
``` 

マイグレーションファイルは `migration/mysql` ディレクトリに格納されており、`*.up.sql` ファイルがスキーマの追加・変更、`*.down.sql` ファイルが変更のロールバックを定義します。

`migration/sqlite`はMySQL統計移行前の履歴として残しており、新規環境では適用しません。

現在の本番対象データベースはMySQL 8.4です。

## 主要テーブルの概要

以下は、アプリケーションのコア機能に関連する主要なテーブルの概要です。

### ユーザー・認証関連

#### `users`
- **役割**: このシステムのユーザーアカウント情報を格納します。
- **主なカラム**:
    - `id`: ユーザーのユニークID。
    - `username`: アプリ内で一意なユーザー名（ユニーク制約）。
    - `firebase_uid`: Firebase Authentication の UID（ユニーク制約、NULL可）。
    - `account_type_id`: `account_types`マスタへの外部キー（PLAYER/EDITOR/ADMIN/EXTDEV）。
    - `player_id`: `players`テーブルへの外部キー（ユニーク制約、NULL可）。
    - `is_private`: プライバシー設定（0=公開, 1=非公開）。
    - `is_suspicious`: 不審アカウントフラグ（0=正常, 1=不審）。
    - `created_at`, `updated_at`: 作成日時、更新日時。

#### `user_profiles`
- **役割**: User集約とは独立して、ユーザーごとに1件のプロフィールを保持します。未設定は行なし、空にする操作は行削除です。
- **主なカラム**:
    - `user_id`: `users`への外部キー兼主キー。ユーザーの物理削除時はCASCADEで削除され、プレイヤー連携解除では残ります。
    - `comment`: 前後の空白除去後1〜100コードポイントのコメント。制御文字を禁止し、NULLや空文字は保存しません。
    - `updated_at`: プロフィールの最終更新日時。`users.updated_at`とは独立しています。
- **追加マイグレーション**: `000063_create_user_profiles`（upで作成、downで削除）。

#### `user_x_accounts`
- **役割**: ユーザーが連携している X アカウントの識別情報を、ユーザーごとに1件保持します。X API の `GET /2/users/me` が返した値だけを保存します。
- **主なカラム**:
    - `user_id`: `users`テーブルへの外部キー（主キー）。ユーザー削除時に削除されます。
    - `x_user_id`: X の数値ユーザーID。表示側が現在の連携先と同じアカウントか照合するために保持します。
    - `x_username`: `@` を除いた X のユーザー名。
    - `is_public`: X アカウントをフレンドなど他のユーザーに見せるか（0=非公開, 1=公開）。既定は非公開。X から取得し直しても維持し、`x_user_id` が変わった（別の X アカウントに連携し直した）場合だけ非公開に戻す。現時点では API から参照・変更しない。
    - `updated_at`: 最後に X から取得し直した日時。

#### `api_tokens`
- **役割**: API認証用のトークンを管理します。
- **主なカラム**:
    - `id`: トークンのユニークID。内部の参照専用で、APIには出さない。
    - `display_id`: API上の `id` として使う16文字の小文字16進数（一意制約）。
    - `user_id`: `users`テーブルへの外部キー。
    - `name`: ユーザー内で一意の管理用名。
    - `permission`: `read`または`read_write`。旧仕様から移行したトークンは`read_write`。
    - `public_only`: `TRUE` のトークンは本人・フレンドであっても非公開ユーザーを参照できない。既存トークンは`FALSE`。
    - `hashed_token`: トークンのハッシュ値。
    - `token_prefix`: 新規発行トークンの表示用先頭5文字。旧仕様から移行したトークンはNULL。
    - `last_used_at`: 認証に最後に使用した日時。
    - `created_at`: 作成日時。
- **追加マイグレーション**: `000067_add_display_id_to_api_tokens`（upで追加と既存行への採番、downで削除）、`000068_add_public_only_to_api_tokens`（upで既定値`FALSE`の列を追加、downで削除）。

### システム運用関連

#### `system_maintenance`
- **役割**: API全体のメンテナンス状態と公開用コメントを単一行で永続化します。
- **主なカラム**:
    - `id`: singletonを表す固定ID。`CHECK (id = 1)` により1だけを許可します。
    - `enabled`: メンテナンス状態（0=通常、1=メンテナンス中）。
    - `comment`: 公開用コメント（最大1,000文字）。無効時は空文字です。開始予約中は開始時に公開するコメントを保持します。
    - `scheduled_start_at`: メンテナンスの開始予約日時（マイクロ秒精度、NULL=予約なし）。`enabled = 1` との併用はできません。予約日時の到来で行は書き換えず、APIが参照時に開始済みと判定します。
    - `updated_by_user_id`: 最後に状態を変更したユーザー。`users.id` を参照し、ユーザー削除時はNULLになります。
    - `updated_at`: 状態の最終更新日時（マイクロ秒精度）。
- **初期行**: `id = 1`、`enabled = false`、空コメントで作成します。行が欠落している場合、APIは設定不備として起動に失敗します。

#### `chart_constant_research_setting`
- **役割**: 譜面定数調査サイトへの送信を行うかを単一行で永続化します。管理画面から再ビルドなしで切り替えるためのものです。
- **主なカラム**:
    - `id`: singletonを表す固定ID。`CHECK (id = 1)` により1だけを許可します。
    - `enabled`: 送信設定（0=送信しない、1=送信する）。
    - `updated_by_user_id`: 最後に設定を変更したユーザー。`users.id` を参照し、ユーザー削除時はNULLになります。
    - `updated_at`: 設定の最終更新日時（マイクロ秒精度）。
- **初期行**: `id = 1`、`enabled = false` で作成します。行が欠落している場合、APIは設定不備として起動に失敗します。

#### `song_batch_schedule_setting`
- **役割**: cron などから CLI で起動した楽曲バッチ（通常実行・リリース日補完）を止めるかを単一行で永続化します。大型アップデートで mainframe のスプレッドシートを切り替えるまで、管理画面から定期実行を止めるためのものです。
- **主なカラム**:
    - `id`: singletonを表す固定ID。`CHECK (id = 1)` により1だけを許可します。
    - `paused`: 定期実行の停止（0=実行する、1=停止する）。
    - `updated_by_user_id`: 最後に設定を変更したユーザー。`users.id` を参照し、ユーザー削除時はNULLになります。
    - `updated_at`: 設定の最終更新日時（マイクロ秒精度）。
- **初期行**: `id = 1`、`paused = false` で作成します。行が欠落している場合、楽曲バッチの CLI は終了コード 1 で終了します。

#### `song_batch_datasources`
- **役割**: 楽曲バッチがデータソースを使うかと、その取得先を、データソースごとに1行で永続化します。取得先の変更やデータソースの一時停止を、環境変数の書き換えと再起動なしに管理画面から行うためのものです。
- **主なカラム**:
    - `source_type`: データソースの種類（主キー）。`official` / `additional_songs` / `st1027` / `mainframe` / `otoge_db` だけを許可します。
    - `enabled`: 楽曲バッチで使うか。`official` は全モードで使うため、`CHECK` 制約で `false` にできません。
    - `location`: 取得先。`additional_songs` と `mainframe` はスプレッドシート ID、それ以外は URL です。未設定は NULL。
    - `updated_by_user_id`: 最後に設定を変更したユーザー。`users.id` を参照し、ユーザー削除時はNULLになります。
    - `updated_at`: 設定の最終更新日時（マイクロ秒精度）。
- **初期行**: 5種類すべてを `enabled = true`、`location = NULL` で作成します。楽曲バッチは実行のたびに全行を読み込み、行が欠けていれば実行に失敗します。

### プレイヤー・ゲームデータ関連

#### `players`
- **役割**: CHUNITHMのプレイヤーとしてのプロフィール情報を格納します。
- **主なカラム**:
    - `id`: プレイヤーのユニークID。
    - `user_id`: `users`テーブルへの外部キー（ユニーク制約）。
    - `player_name`: プレイヤー名（20文字まで）。
    - `player_level`: プレイヤーレベル。
    - `official_player_rating`: 公式データから取得したレーティング（DECIMAL(4,2)）。
    - `calculated_player_rating`: スコアから計算したレーティング（DECIMAL(6,4)）。
    - `new_average_rating`: 新曲枠の平均レーティング（DECIMAL(6,4)）。
    - `best_average_rating`: ベスト枠の平均レーティング（DECIMAL(6,4)）。
    - `class_emblem_id`, `class_emblem_base_id`: クラスエンブレム情報への外部キー。
    - `possession_id`: ポゼッション（`normal`、`silver`、`gold`、`platina`、`rainbow`）への外部キー。未指定時は `normal`（ID=1）。NULL不可。
    - `team_code`: 所属チームのチームコード（大文字英数字6桁、`ascii_bin`、CHECK制約・インデックス）。未所属・未取得はNULL。チームは独立したテーブルを持たず、同じ `team_code` のプレイヤーの集まりとして扱う。
    - `team_name`, `team_color`: プレイヤーデータで観測したチーム名（64文字まで）とチームエンブレムのカラー。`team_code` がNULLの場合はともにNULL、`team_code` がある場合 `team_name` は必須（CHECK制約）。
    - 追加マイグレーション: `000071_add_player_teams`。
    - `last_played_at`: 最終プレイ日時。
    - `overpower_value`: 保存済みのOVER POWER値。割合はAPI返却時に最新マスタから随時計算。
    - `data_collected_at`: CHUNITHM-NETからのデータ取得完了日時。取得前の既存データはNULL。
    - `created_at`, `updated_at`: 作成日時、更新日時。
    - `recalculated_master_fingerprint`: プレイヤーデータ再計算バッチが直近の再計算に使ったマスタと計算ロジックのフィンガープリント（SHA-256の16進数小文字）。NULLは次回のバッチで再計算が必要であることを表す。
    - `friend_code_hash`: 登録元CHUNITHMアカウントを識別するハッシュ。ブックマークレットがフレンドコードから作る譜面定数調査用IDを、`APP_HMAC_SECRET` でHMAC-SHA256した値（16進数小文字64文字、`ascii_bin`）。フレンドコード自体は保存しない。NULLは未記録。UNIQUE制約・インデックスなし。
    - 追加マイグレーション: `000090_add_friend_code_hash_to_players`。

#### `player_records`
- **役割**: プレイヤーの通常譜面に対するスコア記録を格納します。
- **主なカラム**:
    - `player_id`, `chart_id`: プレイヤーと譜面の複合主キー。
    - `score`: スコア（0～1,010,000）。
    - `clear_lamp_id`: クリアランプID（`clear_lamp_types`マスタ参照、デフォルト1=FAILED）。
    - `combo_lamp_id`: コンボランプID（`combo_lamp_types`マスタ参照、デフォルト1=NONE）。
    - `full_chain_id`: フルチェインID（`full_chain_types`マスタ参照、デフォルト1=NONE）。
    - `slot_id`: スロット種別（`slots`マスタ参照）。
    - `slot_order`: スロット内の順序（1～255、NULL可）。
    - `updated_at`: 更新日時。

#### `player_worldsend_records`
- **役割**: プレイヤーのWORLD'S END譜面に対するスコア記録を格納します。
- **主なカラム**:
    - `player_id`, `worldsend_chart_id`: プレイヤーとWORLD'S END譜面の複合主キー。
    - `score`: スコア（0～1,010,000）。
    - `clear_lamp_id`, `combo_lamp_id`, `full_chain_id`: クリア状況を示すマスタへの外部キー。
    - `updated_at`: 更新日時。

#### `player_play_logs`
- **役割**: CHUNITHM-NETのプレイ履歴一覧から受信した、プレイヤーごとの直近最大50プレイを一覧順で保持します。登録ごとに保存済み履歴を置き換えます。同一取得日時・同一本文の再送では保存済み履歴を維持します。
- **主なカラム**:
    - `player_id`, `play_order`: プレイヤーIDと一覧上の順番（0が最新）の複合主キー。
    - `chart_id`, `worldsend_chart_id`: 譜面を特定できた場合の通常譜面またはWORLD'S END譜面ID。未特定のプレイは両方をNULLにした状態で、履歴行を保存します。
    - `jacket_img_id`: 再照合に使うジャケット画像ID。
    - `difficulty_id`: 通常譜面の難易度。`difficulties.id` への外部キーで、WORLD'S END は `NULL`。
    - `score`, `clear_lamp_id`, `combo_lamp_id`, `full_chain_id`: プレイ時のスコアとランプ情報。
    - `played_at`: 一覧表示上のJSTのプレイ日時をUTCへ正規化した日時。

#### `player_honors`
- **役割**: プレイヤーに装着されている称号を管理します。
- **主なカラム**:
    - `player_id`, `slot`: プレイヤーIDとスロット番号（1=上段, 2=中段, 3=下段）の複合主キー。
    - `honor_id`: `honors`テーブルへの外部キー。
    - `created_at`: 作成日時。

### 楽曲・譜面関連

#### `songs`
- **役割**: 楽曲の基本情報を格納します。
- **主なカラム**:
    - `id`: 楽曲のユニークID。
    - `display_id`: 16進数16文字の表示用ID（ユニーク制約）。
    - `title`, `reading`, `artist`: 楽曲のタイトル（300文字まで）、読み（300文字まで、NULL可）、アーティスト名（300文字まで）。
    - `genre_id`: `genres`マスタへの外部キー。
    - `bpm`: BPM（NULL可）。
    - `released_at`: リリース日（DATE型、NULL可）。
    - `official_idx`: 公式サイトのJSONから取得できるユニークID（ユニーク制約）。
    - `jacket`: ジャケット画像ファイル名（20文字まで）。
    - `is_worldsend`: WORLD'S END楽曲フラグ（0=通常, 1=WORLD'S END）。
    - `is_deleted`: 論理削除フラグ（0=有効, 1=削除済み）。
    - `updated_at`: 更新日時。

#### `charts`
- **役割**: 通常楽曲の譜面情報を格納します。一つの楽曲に対して複数の難易度（BASIC, ADVANCED, EXPERT, MASTER, ULTIMA）の譜面が存在します。
- **主なカラム**:
    - `id`: 譜面のユニークID。
    - `song_id`: `songs`テーブルへの外部キー（`ON DELETE CASCADE`設定）。
    - `difficulty_id`: `difficulties`マスタへの外部キー。
    - `const`: 譜面定数（DECIMAL(3,1)）。レーティング計算の基礎となります。
    - `is_const_unknown`: 譜面定数が未確定かどうかのフラグ（デフォルト1=未確定）。
    - `notes`: ノーツ数（NULL可）。
    - `notes_designer`: 譜面製作者名（100文字まで、NULL可）。
    - `updated_at`: 更新日時。
    - ユニーク制約: `(song_id, difficulty_id)`の組み合わせ。

#### `worldsend_charts`
- **役割**: WORLD'S END楽曲の譜面情報を格納します。WORLD'S ENDは1曲1譜面です。
- **主なカラム**:
    - `id`: 譜面のユニークID。
    - `song_id`: `songs`テーブルへの外部キー（`ON DELETE CASCADE`設定、ユニーク制約）。
    - `level_star`: WORLD'S END レベル（1～5、NULL可）。
    - `attribute`: WORLD'S END 属性（光、蔵、改、狂など、CHAR(1)）。
    - `notes`: ノーツ数（NULL可）。
    - `notes_designer`: 譜面製作者名（100文字まで、NULL可）。
    - `updated_at`: 更新日時。

#### `song_catalog_revision`
- **役割**: `songs` / `charts` / `worldsend_charts` の変更世代を1行（`id = 1`）で保持します。APIプロセスの楽曲カタログキャッシュは、この値の変化だけを見て再構築します。
- **主なカラム**:
    - `id`: 常に `1`（`CHECK (id = 1)`）。
    - `revision`: 変更世代。楽曲・譜面を変更するトランザクション（APIの楽曲編集、song-batchのMySQL同期）が、同じトランザクション内で1つ進めます。
- **追加マイグレーション**: `000064_create_song_catalog_revision`（upで作成と初期行の投入、downで削除）。
- 楽曲・譜面をSQLで直接変更した場合は、同じトランザクションで `UPDATE song_catalog_revision SET revision = revision + 1 WHERE id = 1` も実行してください。実行しない場合、APIのキャッシュへは反映されません。

#### `song_reports`
- **役割**: 楽曲・譜面データの誤りや不足の報告のうち、未処理のものだけを保持します。採用・却下した報告は行ごと削除するため、処理状態や処理者は保持しません。
- **主なカラム**:
    - `id`: API上の `id` として使う16文字の小文字16進数（主キー）。行を削除してもAUTO_INCREMENTを浪費しないよう、数値IDは持ちません。
    - `song_id`: `songs`への外部キー。譜面の報告でも対象の楽曲を保持します。
    - `chart_id` / `worldsend_chart_id`: 譜面の項目を報告する場合の対象譜面。通常譜面は `charts`、WORLD'S END は `worldsend_charts` を参照します。
    - `field`: 報告する項目。楽曲の項目は `title`、譜面の項目は `notes` / `notes_designer`。
    - `reported_value`: 報告時の登録値（NULL＝未登録）。
    - `proposed_value`: 提案値。値の形式はアプリ側で項目ごとに検証します。
    - `reporter_user_id`: 報告者。NULLは楽曲バッチなどシステムからの報告です。
    - `created_at`: 報告日時。
- **制約**: `chk_song_reports_target` により、楽曲の項目では譜面IDを持たず、譜面の項目では `chart_id` と `worldsend_chart_id` のどちらか片方だけを持ちます。項目名は `utf8mb4_0900_bin` で比較し、大文字・小文字や末尾の空白が異なる値を拒否します。
- **削除時の連鎖**: 楽曲・譜面・報告者の削除時はCASCADEで削除します。退会したユーザーの報告をシステムからの報告と区別できなくならないよう、報告者は `SET NULL` にしません。
- **追加マイグレーション**: `000091_create_song_reports`（upで作成、downで削除）。

### マスタテーブル

#### ゲームデータマスタ
- `genres`: ジャンルマスタ（POPS & ANIME、niconico、東方Project、VARIETY、イロドリミドリ、ゲキマイ、ORIGINAL）。表示順は `sort_order` で管理。`short_name` にCHUNITHM Wikiの略記（P&A、nico、東方、VAR、イロ、撃舞、ORI）を一意に保持。
- `difficulties`: 譜面難易度マスタ（BASIC、ADVANCED、EXPERT、MASTER、ULTIMA）。
- `clear_lamp_types`: クリアランプ種別マスタ。
- `combo_lamp_types`: コンボランプ種別マスタ。
- `full_chain_types`: フルチェイン種別マスタ（NONE、FULL CHAIN GOLD、FULL CHAIN PLATINUM、FULL CHAIN RAINBOW）。虹の並び順は3です。ロールバック時に虹を使うレコード・履歴・目標があればマスタを保持します。
- `class_emblems`: クラスエンブレムマスタ（1、2、3、4、5、inf）。
- `class_emblem_bases`: クラスエンブレムベースマスタ（1、2、3、4、5、inf）。
- `possessions`: ポゼッションマスタ（normal、silver、gold、platina、rainbow）。IDは固定値で自動採番しない。
- `genres` / `difficulties` / `class_emblems` / `class_emblem_bases` / `clear_lamp_types` / `combo_lamp_types` / `full_chain_types`: `sort_order` カラムで0始まりの表示順を保持。
- `slots`: スロット種別マスタ（none、best、best_candidate、new、new_candidate）。
- `honor_types`: 称号種類マスタ（normal、copper、silver、gold、platina、rainbow、staff、ongeki、maimai、ultima、sp、phoenix_g、phoenix_p、phoenix_r、expert、master）。
- `account_types`: アカウント種別マスタ（PLAYER、EDITOR、ADMIN、EXTDEV）。
- `versions`: バージョンマスタ。CHUNITHMの各バージョン（無印からMateまで）の情報とリリース日を格納。`short_name` に3〜4文字の略記（ORI、CRY+、PAR×、XVSX、MATなど）を一意に保持。

#### ゲームコンテンツマスタ
- `honors`: 称号マスタ。称号名、称号種別、画像URL等を格納。

---

## データ管理について

### 外部データソースとの連携
楽曲データの構築・更新は、このリポジトリとは別のバッチ処理用リポジトリで行われています。バッチ処理により、外部データソース（公式サイト、Chunirecなど）から取得した情報が、このAPIサーバーが使用する主要テーブル群（`songs`, `charts`など）に反映されます。

### マイグレーション履歴
- **000001**: 初期スキーマ。全マスタテーブル（genres, difficulties, class_emblems, clear_lamp_types, combo_lamp_types, slots, full_chain_types, honor_types, account_types, versions等）、楽曲・譜面関連テーブル（songs, charts, worldsend_charts）、ユーザー・認証関連テーブル（users, sessions, api_tokens, user_recovery_codes）、プレイヤー関連テーブル（players, player_records, player_worldsend_records, player_honors）、および各種インデックスを含む。
- **000002**: セッション自動クリーンアップイベントの追加。1時間ごとに期限切れのセッション（`expires_at < NOW()`）を削除するMySQLイベントスケジューラー（`cleanup_expired_sessions`）を設定。運用時は `event_scheduler = ON` の設定が必要。
- **000003**: `players.user_id` と `users.player_id` に外部キー制約を追加。
- **000004**: `worldsend_charts` の WORLD'S END 関連カラムを `we_kanji` / `we_star` から `attribute` / `level_star` へリネームし、CHECK制約を再作成。
- **000005**: `achievement_types` と `goals` テーブルを追加。
- **000006**: `users` テーブルに `firebase_uid` カラムとユニークインデックスを追加。
- **000007**: 順序を持つマスタテーブル（`difficulties`, `class_emblems`, `class_emblem_bases`, `clear_lamp_types`, `combo_lamp_types`, `full_chain_types`）に `sort_order` カラムを追加し、既存データへ明示的に表示順を投入。
- **000008**: `users` テーブルから `is_deleted` カラムを削除し、関連インデックスを整理。
- **000009**: `charts` テーブルと `worldsend_charts` テーブルに譜面製作者を保持する `notes_designer` カラムを追加。
- **000010**: `songs`、`charts`、`worldsend_charts` テーブルに `updated_at` カラムを追加し、重複・非効率なインデックスを整理（`idx_worldsend_charts_song_id` / `idx_charts_song_id` / `idx_sessions_user_id` を削除、`player_worldsend_records(player_id, updated_at DESC)` と `goals(user_id, created_at, id)` を追加）。
- **000011**: `players.overpower_value` の型を `DECIMAL(8,2)` → `DECIMAL(9,3)` へ、`players.overpower_percentage` の型を `DECIMAL(5,2)` → `DECIMAL(7,4)` へ変更。精度向上のため。
- **000012**: Firebase 認証への一本化に伴い、`cleanup_expired_sessions` イベント、`sessions` テーブル、`user_recovery_codes` テーブル、および `users.password_hash` カラムを削除。破棄された旧認証データは down でも復元されず、ロールバックではスキーマのみ復元される。
- **000013**: `player_records` の最新更新取得をプレイヤー単位で高速化するため、`idx_player_records_updated_at` を削除し、`player_records(player_id, updated_at DESC)` を追加。あわせて `player_worldsend_records` の単独 `updated_at` インデックス、`idx_goals_user_created_id` に包含される `idx_goals_user_id`、および不要になった `idx_songs_title` を削除した。
- **000014**: プレイヤーごとの未解禁楽曲を保持する `player_locked_songs` テーブルを追加。
- **000015**: `genres` テーブルに `sort_order` カラムを追加し、ジャンルの表示順を投入。
- **000016**: `songs` テーブルに楽曲の読みを保持する `reading` カラムを追加。
- **000017**: `honors` テーブルの `image_url` を空文字デフォルトの非NULLに変更し、称号のユニーク制約を `(name, honor_type_id, image_url)` へ変更。`sp` 称号は空文字の `name` と画像URLの組み合わせで一意に扱えるようにする。
- **000018**: `players.overpower_percentage` カラムを削除。OVER POWER割合は保存値ではなく、レスポンス時点の最新マスタと未解禁設定から随時計算する。
- **000019**: バージョンマスタに「CHUNITHM Mate」（2026年7月2日稼働）を追加。
- **000024**: `players` テーブルにCHUNITHM-NETからのデータ取得完了日時を保持する `data_collected_at` カラムを追加。
- **000028**: `goals` テーブルにユーザー内の表示順を保持する `sort_order` カラムを追加。既存データは作成順で採番し、一覧用インデックスを `(user_id, sort_order, id)` へ変更。MySQLのDDLは暗黙コミットされるため、適用開始から完了までGoalの作成・更新・削除・並び替えを停止する。
- **000036**: レーティング帯マスタと譜面統計3テーブルをMySQLへ追加。統計は別リポジトリのバッチが実行ごとに全削除して再生成する。
- **000037**: ユーザー所有の `goal_groups` を追加し、`goals.group_id` とグループ内 `sort_order` による目標分類・並び替えへ変更。既存目標は未分類のまま従来順を保持する。
- **000038**: `api_tokens` に名前、表示用prefix、最終利用日時を追加し、`user_id` の単独一意制約を削除して1ユーザー複数トークンに対応。既存ハッシュは変更せず、名前を「既存のトークン」、prefixと最終利用日時をNULLで移行する。
- **000039**: APIメンテナンス状態を永続化する `system_maintenance` テーブルと、無効状態の初期singleton行を追加。
- **000041**: プレイヤーの公式RATING・公式OVER POWER履歴を追加し、取得日時をマイクロ秒精度へ変更。
- **000042**: プレイヤー現在値と公式指標履歴の取得日時を秒精度へ変更。
- **000044**: 最上位のレーティング帯を `17.6`（17.6以上17.7未満）と `17.7+`に分割。up/downとも旧区分で集計した統計3テーブルを全削除するため、適用後は統計バッチで再生成する。
- **000045**: 目標成果種別に `fullchain_count` を追加し、`GOLD` / `PLATINUM` のFULL CHAIN達成譜面数を目標に設定できるようにする。downはユーザー目標を暗黙に削除せず、参照が残る場合は外部キー制約により中止する。
- **000049**: ポゼッションマスタ（`normal`、`silver`、`gold`、`platina`、`rainbow`）を固定IDで追加し、`players.possession_id` から NOT NULL（既定値 `normal`=1）で参照できるようにする。
- **000057**: `genres` と `versions` に表示幅を抑えるための超ショート名 `short_name`（NOT NULL・一意）を追加し、既存行へ略記を投入。
- **000064**: 楽曲カタログキャッシュの変更検知に使う `song_catalog_revision`（singleton行）を追加。新しいAPI・song-batchはこの行がないと楽曲の保存に失敗するため、バイナリより先に適用する。API と song-batch は同じアーティファクトで同時に更新する（旧song-batchの同期は世代を進めないため、APIへ反映されない）。
- **000065**: コース記録の更新前成績を保持する `player_course_record_histories` を追加。新しいAPIはスコア登録時にこのテーブルへ書き込むため、バイナリより先に適用する。
- **000066**: コースのプレイヤー統計をレーティング帯ごとに保持する `course_stats_by_rating_band` を追加。新しい譜面統計バッチはこのテーブルも入れ替えるため、バイナリより先に適用する。適用直後は空のため、統計バッチの実行後にコース統計APIへ反映される。
- **000067**: `api_tokens` に表示用ID `display_id` を追加し、既存行へ採番する。新しいAPIは発行時にこの列へ書き込み、名前変更・削除でこの値を `id` として受け取るため、バイナリより先に適用する。MySQLのDDLは暗黙コミットされ、列追加から `NOT NULL` 化までの間に旧バイナリが発行したトークンは `display_id` がNULLのまま残り最後の `NOT NULL` 化が失敗し得るため、適用開始から完了までAPIトークンの発行を停止する。適用後から新バイナリへ切り替えるまでの間、旧バイナリでのAPIトークン発行は `display_id` 未指定のため失敗する。
- **000068**: `api_tokens` に公開ユーザーのみ参照する設定 `public_only`（既定値 `FALSE`）を追加する。新しいAPIは発行時にこの列へ書き込み、認証時に読み込むため、バイナリより先に適用する。既定値があるため旧バイナリはそのまま動作する。
- **000069**: `player_course_records` と `player_course_record_histories` の `course_id` 外部キー制約を `ON DELETE CASCADE` に変更し、コースを物理削除した際に紐づくスコアとスコア履歴も連鎖削除されるようにする。アプリ本体の削除処理（論理削除）は変更しないため、稼働中のバイナリとの互換性を保ったまま適用できる。適用中は対象テーブルへのメタデータロック取得によりコース記録の読み書きが一時待機する場合がある。downは `ON DELETE` 指定なしの制約へ戻すが、物理削除で失われたデータは復元されない。
- **000086**: `system_maintenance` にメンテナンスの開始予約日時 `scheduled_start_at`（NULL可）を追加。新しいAPIは起動時にこの列を読み込むため、バイナリより先に適用する。NULLで追加されるため旧バイナリはそのまま動作する。downは予約日時を過ぎた予約をメンテナンス中へ、未到来の予約を通常運用へ変換してから列を削除する。開始予約を保存した後は旧バイナリが起動できなくなるため、旧バイナリへ戻す手順は「[000086のロールバック手順](#000086のロールバック手順)」に従う。
- **000087**: `possessions` に極ポゼッション `kiwami`（ID `6`）を追加します。ブックマークレットの配信前に適用し、起動時にマスタを読み込むAPIを再起動してください。down はプレイヤーデータの登録を停止した状態で実行してください。現在の `kiwami` は通常の虹（`rainbow`）に変換され、登録履歴の `kiwami` はマスタの削除後に `normal` として表示されます。

#### 000045のロールバック前確認

`000045` のdownは `fullchain_count` を使用する目標を自動削除しません。次のSQLで参照中の目標がないことを確認してからdownを実行してください。

```sql
SELECT g.id, g.user_id, g.title
FROM goals AS g
INNER JOIN achievement_types AS at ON at.id = g.achievement_type_id
WHERE at.code = 'fullchain_count';
```

1件以上返る場合、対象目標をバックアップしたうえでAPIから削除してからdownを実行してください。参照が残った状態でdownを実行すると、`fk_goals_achievement_type_id` の外部キー制約により中止されます。

#### 000068のロールバック前確認

旧バイナリへ戻す、または `000068` のdownを実行すると `public_only` が読まれなくなり、`public_only=TRUE` のトークンが本人・承認済みフレンドとして非公開ユーザーを参照できるようになります。次のSQLで対象トークンを確認し、削除するか利用者へ周知してから戻してください。

```sql
SELECT t.display_id, t.user_id, t.name
FROM api_tokens AS t
WHERE t.public_only = TRUE;
```

#### 000086のロールバック手順

開始予約の行は `enabled=FALSE` と空でないコメントを持ちます。旧バイナリはこの組み合わせを不正な状態として扱い、起動時の読み込みに失敗します。開始予約を一度でも保存した後に旧バイナリへ戻す場合は、次の順に実施してください。

1. 新しいAPIを停止し、停止中に予約の取消や開始予約が行われないようにする。
2. `000086` のdownを実行する。予約日時を過ぎた予約はメンテナンス中（`enabled=TRUE`、予約コメントを維持）、未到来の予約は通常運用（コメントなし）へ変換してから列を削除する。
3. 旧バイナリを起動する。

未到来の予約は取り消されるため、必要であれば旧バイナリでの起動後に管理者がメンテナンスを開始し直してください。downを実行せずに列だけ残して戻す場合も、次のSQLで予約がないことを確認してから旧バイナリを起動してください。

```sql
SELECT id, enabled, comment, scheduled_start_at
FROM system_maintenance
WHERE scheduled_start_at IS NOT NULL;
```

#### 000028の失敗時復旧

`000028` は列追加、既存行への採番、`NOT NULL`化、インデックス置換を別々に実行します。失敗時に`migrate force 28`を実行する前に、必ず以下を確認します。

```sql
SHOW COLUMNS FROM goals LIKE 'sort_order';
SELECT COUNT(*) AS null_sort_order_count FROM goals WHERE sort_order IS NULL;
SHOW INDEX FROM goals WHERE Key_name IN (
  'idx_goals_user_created_id',
  'idx_goals_user_sort_order_id'
);
```

- `sort_order`列が存在しない場合は、`migrate force 27`でdirty状態を戻してから、修正済みの`000028`を再実行する。
- `sort_order`がNULL許容、またはNULL値が1件でもある場合は、書き込み停止を維持したまま次を実行する。

```sql
UPDATE goals g
INNER JOIN (
    SELECT
        id,
        ROW_NUMBER() OVER (
            PARTITION BY user_id
            ORDER BY created_at ASC, id ASC
        ) AS sort_order
    FROM goals
) ranked ON ranked.id = g.id
SET g.sort_order = ranked.sort_order;

ALTER TABLE goals
    MODIFY COLUMN sort_order SMALLINT UNSIGNED NOT NULL;
```

- 新インデックスが存在しない場合は、先に作成する。旧インデックスは新インデックスの存在を確認してから削除する。

```sql
CREATE INDEX idx_goals_user_sort_order_id
    ON goals(user_id, sort_order, id);

DROP INDEX idx_goals_user_created_id ON goals;
```

最後に`sort_order`が`NOT NULL`で、NULL件数が0件、新インデックスのみが存在することを確認してから`migrate force 28`でdirty状態を解消する。すでに新インデックスが存在する場合は、重複作成せず旧インデックスの削除から再開する。

### 000030 コースレコード

`course_classes`、`courses`、`player_course_records`を追加する。コースクラスは`1`～`5`、`inf`、`extra`の固定値であり、コースは論理削除に対応する。コーススコアは0～3,030,000点を保持する。

### 000037 目標グループ

適用中はGoalとGoalGroupの書き込みを停止する。MySQLのDDLは暗黙コミットされるため、失敗時は `goal_groups`、`goals.group_id`、`idx_goals_user_group_sort_order_id`、`fk_goals_group_user` の有無を確認し、up SQLの順序どおり不足分だけを適用してからバージョンを修復する。既存Goalは `group_id = NULL` の未分類となり、従来の `sort_order` を維持する。downでは現在のグループ順・グループ内順・未分類末尾の表示順をユーザー全体の連番へ変換してから `group_id` を削除する。

### 000038 APIトークン複数発行

upでは既存レコードと `hashed_token` を保持したまま管理用カラムを追加する。`name` は旧バイナリからのname未指定INSERTでNULL行が再発しないよう、「既存のトークン」を既定値とする。

移行中も外部APIのトークン認証は継続できる。一方、旧バイナリの `DELETE /internal/auth/api-tokens` はユーザーの全トークンを削除するため、マイグレーション開始前から旧インスタンスの停止完了までAPIトークン管理CRUDを停止する。適用順は「管理CRUD停止 → 000038 up → 全インスタンスを新バイナリへ切替 → 管理CRUD再開」とする。

downで1ユーザー1トークンへ戻す場合、複数発行済みのユーザーは `created_at DESC, id DESC` で最新の1件だけを保持し、それ以外を削除する。ロールバック前に必ず影響を確認すること。

### 000039 システムメンテナンス状態

`system_maintenance` は `id = 1` の単一行だけを保持します。MySQL 8.4で有効な `CHECK (id = 1)`、主キー、リポジトリ実装の固定ID指定を組み合わせてsingletonを保証します。`updated_by_user_id` は `users.id` を参照し、ユーザー削除時も運用状態を維持できるよう `ON DELETE SET NULL` とします。

APIバイナリは起動時にこの行を必須で読み込むため、デプロイでは `000039` のupを新バイナリより先に適用してください。up直後の初期状態は通常運用です。

downはテーブルと保存済みの状態・監査情報を削除します。旧バイナリへのロールバックでは原則としてテーブルを残し、downは保存データを破棄してよい場合だけ適用してください。

### 000031 コース作成日時の削除

`courses` テーブルの `created_at` カラムを削除する。コースマスタでは作成日時を利用しないため、更新日時のみを保持する。

### 000033 コース表示用ID

`courses` テーブルに16文字の小文字16進数で表す一意な `display_id` を追加する。既存コースにはマイグレーションで暗号学的乱数を採番し、以後の個別コースAPIでは `official_idx` ではなく `display_id` を外部識別子として利用する。

### 000041 プレイヤー公式RATING・公式OVER POWER履歴

`players.official_player_rating`を`NOT NULL`へ変更し、公式RATINGと公式OVER POWERを同一取得時点の組として保存する`player_metric_histories`を追加する。連続取得の順序と履歴主キーを正確に扱うため、現在値と履歴の`data_collected_at`はともにマイクロ秒精度の`TIMESTAMP(6)`とする。

適用前に次のSQLで既存NULLを必ず監査する。該当行を`0`などの推測値で補完してはならず、CHUNITHM-NETから公式データを再取得してからマイグレーションを適用する。

```sql
SELECT id, user_id
FROM players
WHERE official_player_rating IS NULL;
```

該当行が残っている場合、`ALTER TABLE`は失敗して移行を停止する。履歴は変更時のみ保存し、保持件数に上限を設けない。

デプロイ順は「プレイヤーデータ登録を停止 → NULL監査と公式データ再取得 → `000041` up → 新バイナリへ切替 → 登録再開」とする。旧バイナリは`rating: null`を受理し得る一方、新バイナリは履歴テーブルを必要とするため、登録を継続したままのローリング移行は行わない。

### 000043 公式OP%履歴

`players`と`player_metric_histories`に`official_overpower_percent DECIMAL(5,2) NULL`を追加する。既存の取得時点には公式OP%の原本がないためバックフィルせず、記録開始前の値は`NULL`のまま保持する。新バイナリへの切替後はプレイヤーデータ登録の`overpower.percentage`を必須とし、RATING・公式OVER POWER・公式OP%のいずれかが変化した場合に更新前の組を履歴化する。

### 000046 単曲レート達成数目標

`achievement_types`に`rating_count`を追加する。downはこの成果種別を参照する目標が残っている間は外部キー制約で失敗するため、ロールバック前に対象目標の移行または削除を完了する。

### 000047 プレイヤーIDの拡張

`players.id`を`MEDIUMINT UNSIGNED`から`INT UNSIGNED`へ拡張し、`users.player_id`および全プレイヤー関連テーブルの`player_id`も同じ型へ変更する。MySQLでは外部キーの参照元と参照先の型を一致させる必要があるため、適用中はプレイヤーデータとユーザー紐付けの書き込みを停止し、外部キーをいったん削除して型変更後に同じ削除規則で再作成する。

downは型縮小より前に接続の`@@SESSION.sql_mode`をSQLで検証し、`STRICT_ALL_TABLES`と`STRICT_TRANS_TABLES`のどちらも無効な場合は`CHECK`制約違反により明示的に中止する。検証用の一時テーブルを作成するため、マイグレーション実行ユーザーには`CREATE TEMPORARY TABLES`権限が必要となる。strict SQL modeのもとで`MEDIUMINT UNSIGNED`の上限を超えるIDが存在する場合も失敗させる。ロールバック前に`players.id`と全参照カラムの最大値が16,777,215以下であることを必ず確認する。各DDLは暗黙コミットされるため、途中失敗時は型と外部キーの状態を確認し、SQLの記載順に不足分のみ再適用する。

### 000048 APIトークン権限

適用中はAPIトークンの発行・一覧・改名を停止する。既存トークンには`read_write`を設定し、新しいトークンは`read`または`read_write`を明示して発行する。API更新後に管理APIを再開する。

downでは`permission`列と値のCHECK制約を削除する。新バイナリはこの列を必須とするため、ロールバック時は旧バイナリへ切り替えてからdownを実行すること。

### 000084 楽曲バッチのデータソース設定

`song_batch_datasources` を追加し、全データソースを有効・取得先未設定の状態で入れる。取得先は環境ごとに異なるためマイグレーションでは設定しない。

楽曲バッチ（CLI・管理画面）は実行のたびにこのテーブルから取得先を読み、`CHUNISUPPORT_BATCH_OFFICIAL_URL` などの環境変数は読まなくなる。デプロイでは `000084` のupを適用し、新しいバイナリで楽曲バッチを実行する前に、管理画面またはSQLで全データソースの取得先を設定すること。適用前に `000083` の定期実行の停止を必ず有効にし、取得先を設定し終えてから解除すること。手順は [song_batch.md](../docs/song_batch.md#データソース設定) を参照。

downはテーブルと保存済みの設定を削除する。旧バイナリは環境変数から取得先を読むため、ロールバックでは環境変数が残っていることを確認すること。

### 000083 楽曲バッチの定期実行設定

`song_batch_schedule_setting` を追加し、停止していない状態の初期singleton行を入れる。singletonの保証と `updated_by_user_id` の扱いは `000081` の `chart_constant_research_setting` と同じ。

楽曲バッチの CLI は起動のたびにこの行を必須で読み込み、読めない場合は実行せずに終了コード 1 で終了するため、デプロイでは `000083` のupを新バイナリより先に適用すること。up直後は停止していない状態なので、適用しただけでは定期実行の動作は変わらない。

downはテーブルと保存済みの設定を削除する。旧バイナリへのロールバックでは原則としてテーブルを残し、downは設定を破棄してよい場合だけ適用すること。

### 000081 譜面定数調査の送信設定

`chart_constant_research_setting` を追加し、送信しない状態の初期singleton行を入れる。singletonの保証と `updated_by_user_id` の扱いは `000039` の `system_maintenance` と同じ。

APIバイナリは起動時にこの行を必須で読み込むため、デプロイでは `000081` のupを新バイナリより先に適用すること。up直後は送信しない状態なので、適用しただけでは外部へ送信されない。

downはテーブルと保存済みの設定を削除する。旧バイナリへのロールバックでは原則としてテーブルを残し、downは設定を破棄してよい場合だけ適用すること。

### 000080 計算 OVER POWER 順位

`players.overpower_value` に順位検索用のインデックスを追加する。保存値と計算方法は従来どおりで、バックフィルは不要。
