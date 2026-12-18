// Package friendcodehashtest はテストでフレンドコードハッシュを簡潔に生成するためのヘルパーを提供します。
// 本番パッケージに panic する Must 系コンストラクタを置かず、生成失敗をテストの失敗として扱うために分離しています。
package friendcodehashtest

import (
	"testing"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo/friendcodehash"
	"github.com/stretchr/testify/require"
)

// New は検証済みのフレンドコードハッシュを生成します。生成に失敗した場合はテストを失敗させます。
func New(tb testing.TB, value string) friendcodehash.Hash {
	tb.Helper()
	v, err := friendcodehash.NewHash(value)
	require.NoError(tb, err)
	return v
}
