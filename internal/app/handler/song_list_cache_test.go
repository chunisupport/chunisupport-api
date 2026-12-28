package handler

import (
	"context"
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/songcatalog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type songListCatalogStub struct {
	catalog *songcatalog.Catalog
}

func (s *songListCatalogStub) GetSongCatalog(context.Context) (*songcatalog.Catalog, error) {
	return s.catalog, nil
}

func TestSongListCache_同じカタログと表示条件では一覧を再利用する(t *testing.T) {
	var cache SongListCache
	source := &songListCatalogStub{catalog: songcatalog.New(1, nil, nil, nil)}
	calls := 0
	build := func(*songcatalog.Catalog) any {
		calls++
		return calls
	}
	get := func(variant string) any {
		result, err := cache.Get(t.Context(), source, variant, build)
		require.NoError(t, err)
		return result
	}

	assert.Equal(t, 1, get("first"))
	assert.Equal(t, 1, get("first"))
	assert.Equal(t, 2, get("second"))

	source.catalog = songcatalog.New(2, nil, nil, nil)
	assert.Equal(t, 3, get("second"))
	assert.Equal(t, 3, get("second"))
}
