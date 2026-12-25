package repository

import (
	"fmt"

	domainrepo "github.com/chunisupport/chunisupport-api/internal/domain/repository"
)

// recordMasterProvider はレコード取得結果の名称・表示順を解決するプリロード済みマスタを提供します。
type recordMasterProvider interface {
	domainrepo.PlayerDataMasterProvider
	domainrepo.SongMasterProvider
}

// resolveMasterName はマスタIDを名称へ解決します。
// レコードのマスタIDは外部キーで保証されるため、解決できないのはプリロード後にマスタが追加された場合だけです。
// 名称の欠けたレコードを正常な応答として返さないよう、エラーにします。
func resolveMasterName(table string, namesByID map[int]string, id int) (string, error) {
	name, ok := namesByID[id]
	if !ok {
		return "", fmt.Errorf("master %s id=%d is not preloaded", table, id)
	}
	return name, nil
}
