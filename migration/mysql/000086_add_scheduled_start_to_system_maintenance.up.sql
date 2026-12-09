-- メンテナンスの開始予約日時を追加する。NULLは予約なしを表す。
ALTER TABLE system_maintenance
    ADD COLUMN scheduled_start_at DATETIME(6) NULL AFTER comment;
