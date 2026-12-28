package handler

import (
	"context"
	"sync"

	"github.com/chunisupport/chunisupport-api/internal/domain/songcatalog"
)

type songCatalogSource interface {
	GetSongCatalog(context.Context) (*songcatalog.Catalog, error)
}

// SongListCache はカタログ世代ごとの一覧応答を保持します。
// DTOへの変換とエンティティの複製を初回だけに抑え、可変のエンティティはカタログ外で共有しません。
type SongListCache struct {
	mu      sync.Mutex
	catalog *songcatalog.Catalog
	variant string
	result  any
}

// Get はカタログが提供されない構成では nil を返し、呼び出し元の既存の取得経路に委ねます。
func (c *SongListCache) Get(ctx context.Context, source any, variant string, build func(*songcatalog.Catalog) any) (any, error) {
	provider, ok := source.(songCatalogSource)
	if !ok {
		return nil, nil
	}
	catalog, err := provider.GetSongCatalog(ctx)
	if err != nil || catalog == nil {
		return nil, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.catalog == catalog && c.variant == variant {
		return c.result, nil
	}
	result := build(catalog)
	if c.catalog == nil || catalog.Revision() >= c.catalog.Revision() {
		c.catalog, c.variant, c.result = catalog, variant, result
	}
	return result, nil
}
