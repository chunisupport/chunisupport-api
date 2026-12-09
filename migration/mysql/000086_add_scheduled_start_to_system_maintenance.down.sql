-- 旧バイナリは開始予約を解釈できないため、列の削除前に予約を旧仕様の状態へ畳み込む。
-- 予約日時を過ぎた予約はメンテナンス中、未到来の予約は通常運用（コメントなし）とする。
UPDATE system_maintenance
SET enabled = TRUE
WHERE scheduled_start_at IS NOT NULL AND scheduled_start_at <= UTC_TIMESTAMP(6);

UPDATE system_maintenance
SET comment = ''
WHERE enabled = FALSE;

ALTER TABLE system_maintenance
    DROP COLUMN scheduled_start_at;
