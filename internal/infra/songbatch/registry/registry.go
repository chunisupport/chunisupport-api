package registry

import (
	"fmt"

	infra "github.com/chunisupport/chunisupport-api/internal/infra/songbatch/datasource"
)

// Definition はデータソースをダウンロードするために必要なメタデータを保持します。
type Definition struct {
	Type   string
	URL    string
	Params any
}

// Provider は管理画面で設定した取得先（URLまたはスプレッドシートID）からデータソースの定義を構築します。
type Provider func(location string) (Definition, error)

// providers はデータソース名とそのプロバイダーを関連付けます。
var providers = map[string]Provider{}

// Register はデータソース名とそのプロバイダーを関連付けます。
func Register(name string, provider Provider) {
	if provider == nil {
		panic("registry: provider must not be nil")
	}
	if _, exists := providers[name]; exists {
		panic(fmt.Sprintf("registry: provider for %s already registered", name))
	}
	providers[name] = provider
}

// Resolve は指定された名前と取得先からデータソース定義を構築します。
func Resolve(name, location string) (infra.Datasource, error) {
	provider, ok := providers[name]
	if !ok {
		return infra.Datasource{}, fmt.Errorf("datasource provider %q not found", name)
	}

	definition, err := provider(location)
	if err != nil {
		return infra.Datasource{}, fmt.Errorf("failed to build datasource %q: %w", name, err)
	}

	if definition.Type == "" {
		definition.Type = name
	}

	return infra.Datasource{
		Type:   definition.Type,
		URL:    definition.URL,
		Params: definition.Params,
	}, nil
}
