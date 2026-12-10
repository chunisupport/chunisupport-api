-- 旧制約は照合順序 utf8mb4_unicode_ci で比較するため、大文字・小文字や末尾の空白、全角文字の違いを区別せず、
-- MAINFRAME や 'mainframe ' など、アプリが復元できない値を許していました。
-- また BOOLEAN（TINYINT(1)）は 0/1 以外も保存できます。
-- 手動SQLで入ったこれらの値は、一覧取得と楽曲バッチを失敗させ、管理画面からも修復できないため、DBで拒否します。
-- 末尾の空白も区別するよう、PAD SPACE の utf8mb4_bin ではなく NO PAD の utf8mb4_0900_bin で比較します。
-- 既存の値は制約を付ける前に正規値へ置き換えます。
-- CASE の比較は旧制約と同じ照合順序なので、旧制約を通ったどの値も正規値へ写せます。
-- 主キーも同じ照合順序なので、置き換えても衝突しません。
UPDATE song_batch_datasources
SET source_type = CASE source_type
    WHEN 'official' THEN 'official'
    WHEN 'additional_songs' THEN 'additional_songs'
    WHEN 'st1027' THEN 'st1027'
    WHEN 'mainframe' THEN 'mainframe'
    WHEN 'otoge_db' THEN 'otoge_db'
END
WHERE source_type COLLATE utf8mb4_0900_bin NOT IN ('official', 'additional_songs', 'st1027', 'mainframe', 'otoge_db');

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
