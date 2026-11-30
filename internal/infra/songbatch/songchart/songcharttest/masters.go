// Package songcharttest は楽曲バッチの SQLite ワークスペースを使うテスト向けの補助を提供します。
package songcharttest

import "github.com/chunisupport/chunisupport-api/internal/domain/songbatch"

// Genres は MySQL のジャンルマスタと同じ ID・名前のジャンル一覧を返します。
func Genres() []songbatch.Genre {
	return []songbatch.Genre{
		{ID: 1, Name: "POPS & ANIME"},
		{ID: 2, Name: "niconico"},
		{ID: 3, Name: "東方Project"},
		{ID: 4, Name: "VARIETY"},
		{ID: 5, Name: "イロドリミドリ"},
		{ID: 6, Name: "ゲキマイ"},
		{ID: 7, Name: "ORIGINAL"},
	}
}

// Difficulties は MySQL の難易度マスタと同じ ID・名前の難易度一覧を返します。
func Difficulties() []songbatch.Difficulty {
	return []songbatch.Difficulty{
		{ID: 1, Name: "BASIC"},
		{ID: 2, Name: "ADVANCED"},
		{ID: 3, Name: "EXPERT"},
		{ID: 4, Name: "MASTER"},
		{ID: 5, Name: "ULTIMA"},
	}
}
