package mysql

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestSongReportsMigration は報告を表示用IDだけで識別し、項目ごとに対象の指し方をDBで縛ることを確認します。
func TestSongReportsMigration(t *testing.T) {
	// Given
	up := readNormalizedMigrationSQL(t, "000091_create_song_reports.up.sql")
	down := readNormalizedMigrationSQL(t, "000091_create_song_reports.down.sql")
	schema := readNormalizedMigrationSQL(t, "../schema_mysql.sql")

	// When / Then
	for _, sql := range []string{up, schema} {
		assert.Contains(t, sql, "CREATE TABLE `song_reports`")
		assert.Contains(t, sql, "PRIMARY KEY (`id`)")
		assert.Contains(t, sql, "`reporter_user_id` int unsigned DEFAULT NULL")
		assert.Contains(t, sql, "CONSTRAINT `fk_song_reports_song` FOREIGN KEY (`song_id`) REFERENCES `songs` (`id`) ON DELETE CASCADE")
		assert.Contains(t, sql, "CONSTRAINT `fk_song_reports_chart` FOREIGN KEY (`chart_id`) REFERENCES `charts` (`id`) ON DELETE CASCADE")
		assert.Contains(t, sql, "CONSTRAINT `fk_song_reports_worldsend_chart` FOREIGN KEY (`worldsend_chart_id`) REFERENCES `worldsend_charts` (`id`) ON DELETE CASCADE")
		assert.Contains(t, sql, "CONSTRAINT `fk_song_reports_reporter` FOREIGN KEY (`reporter_user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE")
		assert.Contains(t, sql, "CONSTRAINT `chk_song_reports_target`")
		assert.NotContains(t, sql, "`note`")
	}
	// schema_mysql.sql は mysqldump が小文字の collate に正規化するため、up だけで確認する
	assert.Contains(t, up, "`field` COLLATE utf8mb4_0900_bin IN")
	assert.NotContains(t, up, "AUTO_INCREMENT")
	assert.Contains(t, down, "DROP TABLE IF EXISTS `song_reports`")
}
