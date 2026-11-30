package utils

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGunzipBytes(t *testing.T) {
	tests := []struct {
		name     string
		value    []byte
		maxBytes int
		wantErr  error
	}{
		{name: "上限ちょうどは展開できる", value: []byte("abcde"), maxBytes: 5},
		{name: "上限を超えるとサイズ超過エラー", value: []byte("abcdef"), maxBytes: 5, wantErr: ErrGunzipSizeExceeded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			compressed, err := GzipBytes(tt.value)
			require.NoError(t, err)

			// When
			raw, err := GunzipBytes(compressed, tt.maxBytes)

			// Then
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.value, raw)
		})
	}
}

func TestGunzipBytes_gzipでない入力はエラー(t *testing.T) {
	_, err := GunzipBytes([]byte("not gzip"), 100)

	assert.Error(t, err)
}
