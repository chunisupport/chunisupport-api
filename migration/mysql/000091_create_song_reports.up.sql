-- 楽曲・譜面データの誤り・不足の報告のうち、未処理のものだけを保持します。
-- 採用・却下した報告は行ごと削除するため、処理状態や処理者の列は持ちません。
-- 行を削除しても番号を浪費しないよう、AUTO_INCREMENT ではなく表示用IDを主キーにします。
-- reporter_user_id が NULL の報告は、楽曲バッチなどシステムからの報告です。
-- 退会したユーザーの報告をシステムからの報告と区別できなくならないよう、ユーザー削除時は SET NULL ではなく CASCADE にします。
-- chk_song_reports_target は、楽曲の項目では譜面IDを持たず、譜面の項目では通常譜面か WORLD'S END の譜面IDの片方だけを持つことを強制します。
-- 項目名は大文字・小文字や末尾の空白の違いを区別して比較するため、NO PAD の utf8mb4_0900_bin を使います。
CREATE TABLE `song_reports` (
  `id` char(16) COLLATE utf8mb4_unicode_ci NOT NULL,
  `song_id` int unsigned NOT NULL,
  `chart_id` mediumint unsigned DEFAULT NULL,
  `worldsend_chart_id` mediumint unsigned DEFAULT NULL,
  `field` varchar(20) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reported_value` varchar(300) COLLATE utf8mb4_unicode_ci DEFAULT NULL,
  `proposed_value` varchar(300) COLLATE utf8mb4_unicode_ci NOT NULL,
  `reporter_user_id` int unsigned DEFAULT NULL,
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_song_reports_song` (`song_id`),
  KEY `idx_song_reports_chart` (`chart_id`),
  KEY `idx_song_reports_worldsend_chart` (`worldsend_chart_id`),
  KEY `idx_song_reports_reporter` (`reporter_user_id`),
  CONSTRAINT `fk_song_reports_song` FOREIGN KEY (`song_id`) REFERENCES `songs` (`id`) ON DELETE CASCADE,
  CONSTRAINT `fk_song_reports_chart` FOREIGN KEY (`chart_id`) REFERENCES `charts` (`id`) ON DELETE CASCADE,
  CONSTRAINT `fk_song_reports_worldsend_chart` FOREIGN KEY (`worldsend_chart_id`) REFERENCES `worldsend_charts` (`id`) ON DELETE CASCADE,
  CONSTRAINT `fk_song_reports_reporter` FOREIGN KEY (`reporter_user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE,
  CONSTRAINT `chk_song_reports_target` CHECK (
    (`field` COLLATE utf8mb4_0900_bin IN ('title') AND `chart_id` IS NULL AND `worldsend_chart_id` IS NULL)
    OR (`field` COLLATE utf8mb4_0900_bin IN ('notes', 'notes_designer') AND ((`chart_id` IS NULL) <> (`worldsend_chart_id` IS NULL)))
  )
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
