package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr bool
	}{
		{name: "引数なしは受け付ける", args: nil, wantErr: false},
		{name: "未知のdry-runフラグは誤更新を防ぐためエラーにする", args: []string{"--dry-run"}, wantErr: true},
		{name: "位置引数はエラーにする", args: []string{"extra"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			err := validateArgs(tt.args)

			// Then
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestRun_不正な引数はDBに接続せず終了コード2を返す(t *testing.T) {
	// When
	code := run([]string{"--dry-run"})

	// Then
	assert.Equal(t, 2, code)
}
