-- 楽曲バッチの定期実行（cron などから CLI で起動した通常実行・リリース日補完）を止めるかを保持します。
-- 大型アップデートでスプレッドシートを切り替えるまで、古い mainframe を読む実行を管理画面から止められるようにします。
CREATE TABLE song_batch_schedule_setting (
    id TINYINT UNSIGNED NOT NULL,
    paused BOOLEAN NOT NULL,
    updated_by_user_id INT UNSIGNED NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (id),
    CONSTRAINT fk_song_batch_schedule_setting_updated_by_user
        FOREIGN KEY (updated_by_user_id)
        REFERENCES users (id)
        ON DELETE SET NULL,
    CONSTRAINT chk_song_batch_schedule_setting_singleton
        CHECK (id = 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO song_batch_schedule_setting (id, paused, updated_by_user_id, updated_at)
VALUES (1, FALSE, NULL, UTC_TIMESTAMP(6));
