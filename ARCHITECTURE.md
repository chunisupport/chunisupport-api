# アーキテクチャ概要

このプロジェクトは、クリーンアーキテクチャの原則に部分的に従ったレイヤードアーキテクチャを採用しています。各レイヤーは責務に応じて分割されており、コードの見通しを良くし、保守性とテストの容易性を高めることを目的としています。

依存関係の方向は以下の通りです。

`handler` -> `usecase` -> `repository` (interface) <- `repository` (implementation)

## ディレクトリ構成と各レイヤーの責務

プロジェクトの主要なビジネスロジックは `internal` ディレクトリ内に配置されています。

```
internal/
├── app/         # アプリケーション層: ルーティング、ミドルウェア、DIコンテナ
├── config/      # 設定情報の読み込み
├── domain/      # ドメインモデルとリポジトリインターフェース
│   ├── constants/ # ドメイン定数
│   ├── entity/  # エンティティ（純粋なドメインモデル、db/jsonタグなし）
│   ├── featureflag/ # 環境やYAMLに依存しない機能名と読み取り専用フラグ集合
│   ├── masterdata/ # マスタデータ型
│   ├── vo/      # 値オブジェクト
│   ├── service/  # レーティング計算ドメインサービス
│   ├── songbatch/ # 楽曲データ収集バッチの業務ルールと取り込み用エンティティ・値オブジェクト
│   ├── songcatalog/ # 楽曲・譜面と更新時刻を同じ世代として扱う不変スナップショット
│   ├── chartstatsbatch/ # 譜面統計バッチの集計規則
│   └── repository/ # リポジトリインターフェース
├── dto/         # データ転送オブジェクト（API入出力用）
├── goaljson/    # 目標の条件（JSON）とドメインの値オブジェクトの変換
├── info/        # アプリケーションの基本情報
├── infra/       # インフラストラクチャ層
│   ├── db/      # データベース接続管理
│   ├── firebaseauth/ # Firebase IDトークン検証・連携プロバイダの照会
│   ├── openaimoderation/ # OpenAI Moderation API 呼び出し（プロフィールコメントの内容判定）
│   ├── models/  # データベース永続化用モデル（db/jsonタグあり）
│   ├── repository/ # リポジトリ実装
│   ├── logger/  # ロギング実装
│   ├── masterdata/ # マスターデータプリロード
│   ├── songbatch/ # 楽曲データ収集バッチの取得・取り込み・統合（SQLiteワークスペース）
│   ├── transaction/ # トランザクション管理
│   └── xapi/    # X API 呼び出し（本人情報の取得）
├── usecase/     # ユースケース層: アプリケーションのビジネスロジック
└── utils/       # 汎用的なユーティリティ関数
```

### `internal/app` - アプリケーション層

- **役割**: HTTPサーバーの起動、ルーティング、ミドルウェアの設定、依存性注入（DI）など、アプリケーションのセットアップに関連する処理を担当します。
- **具体例**: `echo`フレームワークのインスタンス化、各エンドポイントとハンドラメソッドの紐付け、CORSやロガーといったミドルウェアの適用。

### `internal/domain` - ドメイン層

- **役割**: アプリケーションの中核となるビジネスルールとデータ構造を定義します。このプロジェクトで最も重要な層です。
- **`entity`**: アプリケーションで扱うエンティティ（例: `User`, `Player`）を定義します。**ドメインの純粋性を保つため、`db`タグや`json`タグは一切含まれません**。エンティティは振る舞いメソッド（例: `User.HasLinkedFirebase()`, `PlayerRecord.IsRanked()`）を持ち、ビジネスロジックをカプセル化します。
- **`vo`**: 値オブジェクト（Value Object）を定義します。エンティティの属性を型安全に表現し、不変性とバリデーションを保証します（例: `username.UserName`, `score.Score`）。
- **`repository`**: データベースなどへの永続化処理を抽象化するためのインターフェースを定義します。具体的な実装は`infra/repository`層が担当します。全メソッドは `context.Context` を第一引数に取ります。
- **`service`**: CHUNITHM特有のレーティング計算ロジックを提供するドメインサービスです（例: `CalcSingleRating`, `CalcSingleOverpower`）。

### `internal/usecase` - ユースケース層

- **役割**: アプリケーション固有のビジネスロジックを実装します。複数のリポジトリを組み合わせて、一つのユースケースを形成します。トランザクション管理やDTO変換など、アプリケーション層の関心事を扱います。
- **具体例**: ユーザー登録処理において、リクエストを受け取り、`UserRepository` を通じてユーザーを保存し、結果を返す、といった一連の流れを実装します。
- **注意**: ドメインロジック自体は `domain` 層に配置し、ここではユースケースの orchestration に集中します。

chunirec互換APIのユーザー・レコード取得は、`ChunirecUsecase`が公開範囲を判定した後、`domain/repository`の`ChunirecQueryService`を利用します。プロフィールと通常譜面レコードは、それぞれレスポンスに必要な列だけを1回のSQLで取得します。プロフィールの称号はスロット1に限定し、レコードのジャンル・難易度・ランプの名称と難易度の表示順は、マスタ表をJOINせずプリロード済みマスタから解決します。単曲レーティングにはドメインサービスを使用します。

楽曲・譜面の参照には、APIプロセス内で共有する楽曲カタログキャッシュを使います。`domain/songcatalog.Catalog` は同じ世代の楽曲・譜面と更新時刻をまとめた不変のスナップショットで、取得時に複製を返します。Usecase は `domain/repository.SongCatalogProvider` だけに依存し、実装（`infra/repository.SongCatalogProvider`）は `song_catalog_revision` の変更世代を見て再構築します。仕様は [docs/master_data_preload_policy.md](docs/master_data_preload_policy.md#楽曲カタログキャッシュ) を参照してください。

プロフィールコメントは `UserProfile` 集約として `User` とは独立した `user_profiles` テーブルに保存します。`UserProfileCommentUsecase` と既存の `UserUsecase` は `user_access.go` の対象ユーザー検索・閲覧判定を共有します。コメントの保存時は `CommentModerator`（実装は `infra/openaimoderation`）で内容を判定し、不適切と判定された場合と判定できなかった場合は保存しません。コメントは専用の内部APIだけで取得・更新し、既存プロフィールレスポンスや更新日時キャッシュには含めません。取得・更新のルートと Moderation クライアントはフィーチャーフラグ `profile_comment` が有効なときだけ組み立てます。無効時はルートを登録せず、`OPENAI_API_KEY` がなくても起動できます。

### `internal/infra` - インフラストラクチャ層

- **役割**: データベース、外部API、ファイルシステムといった、アプリケーションの関心事の外側にある技術的な詳細を実装します。
- **`models`**: データベース永続化専用のデータモデルを定義します。**ドメインエンティティとは別の構造体**であり、`db`タグと`json`タグを持ちます。`ToEntity()`/`FromEntity()`メソッドでドメインエンティティとの相互変換を行います。
- **`repository`**: `domain/repository`で定義されたインターフェースを実装し、具体的なデータ永続化処理（例: SQLの実行）を行います。`sqlx`ライブラリを利用したMySQLへのアクセス処理などがここに記述されます。全メソッドは`GetContext`, `ExecContext`, `QueryContext`などのContext対応メソッドを使用します。
- **`db`**: データベースへの接続に関する処理を担当します。
- **`logger`**: ロギング機能の実装を提供します。
- **`masterdata`**: マスターデータの事前読み込み機能を提供します。
- **`transaction`**: トランザクション管理機能を提供します。

### `internal/app/handler` - ハンドラ層

- **役割**: HTTPリクエストを受け取り、適切なユースケースを呼び出し、レスポンスを生成する責務を持ちます。
- **具体例**: リクエストボディのJSONをパースしてGoの構造体にマッピングし、`usecase`層のメソッドに渡した後、結果をJSON形式でクライアントに返却します。

### `internal/dto` - データ転送オブジェクト

- **役割**: レイヤー間でデータをやり取りするために使用される構造体を定義します。特に、リクエストの入力やレスポンスの出力形式を定義する際に利用します。これにより、ドメインモデルがAPIのインターフェースに直接公開されるのを防ぎます。

### `internal/goaljson`

- **役割**: 目標の `achievement_params` / `attributes` のJSON表現と、`domain/vo/goalcondition` の値オブジェクトを変換します。APIとDBが同じJSON形式を使うため、DTO境界（`internal/app/handler/api_internal`）と永続化モデル（`internal/infra/models`）の両方から利用します。ドメイン層とユースケース層は依存しません。

### `internal/config`

- **役割**: `.config/<environment>.settings.json` からアプリケーション設定を読み込み、構造体にマッピングする責務を持ちます。また、`go:embed` で同梱する `feature-flag.yml` の全環境の定義とドメインの登録一覧を検証し、選択した環境の `featureflag.Flags` を生成します。APIとバッチの両方で共通の読み込み処理を使用します。環境名とYAML形式の解釈はこの層で行い、ドメイン層には持ち込みません。利用方法と運用手順は [docs/configuration.md](docs/configuration.md) を参照してください。

### 認証関連コンポーネント

- **`internal/app/middleware`**: Firebase IDトークンおよびAPIトークンのHTTP認証ミドルウェアを提供します。
- **`internal/usecase`**: Firebase IDトークン検証後のユーザー解決や初回登録など、認証フローのユースケースを提供します。
- **`internal/infra/firebaseauth`**: Firebase Admin SDK を用いたIDトークン検証、Firebaseユーザー削除、連携済み認証プロバイダ（X など）のユーザーID照会の実装を提供します。
- **`internal/infra/xapi`**: 利用者本人の OAuth 1.0a トークンで X API の `GET /2/users/me` を呼び出し、X の数値IDとユーザー名を取得します。

### `internal/info`

- **役割**: アプリケーション名やバージョン、各種定数など、アプリケーション全体で利用される静的な情報を提供します。

### `internal/utils`

- **役割**: 特定のドメインに依存しない、汎用的な補助関数（ヘルパー関数）を提供します。
---

## ドメイン駆動設計 (DDD) の採用

2025年12月18日のリファクタリングにより、本プロジェクトはドメイン駆動設計の原則を強化しました。

### ドメインの純粋性

- **エンティティの独立性**: `domain/entity`パッケージの構造体は、インフラストラクチャ層の関心事（DB永続化、JSON変換）から完全に分離されています。`db`タグや`json`タグを一切持たず、純粋なドメインモデルとして機能します。

- **Infra層でのマッピング**: データベース永続化のために、`internal/infra/models`パッケージで専用のデータモデルを定義しています。これらのモデルは`ToEntity()`および`FromEntity()`メソッドでドメインエンティティとの相互変換を行います。

### リッチドメインモデル

エンティティは単なるデータ構造ではなく、ビジネスロジックをカプセル化する振る舞いを持ちます：

**クエリメソッド（状態の問い合わせ）**
- `User.IsPublic()`: ユーザーが公開設定かを判定
- `User.HasLinkedPlayer()`: プレイヤーが紐づいているかを判定
- `User.HasLinkedFirebase()`: Firebase UID が紐づいているかを判定
- `PlayerRecord.IsRanked()`: レコードがランキング対象かを判定
- `PlayerRecord.SlotKey()`: スロット種別キーを取得

**コマンドメソッド（状態の変更）**
- `User.ChangePrivacy(isPrivate)`: プライバシー設定を変更
- `User.LinkFirebaseUID(uid)`: Firebase UID を紐付け・解除
- `User.LinkPlayer(playerID)`: プレイヤーを紐付け
- `User.UnlinkPlayer()`: プレイヤーとの紐付けを解除

これらのメソッドは、状態変更時に自動的に`UpdatedAt`を更新するなど、ドメインのルールを強制します。

### 集約指向の永続化

リポジトリパターンは、集約単位での操作を基本とします。以下の `Save(ctx, entity)` とコード例は概念上の表記です。実際の引数は、`exec` の有無を含め各リポジトリのインターフェースに従います。

- **Save(ctx, entity)**: 集約ルートを保存します。内部でINSERT/UPDATE判定を行い、適切なSQL文を実行します。
- **状態変更**: エンティティのコマンドメソッドで状態を変更し、`Save(ctx, entity)`で永続化します。

```go
user, _ := repo.FindByID(ctx, userID)
user.ChangePrivacy(true)
repo.Save(ctx, user)
```

### Context対応

すべてのリポジトリメソッドは`context.Context`を第一引数に取り、タイムアウトやキャンセルをサポートします。DB操作には`GetContext`、`ExecContext`、`QueryContext`などのContext対応メソッドを使用しています。

### ドメインサービス

複数エンティティにまたがる、またはエンティティに属さないドメインロジックは、ドメインサービスとして実装されています：

- **domain/service**: CHUNITHMのレーティング計算ロジック（`CalcSingleRating`, `CalcSingleOverpower`）

---

## 参考ドキュメント

- [docs/domain_model_specification.md](docs/domain_model_specification.md): エンティティ、値オブジェクト、ドメインサービスの詳細仕様
- [docs/API.md](docs/API.md): APIエンドポイント仕様
