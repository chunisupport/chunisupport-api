package repository

import (
	"fmt"

	"github.com/chunisupport/chunisupport-api/internal/domain/masterdata"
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

// recordLampNames はレコードが持つ3種のランプの名称です。
type recordLampNames struct {
	clearLamp string
	comboLamp string
	fullChain string
}

// resolveRecordLampNames は通常譜面とWORLD'S ENDのレコードに共通するランプの名称を解決します。
func resolveRecordLampNames(masters *masterdata.PlayerDataMasters, clearLampID, comboLampID, fullChainID int) (recordLampNames, error) {
	clearLamp, err := resolveMasterName("clear_lamp_types", masters.ClearLampNamesByID, clearLampID)
	if err != nil {
		return recordLampNames{}, err
	}
	comboLamp, err := resolveMasterName("combo_lamp_types", masters.ComboLampNamesByID, comboLampID)
	if err != nil {
		return recordLampNames{}, err
	}
	fullChain, err := resolveMasterName("full_chain_types", masters.FullChainNamesByID, fullChainID)
	if err != nil {
		return recordLampNames{}, err
	}
	return recordLampNames{clearLamp: clearLamp, comboLamp: comboLamp, fullChain: fullChain}, nil
}
