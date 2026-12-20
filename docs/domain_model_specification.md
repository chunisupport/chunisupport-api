# ドメインモデル仕様書

このドキュメントでは、chunisupport-api のドメインモデル（エンティティ、値オブジェクト）の仕様を定義します。

## 目次

- [基本ルール](#基本ルール)
- [エンティティ一覧](#エンティティ一覧)
- [値オブジェクト一覧](#値オブジェクト一覧)
- [ドメインサービス](#ドメインサービス)

---

## 基本ルール

### 難易度の文字列表記

**難易度(Difficulty)の文字列は常に大文字で扱います。**

- **該当する値**: `BASIC`, `ADVANCED`, `EXPERT`, `MASTER`, `ULTIMA`
- **適用範囲**: 
  - データベースのマスターデータ（`difficulties`テーブル）
  - マスターデータのキャッシュキー
  - API入出力における難易度の表現
  - コード内での難易度の比較・検索
- **理由**: システム全体で難易度を大文字で統一することで、キャッシュキーの不一致によるリソース検索エラーを防止します。

**注意**: 短縮形（`BAS`, `ADV`, `EXP`, `MAS`, `ULT`）は入力時に受け付けますが、内部処理では必ず正式名称の大文字表記に変換してください。

---

## エンティティ一覧

### User（ユーザー集約ルート）

#### 概要
システム利用者を表す集約ルート。Firebase 連携、プレイヤー紐付け、プライバシー設定を管理します。

#### フィールド

| フィールド名 | 型 | 必須 | 説明 |
|------------|-----|-----|------|
| ID | int | ✓ | ユーザーID（主キー） |
| Username | username.UserName | ✓ | ユーザー名（値オブジェクト） |
| FirebaseUID | *string | - | 連携済み Firebase UID |
| CreatedAt | time.Time | ✓ | 作成日時 |
| UpdatedAt | time.Time | ✓ | 更新日時 |
| PlayerID | *int | - | 紐付けられたプレイヤーID |
| AccountTypeID | int | ✓ | アカウント種別ID |
| IsSuspicious | bool | ✓ | 不審アカウントフラグ |
| IsPrivate | bool | ✓ | 非公開設定フラグ |

#### 振る舞い（メソッド）

##### クエリメソッド

- **IsPublic() bool**
  - ユーザーが公開設定かを判定
  - 返り値: `!IsPrivate`

- **HasLinkedPlayer() bool**
  - ユーザーにプレイヤーが紐づいているかを判定
  - 返り値: `PlayerID != nil`

- **HasLinkedFirebase() bool**
  - ユーザーに Firebase UID が紐づいているかを判定
  - 返り値: `FirebaseUID != nil && *FirebaseUID != ""`

##### コマンドメソッド

- **ChangePrivacy(isPrivate bool)**
  - ユーザーの公開/非公開設定を変更
  - 副作用: `UpdatedAt` を現在時刻に更新

- **LinkFirebaseUID(uid string)**
  - ユーザーに Firebase UID を紐付ける（空文字や空白のみの場合は解除扱い）
  - 副作用: `FirebaseUID` を更新し、`UpdatedAt` を現在時刻に更新

- **LinkPlayer(playerID int)**
  - ユーザーにプレイヤーを紐付け
  - 副作用: `PlayerID` を設定、`UpdatedAt` を現在時刻に更新

- **UnlinkPlayer()**
  - ユーザーからプレイヤーとの紐付けを解除
  - 副作用: `PlayerID = nil`, `UpdatedAt` を現在時刻に更新

#### 不変条件

- `Username` は5文字以上50文字以内の小文字英数字とアンダーバーで、英数字を1文字以上含む
- `FirebaseUID` を保持する場合は空文字や空白のみを許容しない

---

### Player（プレイヤーエンティティ）

#### 概要
CHUNITHM プレイヤーの情報を表すエンティティ。レーティング、レベル、オーバーパワーなどの統計情報を管理します。

#### フィールド

| フィールド名 | 型 | 必須 | 説明 |
|------------|-----|-----|------|
| ID | int | ✓ | プレイヤーID（主キー） |
| UserID | int | ✓ | 所属ユーザーID（外部キー） |
| Name | playername.PlayerName | ✓ | プレイヤー名（値オブジェクト） |
| Level | int | ✓ | プレイヤーレベル |
| OfficialRating | float64 | ✓ | 公式レーティング |
| CalculatedRating | *float64 | - | 計算レーティング |
| NewAverageRating | *float64 | - | 新曲枠平均レーティング |
| BestAverageRating | *float64 | - | ベスト枠平均レーティング |
| ClassEmblemID | *int | - | クラスエンブレムID |
| ClassEmblemBaseID | *int | - | クラスエンブレムベースID |
| Team | *PlayerTeam | - | 所属チーム（未所属・未取得はnil） |
| LastPlayedAt | *time.Time | - | 最終プレイ日時 |
| OverpowerValue | *float64 | - | オーバーパワー値 |
| OfficialOverpower | float64 | ✓ | 公式オーバーパワー値 |
| OfficialOverpowerPercent | *float64 | - | 公式オーバーパワー割合 |
| OverpowerPercent | *float64 | - | オーバーパワー割合（%） |
| DataCollectedAt | *time.Time | - | CHUNITHM-NETからのデータ取得完了日時 |
| CreatedAt | time.Time | ✓ | 作成日時 |
| UpdatedAt | time.Time | ✓ | 更新日時 |
#### 振る舞い（メソッド）

- **HasOfficialMetricsChanged(rating, overpower, overpowerPercent float64) bool**: 公式RATING・公式OVER POWER・公式OP%の組が変化するかを判定する
- **ChangeOfficialMetrics(...)**: 取得日時の単調性を守りつつ公式指標を更新し、必要なら更新前状態を履歴化する
- **PendingMetricHistory() *PlayerMetricHistoryEntry**: 次回の集約保存で追記する公式指標履歴を返す
- **ChangeTeam(team *PlayerTeam)**: 所属チームを変更する。nilはチーム未所属。レーティング計算に影響しないため再計算済みの記録は維持する

#### 不変条件

- `Name` は1文字以上全角8文字以内（半角英数字・半角カタカナ不可）
- `Level` は0以上
- `OfficialRating`, `CalculatedRating` は0.0以上
- `OverpowerPercent` は0.0～100.0の範囲

---

### PlayerMetricHistoryEntry（プレイヤー公式指標履歴）

CHUNITHM-NETから同時に取得した公式RATING・公式OVER POWER・公式OP%のスナップショットを表します。新規取得では3値を常にセットで保持し、いずれかが変化した場合だけ更新前の組を履歴へ保存します。最新値は`Player`に保持します。公式OP%の記録開始前に作成された履歴では公式OP%だけを`null`とします。

| フィールド名 | 型 | 必須 | 説明 |
|------------|-----|-----|------|
| PlayerID | int | ✓ | プレイヤーID |
| OfficialRating | float64 | ✓ | 公式RATING |
| OfficialOverpower | float64 | ✓ | 公式OVER POWER |
| OfficialOverpowerPercent | *float64 | | 公式OP%。記録開始前は`nil` |
| DataCollectedAt | time.Time | ✓ | CHUNITHM-NETからのデータ取得完了日時 |

#### 不変条件

- 新規取得では公式RATING・公式OVER POWER・公式OP%の欠落・`null`は許可しない
- 公式RATING・公式OVER POWER・公式OP%はDB精度に合わせて小数第2位までとする
- 公式OP%は0以上100以下とする
- 初回登録では履歴を作らず、現在値のみを`players`へ保存する
- `DataCollectedAt`のない既存プレイヤーは公式値の取得履歴がないため、最初のデータ登録時に更新前状態を履歴化しない
- 現在より古い取得日時への更新、および同一取得日時で3値のいずれかが異なる公式指標への更新は拒否する
- 1プレイヤーあたり履歴テーブルは最大500件。超過分は `data_collected_at` が古い行から削除する。現在値は `Player` が保持し、この件数に含めない

---

### PlayerRecord（プレイヤー記録エンティティ）

#### 概要
プレイヤーの譜面ごとの記録を表すエンティティ。スコア、ランプ、スロット情報を管理します。

#### フィールド

| フィールド名 | 型 | 必須 | 説明 |
|------------|-----|-----|------|
| PlayerID | int | ✓ | プレイヤーID（複合主キー） |
| ChartID | int | ✓ | 譜面ID（複合主キー） |
| Score | score.Score | ✓ | スコア（値オブジェクト） |
| ClearLampID | int | ✓ | クリアランプID |
| ComboLampID | int | ✓ | コンボランプID |
| FullChainID | int | ✓ | フルチェーンID |
| SlotID | int | ✓ | スロットID |
| SlotOrder | *int | - | スロット内順位 |
| UpdatedAt | time.Time | ✓ | 更新日時 |
| Chart | *Chart | - | 譜面（関連エンティティ） |
| Song | *Song | - | 楽曲（関連エンティティ） |
| ClearLamp | *ClearLampType | - | クリアランプ種別 |
| ComboLamp | *ComboLampType | - | コンボランプ種別 |
| FullChain | *FullChainType | - | フルチェーン種別 |
| Slot | *Slot | - | スロット種別 |
| ChartDifficulty | *ChartDifficulty | - | 譜面難易度 |

#### 振る舞い（メソッド）

##### クエリメソッド

- **IsRanked() bool**
  - このレコードがランキング対象（スロット指定あり）かを判定
  - 返り値: `Slot != nil && Slot.Name != "" && Slot.Name != "none"`

- **SlotKey() string**
  - レコードのスロット種別を示すキーを返す
  - 返り値: ランキング対象の場合は `Slot.Name`、それ以外は空文字列

#### 不変条件

- `Score` は0～1,010,000の範囲
- `PlayerID` + `ChartID` の組み合わせは一意
- `Slot.Name = "none"` のレコードはランキング対象外

---

### Song（楽曲エンティティ）

#### 概要
CHUNITHM の楽曲情報を表すエンティティ。

#### フィールド

| フィールド名 | 型 | 必須 | 説明 |
|------------|-----|-----|------|
| ID | int | ✓ | 楽曲ID（主キー） |
| DisplayID | string | ✓ | 表示用ID（小文字16進16文字） |
| Title | string | ✓ | 楽曲タイトル |
| WikiPageTitle | *string | - | Wikiのページタイトル |
| Reading | *string | - | 読み |
| NameFolderCode | string | ✓ | 楽曲名順フォルダのコード。DBでは name_folder_id を保持 |
| Artist | string | ✓ | アーティスト名 |
| GenreID | *int | - | ジャンルID |
| BPM | *int | - | BPM（テンポ） |
| ReleasedAt | *time.Time | - | リリース日 |
| OfficialIdx | string | ✓ | 公式インデックス |
| Jacket | *string | - | ジャケット画像URL |
| Charts | []*Chart | - | この楽曲に紐づく譜面リスト |
| MaxChartConst | float64 | - | 全譜面のうち最大の譜面定数（ドメインサービスで算出） |
| IsMaxOPUnknown | bool | ✓ | MASTER/ULTIMAに未判明定数が含まれる場合true（ドメインサービスで算出） |
| OpTargetDifficultyID | int | ✓ | OP対象難易度ID |
| IsWorldsend | bool | ✓ | WORLD'S END楽曲フラグ |
| IsNew | bool | ✓ | 最新の2週間ごとの更新で追加された楽曲かどうか（レーティングの新曲枠の判定には使わない） |
| IsDeleted | bool | ✓ | 削除フラグ |
| UpdatedAt | *time.Time | - | 最終更新日時 |

#### 振る舞い（メソッド）

##### クエリメソッド

- **IsActive() bool**
  - 楽曲が有効（削除されていない）かを判定
  - 返り値: `!IsDeleted`

##### コマンドメソッド

- **Delete()**
  - 楽曲を論理削除
  - 副作用: `IsDeleted = true`

- **Restore()**
  - 楽曲の論理削除を解除
  - 副作用: `IsDeleted = false`

#### 不変条件

- `DisplayID` は一意
- `Title`, `Artist` は非空
- `BPM` は正の整数

---

### Chart（譜面エンティティ）

#### 概要
楽曲の譜面情報を表すエンティティ。難易度、譜面定数、ノーツ数を管理します。

#### フィールド

| フィールド名 | 型 | 必須 | 説明 |
|------------|-----|-----|------|
| ID | int | ✓ | 譜面ID（主キー） |
| SongID | int | ✓ | 楽曲ID（外部キー） |
| DifficultyID | int | ✓ | 難易度ID（BASIC, ADVANCED, EXPERT, MASTER, ULTIMA） |
| Const | chartconstant.ChartConstant | ✓ | 譜面定数（値オブジェクト） |
| IsConstUnknown | bool | ✓ | 譜面定数が未確定かどうか |
| Notes | *notes.Notes | - | ノーツ数（値オブジェクト） |
| NotesDesigner | *string | - | 譜面製作者名 |
| UpdatedAt | *time.Time | - | 最終更新日時 |

#### 振る舞い（メソッド）

- **ChangeConstant(constant chartconstant.ChartConstant, isConstUnknown bool) error**: 譜面定数と定数不明状態を変更する。現在の `Const` が属する公式表示レベル帯（10以上は "15" なら 15.0〜15.4、"15+" なら 15.5〜15.9、10未満は n.0 / n.5 の1点）から外れる定数は `ErrChartConstantOutOfLevel` で拒否し、状態を変更しない

#### 不変条件

- `Const` は1.0～16.0の範囲（通常譜面の場合）
- `Const` は常に公式表示レベル帯に収まる（楽曲バッチが新規譜面・大型更新時に表示レベル帯へ揃え、`ChangeConstant` はレベル帯から外れた定数を拒否する）。このため現在の `Const` から公式表示レベルを一意に判定できる
- `Notes` は0以上の整数
- `SongID` + `DifficultyID` の組み合わせは一意

---

### WorldsendChart（WORLD'S END譜面エンティティ）

#### 概要
WORLD'S END 楽曲に対する専用譜面情報を表すエンティティ。通常譜面の `Chart` とは別に管理します。

#### フィールド

| フィールド名 | 型 | 必須 | 説明 |
|------------|-----|-----|------|
| ID | int | ✓ | WORLD'S END譜面ID（主キー） |
| SongID | int | ✓ | 楽曲ID（外部キー） |
| LevelStar | *levelstar.LevelStar | - | WORLD'S ENDレベル（1〜5） |
| Attribute | *string | - | WORLD'S END属性 |
| Notes | *notes.Notes | - | ノーツ数 |

#### 振る舞い（メソッド）

現在、振る舞いメソッドなし（データ保持のみ）。

#### 不変条件

- WORLD'S END は1曲につき1譜面のみ
- `LevelStar` は 1〜5 の範囲
- `Notes` は0以上の整数

---

### PlayerTeam（所属チーム）

#### 概要
プレイヤーデータで観測した所属チームで、`Player` の一部として保存します。チームはChuniSupport上で独立した集約として管理せず、同じチームコードを持つプレイヤーの集まりとして扱います。そのため、メンバーがいなくなればチームも自然に消えます。チーム名は変更できるため、チームの識別にはチームコード（`teamcode.TeamCode`）を使います。

#### フィールド

| フィールド名 | 型 | 必須 | 説明 |
|------------|-----|-----|------|
| code | teamcode.TeamCode | ✓ | チームコード（大文字英数字6桁） |
| name | string | ✓ | 観測したチーム名（前後の空白を除去、1〜64コードポイント） |
| color | *string | - | チームエンブレムのカラー（`normal`、`gold` など英小文字・数字・`_`・`-`の16文字以内。取得できなかった場合はnil） |

#### 振る舞い（メソッド）

- **NewPlayerTeam(code, name, color)**: 観測したチーム情報を検証して生成する
- **Code() / Name() / Color()**: 各値を参照する

#### プレイヤーデータ登録時の扱い

| `team` の内容 | 扱い |
|------------|------|
| なし（`null`・名前もコードも空） | チーム未所属として `Player.Team` をnilにする |
| 名前はあるがコードがない | 所属先を特定できないため保存済みの所属を維持する（旧ブックマークレットやチームTOPの取得失敗） |
| コードあり | `Player.Team` に設定する。コード・名前・カラーが不正な場合は登録全体を検証エラーにする |

チーム名とカラーはプレイヤーごとに保存するため、チーム名の変更前後のデータが混在する間はメンバーによって値が異なることがあります。チームとして1つの名前を表示する場合は、メンバーのうち `data_collected_at` が最も新しいプレイヤーの値を使う想定です。

---

### その他のエンティティ

以下のエンティティは主にマスターデータとして機能します：

- **AccountType**: アカウント種別（一般、管理者など）
- **ChartDifficulty**: 譜面難易度（BASIC, ADVANCED, EXPERT, MASTER, ULTIMA）
- **ClearLampType**: クリアランプ種別（FAILED, CLEAR, HARD, BRAVE, ABSOLUTE, CATASTROPHY）
- **ComboLampType**: コンボランプ種別（NONE, FULL COMBO, ALL JUSTICE）
- **FullChainType**: フルチェーン種別（NONE, FULL CHAIN GOLD, FULL CHAIN PLATINUM, FULL CHAIN RAINBOW）
- **Genre**: 楽曲ジャンル
- **Slot**: レーティング枠種別（none, best, best_candidate, new, new_candidate）
- **ClassEmblem**: クラスエンブレム（称号）
- **ClassEmblemBase**: クラスエンブレムベース（称号の基礎デザイン）
- **APIToken**: API認証トークン
- **AchievementType**: 目標の成果種別マスタ（`rank_count`, `score_count`, `rating_count` 等）

---

### Goal（目標エンティティ）

#### 概要
ユーザーが設定する目標を表すエンティティ。成果種別（`achievement_type`）と対象譜面の絞り込み条件（`attributes`）を持ち、達成状況の追跡に使用されます。1ユーザーあたり最大300件まで作成可能です。

#### フィールド

| フィールド名 | 型 | 必須 | 説明 |
|------------|-----|-----|------|
| ID | uint32 | ✓ | 目標ID（主キー、自動採番） |
| UserID | int | ✓ | 所属ユーザーID（外部キー） |
| GroupID | *uint32 | - | 所属目標グループID。nilは未分類 |
| Title | string | ✓ | 目標タイトル（trim後30文字以内、空文字不可、制御文字不可） |
| AchievementTypeID | int | ✓ | 成果種別ID（`achievement_types.id` への外部キー） |
| AchievementType | string | - | 成果種別コード（DBには永続化されない。マスタ逆引きで出力時に解決） |
| AchievementParams | []byte | ✓ | 成果種別ごとの可変パラメータ（JSON） |
| Attributes | []byte | ✓ | 対象譜面の絞り込み条件（JSON） |
| InvertValue | bool | ✓ | 実数値表示用反転フラグ（サーバー側の達成判定には不使用） |
| InvertPercentage | bool | ✓ | パーセンテージ表示用反転フラグ（サーバー側の達成判定には不使用） |
| SortOrder | uint16 | ✓ | 同一グループ内での表示順（1から始まる連番） |
| CreatedAt | time.Time | ✓ | 作成日時 |

#### 振る舞い（メソッド）

- `GoalArrangement.Reorder(groupID, orderedGoalIDs)`: 指定グループ内の全目標を並び替える
- `GoalArrangement.Move(id, destinationGroupID)`: 移動元を詰め、移動先末尾へ目標を移動する
- `GoalArrangement.Remove(id)`: 目標を取り除き、同じグループの順番を詰める
- `GoalArrangement.RemoveGroup(groupID)`: 削除対象グループの目標を未分類末尾へ移動する

#### 不変条件

- `Title` はtrim後に1文字以上30文字（ルーン単位）以内。制御文字を含まない
- `AchievementTypeID` は `achievement_types` テーブルに存在するIDであること（DBの外部キー制約が最終防衛）
- `AchievementParams` は `AchievementType` に対応する構造のJSON
- `Attributes` は許可キー（`diff`, `chart_target`, `const`, `const_filter_mode`, `genre`, `ver`）のみを含むJSON。空オブジェクト `{}` は許可
- 同一ユーザー・同一グループ（未分類を含む）の `SortOrder` は1から所属目標件数までの連番。作成・削除・移動・並び替え時にユーザー行ロック下で更新する
- 1ユーザーあたり最大300件（`GoalMaxPerUser` 定数で管理）

#### `AchievementParams` の型整合ルール

`achievement_type` と `achievement_params` の構造は厳密に対応しなければなりません。不一致は不正入力として4xxエラーを返します。詳細な仕様は `docs/API.md` の「`achievement_params` 仕様」を参照してください。

`rating_count` は0.01以上・小数第2位までの `rating` と、相互排他な `count` / `remaining` / `percent` を持ちます。動的上限は属性一致・譜面定数既知・「譜面定数 + 2.15 >= rating」をすべて満たす通常譜面数です。比較は0.01単位の整数で行い、到達可能譜面が0件の作成・更新を拒否します。

#### `Attributes` の仕様

| キー | 型 | 説明 |
|---|---|---|
| `diff` | `integer` | 難易度ID（`difficulties.id` と同値、1〜5）。IDの数値は順序を表すが、`genre`/`ver` とは異なり固定の順序 |
| `chart_target` | `string` | `"OP_TARGET"` の場合、曲ごとの理論OVER POWER対象譜面のみを対象にする。`diff` との同時指定は不可 |
| `const` | `object` | 譜面定数レンジ（`min`/`max`。`float64`、小数1桁）。有効範囲: `1.0 ≤ min, max ≤ 16.0` |
| `const_filter_mode` | `string` | `const` の入力方法（`"level"` / `"number"`）。再編集時の入力方法の復元にのみ使い、対象譜面の絞り込みには使わない。省略時は `"number"` として扱う。`rainbow_count` では指定不可 |
| `genre` | `integer` | ジャンルマスタID（単値）。IDの数値は順序を表さない |
| `ver` | `integer` | バージョンマスタID（単値）。IDの数値は順序を表さない |

`genre` / `ver` のIDは**存在確認（一致判定）のみに使用**し、IDの数値による順序比較・レンジ判定は行ってはなりません。

#### DB設計の補足

- `achievement_params` / `attributes` はDB上ではJSON型で保存されます
- DB保存時はコンパクトJSON（インデントなし）で、バリデーション済み構造体から再エンコードしたJSONを保存します（入力原文をそのまま保持しません）
- `updated_at` / 達成日時カラムは持ちません（楽曲追加により達成状態が揺らぐ可能性があるため）
- 一覧はグループ順、グループ内の `sort_order` 順、未分類の順で返し、`created_at` は作成日時としてのみ保持します
- `sort_order` に一意制約は付与しない。連番不変条件はユーザー行ロック下で直列化し、`GoalArrangement`集約を単一更新で保存する

---

### GoalGroup（目標グループエンティティ）

ユーザーが作成する目標の分類です。空グループを保持でき、1ユーザー最大20件です。名称は `GoalGroupName` 値オブジェクトとしてtrim後1〜30文字・制御文字禁止を保証し、同一ユーザー内で重複できません。`SortOrder` はユーザー内で1からの連番です。未分類はGoalGroupとして永続化せず、`Goal.GroupID == nil` で表し、常に表示上の末尾に配置します。

グループ削除時は所属目標を削除せず、並び順を保って未分類末尾へ移動します。`goals(user_id, group_id)` から `goal_groups(user_id, id)` への複合外部キーにより、別ユーザーのグループを参照できません。

---

### UserProfile（ユーザープロフィール集約）

User集約やPlayerとは独立して、正の所有ユーザーIDと `profilecomment.ProfileComment` を保持します。コンストラクタ `NewUserProfile` で所有者とコメントを検証し、`UserID()` / `Comment()` で参照します。将来のプロフィール項目はこの集約に追加します。

`user_profiles` の主キーは `user_id` です。未設定は行なしで表し、空文字やNULLのコメントは保存しません。ユーザー物理削除時は外部キーのCASCADEで削除し、プレイヤー連携解除では残します。既存Userの保存処理や `updated_at`、データ移行の対象には含めません。

閲覧時は既存プロフィール取得と共通の `usecase/user_access.go` の検索・認可処理を使います。非公開ユーザーの閲覧は本人と相互フレンドだけに許可し、非公開と存在しないユーザーはAPIでは同じ404にします。

---

### XAccount（連携中の X アカウント）

ユーザーが連携している X アカウントの数値ユーザーIDとユーザー名（`@` を除く）を、ユーザーごとに1件保持します。値は X API の `GET /2/users/me` が返したものだけで、Firebase に連携済みの X の数値ユーザーIDと一致した場合にだけ保存します。数値IDは20桁以内の数字、ユーザー名は50文字以内の英数字とアンダースコアに限り、それ以外は生成時に拒否します。

X の連携を解除・変更しても自動では消えないため、表示側は数値IDを現在の連携先と照合してから使います。他のユーザーへの公開設定（`user_x_accounts.is_public`、既定は非公開）は永続化層だけで保持し、取得し直しても維持します。数値IDが変わった場合は非公開に戻します。

---

### GoalArrangement（目標配置集約）

#### 概要

1ユーザーが所有する全Goalのグループ所属とグループ内表示順を管理する集約です。

#### 不変条件

- 内包するすべてのGoalは同一ユーザーに属する
- Goal IDは集約内で重複しない
- グループ内のGoal IDは重複せず、`Reorder`は指定グループの全IDを1回ずつ指定した場合のみ成功する
- 移動先グループへの追加位置は常に末尾
- 既存の`SortOrder`に不整合があっても、一覧取得順を正として次回の変更時にグループ単位で正規化する

---

### RatingBand（レーティング帯マスタ）

#### 概要
レーティング帯の範囲を定義するマスターデータエンティティ。統計データの集計軸として使用されます。

#### フィールド

| フィールド名 | 型 | 必須 | 説明 |
|------------|-----|-----|------|
| ID | int | ✓ | レーティング帯ID（主キー） |
| Label | string | ✓ | 表示ラベル（例: "15.0", "17.7+"） |
| MinInclusive | *float64 | - | 下限（含む）。nilの場合は下限なし |
| MaxExclusive | *float64 | - | 上限（含まない）。nilの場合は上限なし |
| SortOrder | int | ✓ | 表示順序 |

#### 不変条件

- `Label` は非空
- `MinInclusive` と `MaxExclusive` の両方がnilであってはならない
  - **例外**: `ID = 0` (ラベル "ALL") は全プレイヤー統計を表す特殊行であり、レーティング帯範囲を持たないため、両方nilを許容します
- レーティング帯は 0.1刻みで定義（15.00未満、15.00～17.60、17.70+）
- 判定式: `MinInclusive <= rating < MaxExclusive`

---

### ChartStatsByRatingBand（譜面×レーティング帯統計）

#### 概要
譜面ごとのレーティング帯別統計データを表すエンティティ。プレイヤーのランク分布、コンボランプ分布、クリアランプ分布、平均スコア、中央スコアを管理します。

#### フィールド

| フィールド名 | 型 | 必須 | 説明 |
|------------|-----|-----|------|
| ChartID | int | ✓ | 譜面ID（複合主キー） |
| RatingBandID | int | ✓ | レーティング帯ID（複合主キー） |
| Rank | ChartRankStats | ✓ | ランク別人数統計 |
| Combo | ChartComboStats | ✓ | コンボランプ別人数統計 |
| Clear | ChartClearStats | ✓ | クリアランプ別人数統計 |
| AverageScore | *float64 | - | レーティング帯別平均スコア（レコード数0件の場合はnil） |
| MedianScore | *float64 | - | レーティング帯別中央スコア（レコード数0件の場合はnil） |
| PlayerCount | int | ✓ | レーティング帯別プレイヤー数 |

#### 不変条件

- `ChartID` + `RatingBandID` の組み合わせは一意
- `AverageScore` は 0.0～1,010,000.0 の範囲（nilを除く）
- `MedianScore` は 0.0～1,010,000.0 の範囲（nilを除く）
- 人数カウント（Rank, Combo, Clear）は非負整数

#### 統計データの仕様

- **レーティング帯の判定基準**: プレイヤーの「ベスト枠平均レーティング」を小数点1桁で切り捨てた値
- **平均スコアの計算**: 各レーティング帯のプレイヤーレコードのスコア平均値（AVG）
- **中央スコアの計算**: 各レーティング帯のプレイヤーレコードのスコア中央値
- **NULL値の扱い**: 該当レーティング帯にレコードが0件の場合、`AverageScore` と `MedianScore` は `nil`
- **更新タイミング**: 統計データは定期バッチで更新され、過去データは保持しない

---

### ChartRankStats（ランク別人数統計）

#### 概要
譜面のランク別人数を表す値オブジェクト。

#### フィールド

| フィールド名 | 型 | 説明 |
|------------|-----|------|
| AAAL | int | AAA以下人数 |
| S | int | S人数 |
| SP | int | S+人数 |
| SS | int | SS人数 |
| SSP | int | SS+人数 |
| SSS | int | SSS人数 |
| SSSP | int | SSS+人数 |
| Max | int | 理論値（1,010,000点）人数 |

---

### ChartComboStats（コンボランプ別人数統計）

#### 概要
譜面のコンボランプ別人数を表す値オブジェクト。

#### フィールド

| フィールド名 | 型 | 説明 |
|------------|-----|------|
| None | int | コンボランプなし人数 |
| FC | int | FULL COMBO人数 |
| AJ | int | AJCを除くALL JUSTICE人数 |
| AJC | int | ALL JUSTICEかつ1,010,000点の人数 |

`AJ` と `AJC` は排他的に集計します。

---

### ChartClearStats（クリアランプ別人数統計）

#### 概要
譜面のクリアランプ別人数を表す値オブジェクト。

#### フィールド

| フィールド名 | 型 | 説明 |
|------------|-----|------|
| Failed | int | FAILED人数 |
| Clear | int | CLEAR人数 |
| Hard | int | HARD人数 |
| Brave | int | BRAVE人数 |
| Absolute | int | ABSOLUTE人数 |
| Catastrophy | int | CATASTROPHY人数 |

---

## 値オブジェクト一覧

### teamcode.TeamCode

- CHUNITHM-NETのチームTOPに表示されるチームコード。大文字英数字6桁（`^[A-Z0-9]{6}$`）に限る。
- 取得処理の不具合を隠さないよう、小文字や前後の空白は正規化せずに拒否します。
- `String()` で値を参照します。テストでは `teamcodetest.New(tb, value)` を使用します。

### profilecomment.ProfileComment

- `NewProfileComment(value string)` は `strings.TrimSpace` により前後の空白を除去します。
- 正規化後1〜100 Unicodeコードポイント。空は生成不可、ユースケース側で行削除にします。
- 不正なUTF-8、制御文字（改行・タブを含む）、Unicodeの行区切り・段落区切りを拒否します。判定は前後の空白除去後に行います。
- `String()` で正規化済みの値を参照します。テストでは `profilecommenttest.New(tb, value)` を使用します。

### username.UserName

#### 概要
ユーザー名を表す値オブジェクト。不変かつバリデーションを持ちます。

#### 制約

- 5文字以上50文字以内
- 小文字英数字とアンダーバーのみ（`^[a-z0-9_]*[a-z0-9][a-z0-9_]*$`）
- 英数字を1文字以上含む（アンダーバーのみは不可）
- 空文字列は不可

#### ファクトリメソッド

- `NewUserName(value string) (UserName, error)`: バリデーション付き生成
- テストでは `usernametest.New(tb testing.TB, value string) UserName` を利用する（生成に失敗した場合はテストを失敗させる。本番パッケージに panic する Must 系コンストラクタは置かない）

#### メソッド

- `String() string`: 文字列値を取得
- `Value() (driver.Value, error)`: DB保存用（driver.Valuer実装）
- `Scan(src any) error`: DB読み込み用（sql.Scanner実装）
- `MarshalJSON() ([]byte, error)`: JSON出力用
- `UnmarshalJSON(data []byte) error`: JSON入力用

---

### playername.PlayerName

#### 概要
プレイヤー名を表す値オブジェクト。

#### 制約

- 1文字以上8文字以内（UTF-8のルーン数でカウント）
- 空文字列は不可
- 半角英数字（a-z, A-Z, 0-9）を含まない
- 半角カタカナ（U+FF61〜U+FF9F）を含まない

#### ファクトリメソッド

- `NewPlayerName(value string) (PlayerName, error)`: バリデーション付き生成
- テストでは `playernametest.New(tb testing.TB, value string) PlayerName` を利用する（生成に失敗した場合はテストを失敗させる）

#### メソッド

- `String() string`
- `Value() (driver.Value, error)`
- `Scan(src any) error`
- `MarshalJSON() ([]byte, error)`
- `UnmarshalJSON(data []byte) error`

---

### score.Score

#### 概要
スコア値を表す値オブジェクト。CHUNITHMのスコア範囲を保証します。

#### 制約

- 型: `uint32`
- 範囲: 0～1,010,000
- 負の値は不可
- 1,010,000を超える値は不可

#### ファクトリメソッド

- `NewScore(value uint32) (Score, error)`: バリデーション付き生成

#### メソッド

- `Value() (driver.Value, error)`: int64に変換してDB保存
- `Scan(value any) error`: int64/[]byte/stringからパース


---

### chartconstant.ChartConstant

#### 概要
譜面定数を表す値オブジェクト。

#### 制約

- 型: `float64`
- 範囲: 1.0～16.0。NaN・無限大は不可
- WORLD'S ENDなど定数を持たない譜面は `*ChartConstant` の `nil` で区別し、0.0を生成しない
- `charts.const` は必須。DBでも1.0～16.0を制約とし、範囲外の既存値があると制約の追加は失敗する
- 制約の適用前は `SELECT id, const FROM charts WHERE const < 1.0 OR const > 16.0;` で確認し、正しい定数を確認して修正する
- ランキング・スコア比較APIでは、WORLD'S ENDの `const` を省略する
- 0.1刻みで管理

#### ファクトリメソッド

- `NewChartConstant(value float64) (ChartConstant, error)`: バリデーション付き生成

#### メソッド

- `Float64() float64`: float64値を取得
- `Value() (driver.Value, error)`: 文字列に変換してDB保存
- `Scan(value any) error`: float64/[]byte/int64から検証付きで読み込む。NULLは拒否

---

### notes.Notes

#### 概要
ノーツ数を表す値オブジェクト。

#### 制約

- 型: `int`
- 範囲: 0以上の整数

#### ファクトリメソッド

- `NewNotes(value int) (Notes, error)`: バリデーション付き生成

#### メソッド

- `Int() int`: int値を取得
- `Value() (driver.Value, error)`
- `Scan(value any) error`

---

### displayid.DisplayID

#### 概要
楽曲の表示IDを表す値オブジェクト。

#### 制約

- 形式: 小文字16進16文字（`^[0-9a-f]{16}$`）
- 空文字列は不可

#### ファクトリメソッド

- `NewDisplayID(value string) (DisplayID, error)`: バリデーション付き生成

#### メソッド

- `String() string`
- `Value() (driver.Value, error)`
- `Scan(src any) error`

---

## ドメインサービス

### domain/service パッケージ

#### 概要
CHUNITHMのレーティングおよびオーバーパワー計算ロジックを提供するドメインサービス。

#### 提供関数

##### AggregateSongCharts

```go
func AggregateSongCharts(charts []*entity.Chart) SongAggregation
```

- **概要**: 譜面リストから楽曲の最大譜面定数、MAXOP確度、OP対象難易度を計算する
- **引数**:
  - `charts`: 楽曲に紐づく譜面リスト
- **返り値**: `SongAggregation`（`MaxChartConst float64`, `IsMaxOPUnknown bool`, `OpTargetDifficultyID int`）
- **判定ルール**:
  - `MaxChartConst`: 全譜面のうち最大の定数値
  - `OpTargetDifficultyID`: 理論値OVER POWERが最大となる譜面の難易度ID。同じ定数の場合は難易度IDが大きい譜面を採用する
  - `IsMaxOPUnknown`: MASTER(ID=4)またはULTIMA(ID=5)の譜面に`is_const_unknown=true`が1件でも含まれればtrue。EXPERT以下のunknownは対象外

##### ApplyAggregation

```go
func ApplyAggregation(song *entity.Song)
```

- **概要**: 楽曲エンティティの譜面リストから集約結果を計算し、`MaxChartConst`、`IsMaxOPUnknown`、`OpTargetDifficultyID`をエンティティに適用する

##### CalcSingleRating

```go
func CalcSingleRating(score uint32, chartConst float64) float64
```

- **概要**: 指定されたスコアと譜面定数から単曲レーティングを計算
- **引数**:
  - `score`: プレイヤーのスコア（0～1,010,000）
  - `chartConst`: 譜面定数
- **返り値**: 単曲レーティング（0.0以上）

**計算式**:

| ランク | スコア範囲 | 計算式 |
|-------|-----------|--------|
| SSS+ | 1,009,000～ | 譜面定数 + 2.15 |
| SSS | 1,007,500～ | 譜面定数 + 2.0 + (score - 1,007,500) / 100 * 0.01 |
| SS+ | 1,005,000～ | 譜面定数 + 1.5 + (score - 1,005,000) / 50 * 0.01 |
| SS | 1,000,000～ | 譜面定数 + 1.0 + (score - 1,000,000) / 100 * 0.01 |
| S+ | 990,000～ | 譜面定数 + 0.6 + (score - 990,000) / 250 * 0.01 |
| S | 975,000～ | 譜面定数 + (score - 975,000) / 2500 * 0.1 |
| AAA | 950,000～ | 譜面定数 - 1.67 + (score - 950,000) / 150 * 0.01 |
| AA | 925,000～ | 譜面定数 - 3.34 + (score - 925,000) / 150 * 0.01 |
| A | 900,000～ | 譜面定数 - 5.0 + (score - 900,000) / 150 * 0.01 |
| BBB | 800,000～ | (譜面定数 - 5.0) / 2 + (score - 800,000) / (2000 / (譜面定数 - 5)) * 0.01 |
| C | 500,000～ | (score - 500,000) / (6000 / (譜面定数 - 5)) * 0.01 |
| D | ～500,000 | 0 |

##### CalcSingleOverpower

```go
func CalcSingleOverpower(score uint32, chartConst float64, comboLampID int) float64
```

- **概要**: 指定されたスコア、譜面定数、コンボランプから単曲オーバーパワーを計算
- **引数**:
  - `score`: プレイヤーのスコア（0～1,010,000）
  - `chartConst`: 譜面定数
  - `comboLampID`: コンボランプID（1=なし、2=FC、3=AJ）
- **返り値**: 単曲オーバーパワー（0.0以上）

**コンボランプ補正**:

- AJC（スコア = 1,010,000）: +1.25（ALL JUSTICE ボーナスの代わり。同時加算しない）
- ALL JUSTICE（AJC以外）: +1.0
- FULL COMBO: +0.5
- なし: +0

詳細なランク別計算式は [OVER POWER計算](overpower_calculation.md) を参照してください。

**精度**:
- S以上: 0.005単位（小数点以下3桁目を切り捨て）
- S未満: 0.05単位（小数点以下2桁目を切り捨て）

---

## アーキテクチャ上の注意事項

### エンティティの純粋性

- エンティティは `db` タグや `json` タグを持たない
- インフラストラクチャ層の関心事（DB永続化、JSON変換）はエンティティから分離
- `internal/infra/models` パッケージでデータモデルを定義し、`ToEntity()/FromEntity()` マッパーで変換

### 値オブジェクトの責務

- ドメインの制約をコンストラクタでバリデーション
- 不変性を保証（フィールドは非公開）
- `driver.Valuer`, `sql.Scanner` を実装してDB永続化をサポート
- `json.Marshaler`, `json.Unmarshaler` を実装してJSON変換をサポート

### 集約境界

- **User**: 集約ルート。プライバシー設定、Firebase UID連携、プレイヤー紐付けはUserが管理
- **Player**: 別の集約。UserとはIDで参照（直接の親子関係を持たない）
- **PlayerRecord**: Playerの子エンティティではなく、独立したエンティティとして扱う（Chart/Songとの多対多の関係を持つため）

### リポジトリパターン

この節の `Save(ctx, entity)` は概念上の表記です。実際の引数は、`exec` の有無を含め各リポジトリのインターフェースに従います。

- 集約ルートごとにリポジトリを定義
- `Save(ctx, entity)` メソッドで集約全体を永続化（INSERT/UPDATE判定は内部で実施）
- 状態変更はエンティティのコマンドメソッドで行い、`Save(ctx, entity)` で永続化

## UserDataTransferSnapshot集約

UserDataTransferSnapshotは、ユーザーに属するプレイヤー、通常譜面・WORLD'S ENDの現在レコードと履歴、公式指標履歴、コースの現在記録と履歴、称号、お気に入り、未解禁楽曲、目標、保存済みフィルタを一括移行する集約です。

移行ファイルにはサーバー固有IDを含めません。楽曲とコースはofficial_idx、譜面はofficial_idxと大文字の難易度名、各種マスターは名称で参照します。目標属性のdiff、genre、verも名称へ外部化し、移行先で一括解決します。name_folderは楽曲名順フォルダのコードのまま移行します。称号タイプは移行先マスターから名称で解決し、称号本体が存在しない場合は移行データの名称、称号タイプ、画像URLから追加します。

集約は件数上限、キーと時刻の重複、表示順、スロット順、値域、UTC時刻、非nil配列を検証します。移行先ではユーザー行をロックし、プレイヤー・目標・目標グループ・保存済みフィルタがないことを再確認してから、全セクションを一つのトランザクションで保存します。

### 楽曲名順フォルダマスタ（name_folders）

楽曲名順の選択肢を管理するマスタです。各楽曲は `songs.name_folder_id` で必ず1つのフォルダに所属します。この外部キーは NOT NULL で、DBの数値IDは内部でのみ使用します。ドメインエンティティと楽曲APIレスポンスではフォルダの固定コードを使います。

| カラム | 型 | 制約・用途 |
| --- | --- | --- |
| id | TINYINT UNSIGNED | 主キー。DB内部でのみ使用 |
| code | VARCHAR(10) | NOT NULL、一意、大文字の固定コード。ASCIIの大文字・小文字を区別 |
| name | VARCHAR(20) | NOT NULL、一意、表示名 |
| sort_order | TINYINT UNSIGNED | NOT NULL、一意、表示順 |

あ行〜わ行のカナ10行、ABCD〜UVWXYZの英字6群、数字の1件を、筐体の楽曲名順と同じこの順の表示順で保持します。API起動時に読み込まれ、全体マスタAPIと専用一覧APIで公開されます。

楽曲登録時、`title` または `reading` の変更時、および楽曲収集バッチによる更新時に所属コードを判定して同期します。`reading` の前後空白を除去した結果が空なら `title` を使い、選んだ文字列も前後空白を除去してから Unicode NFKC 正規化し、先頭文字で分類します。判定は次の文字だけに一致させ、大小文字変換、ひらがなからカタカナへの変換、濁点・半濁点の除去は行いません。

| code | 判定する先頭文字 |
| --- | --- |
| ABCD | ABCD |
| EFGH | EFGH |
| IJKL | IJKL |
| MNOP | MNOP |
| QRST | QRST |
| UVWXYZ | UVWXYZ |
| A | アイウエオ |
| KA | カキクケコ |
| SA | サシスセソ |
| TA | タチツテト |
| NA | ナニヌネノ |
| HA | ハヒフヘホ |
| MA | マミムメモ |
| YA | ヤユヨ |
| RA | ラリルレロ |
| WA | ワヰヱヲン |
| NUMBER | 上記以外 |

DBの初期値は「数字」フォルダです。既存楽曲の初回所属設定は通常の楽曲収集バッチで行い、読み・曲名が変わらない楽曲も正しい所属へ更新します。`name_folder_code` は楽曲APIの読み取り専用項目で、楽曲の登録・更新リクエストでは受け付けません。API起動時に既存楽曲の所属を補完しません。
