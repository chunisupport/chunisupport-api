package mysql

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCreateChunirecDateCorrectionsUp_プレイヤーごとの初回同期日時を保持する(t *testing.T) {
	upSQL := readNormalizedMigrationSQL(t, "000089_create_chunirec_date_corrections.up.sql")

	assert.Contains(t, upSQL, "CREATE TABLE chunirec_date_corrections")
	assert.Contains(t, upSQL, "player_id INT UNSIGNED NOT NULL")
	assert.Contains(t, upSQL, "initial_sync_at TIMESTAMP NOT NULL")
	assert.Contains(t, upSQL, "applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP")
	assert.Contains(t, upSQL, "PRIMARY KEY (player_id)")
	assert.Contains(t, upSQL, "FOREIGN KEY (player_id) REFERENCES players (id) ON DELETE CASCADE")
}

func TestCreateChunirecDateCorrectionsDown_補正マーカーを削除する(t *testing.T) {
	downSQL := readNormalizedMigrationSQL(t, "000089_create_chunirec_date_corrections.down.sql")

	assert.Equal(t, "DROP TABLE IF EXISTS chunirec_date_corrections;", downSQL)
}
