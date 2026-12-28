package api_internal

import (
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/entity"
	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToSongReportsResponse_報告者のユーザー名(t *testing.T) {
	// Given: ユーザーからの報告と、報告者のいないシステムからの報告
	summaries := []*domainrepo.SongReportSummary{
		{Report: &entity.SongReport{}, ReporterUsername: new("user1")},
		{Report: &entity.SongReport{}},
	}

	// When
	response := ToSongReportsResponse(summaries)

	// Then
	require.Len(t, response.Reports, 2)
	assert.Equal(t, new("user1"), response.Reports[0].ReporterUsername)
	assert.Nil(t, response.Reports[1].ReporterUsername)
}
