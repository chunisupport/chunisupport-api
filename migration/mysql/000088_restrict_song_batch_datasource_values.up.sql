-- 照合順序が大文字・小文字と末尾の空白を区別しないため、旧制約は MAINFRAME や 'mainframe ' など、アプリが復元できない値を許していました。
-- また BOOLEAN（TINYINT(1)）は 0/1 以外も保存できます。
-- 手動SQLで入ったこれらの値は、一覧取得と楽曲バッチを失敗させ、管理画面からも修復できないため、DBで拒否します。
-- 末尾の空白も区別するよう、PAD SPACE の utf8mb4_bin ではなく NO PAD の utf8mb4_0900_bin で比較します。
-- 既存の値は制約を付ける前に正規化します。
-- 主キーも大文字・小文字と末尾の空白を区別しないため、正規化しても衝突しません。
-- 先頭に空白がある値は、旧制約の時点で拒否されています。
UPDATE song_batch_datasources
SET source_type = LOWER(RTRIM(source_type))
WHERE source_type COLLATE utf8mb4_0900_bin <> LOWER(RTRIM(source_type));

-- MySQL では 0 以外を真として扱うため、0/1 以外の値は有効とみなします。
UPDATE song_batch_datasources
SET enabled = TRUE
WHERE enabled NOT IN (0, 1);

ALTER TABLE song_batch_datasources
    DROP CHECK chk_song_batch_datasources_source_type,
    ADD CONSTRAINT chk_song_batch_datasources_source_type
        CHECK (source_type COLLATE utf8mb4_0900_bin IN ('official', 'additional_songs', 'st1027', 'mainframe', 'otoge_db')),
    ADD CONSTRAINT chk_song_batch_datasources_enabled
        CHECK (enabled IN (0, 1));
