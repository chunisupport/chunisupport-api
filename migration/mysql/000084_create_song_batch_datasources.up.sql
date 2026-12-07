-- 楽曲バッチがデータソースを使うかと、その取得先（URLまたはスプレッドシートID）を保持します。
-- 大型アップデートなどで取得先を切り替えるときに、環境変数の書き換えと再起動をせず管理画面から変更できるようにします。
-- 取得先は環境ごとに異なるため未設定で作成し、デプロイ時に管理画面またはSQLで設定します。
CREATE TABLE song_batch_datasources (
    source_type VARCHAR(32) NOT NULL,
    enabled BOOLEAN NOT NULL,
    location VARCHAR(500) NULL,
    updated_by_user_id INT UNSIGNED NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (source_type),
    CONSTRAINT fk_song_batch_datasources_updated_by_user
        FOREIGN KEY (updated_by_user_id)
        REFERENCES users (id)
        ON DELETE SET NULL,
    CONSTRAINT chk_song_batch_datasources_source_type
        CHECK (source_type IN ('official', 'additional_songs', 'st1027', 'mainframe', 'otoge_db')),
    -- 公式データと追加楽曲はどの実行モードでも必須のため止められません
    CONSTRAINT chk_song_batch_datasources_required_enabled
        CHECK (enabled OR source_type NOT IN ('official', 'additional_songs'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO song_batch_datasources (source_type, enabled, location, updated_by_user_id, updated_at)
VALUES
    ('official', TRUE, NULL, NULL, UTC_TIMESTAMP(6)),
    ('additional_songs', TRUE, NULL, NULL, UTC_TIMESTAMP(6)),
    ('st1027', TRUE, NULL, NULL, UTC_TIMESTAMP(6)),
    ('mainframe', TRUE, NULL, NULL, UTC_TIMESTAMP(6)),
    ('otoge_db', TRUE, NULL, NULL, UTC_TIMESTAMP(6));
