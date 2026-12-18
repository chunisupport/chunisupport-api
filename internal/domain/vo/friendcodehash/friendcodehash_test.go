package friendcodehash

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testResearchPlayerID = strings.Repeat("0123456789abcdef", 4)

func TestNewHash(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "16進数小文字64文字は受け付ける", input: strings.Repeat("0123456789abcdef", 4), wantErr: false},
		{name: "大文字を含む場合はエラー", input: strings.Repeat("0123456789ABCDEF", 4), wantErr: true},
		{name: "63文字の場合はエラー", input: strings.Repeat("a", 63), wantErr: true},
		{name: "65文字の場合はエラー", input: strings.Repeat("a", 65), wantErr: true},
		{name: "16進数以外の文字を含む場合はエラー", input: strings.Repeat("g", 64), wantErr: true},
		{name: "空文字はエラー", input: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			got, err := NewHash(tt.input)

			// Then
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrInvalidHash)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.input, got.String())
		})
	}
}

func TestCompute(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	// 期待値は仕様どおり HMAC-SHA256(secret, "player-friend-code:v1:" + id) を別経路で求める。
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("player-friend-code:v1:" + testResearchPlayerID))
	expected := hex.EncodeToString(mac.Sum(nil))

	tests := []struct {
		name             string
		researchPlayerID string
		want             string
		wantErr          bool
	}{
		{name: "仕様どおりの接頭辞付きHMAC-SHA256を小文字16進で返す", researchPlayerID: testResearchPlayerID, want: expected},
		{name: "大文字を含む調査用IDはエラー", researchPlayerID: strings.ToUpper(testResearchPlayerID), wantErr: true},
		{name: "空の調査用IDはエラー", researchPlayerID: "", wantErr: true},
		{name: "63文字の調査用IDはエラー", researchPlayerID: testResearchPlayerID[:63], wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// When
			got, err := Compute(secret, tt.researchPlayerID)

			// Then
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrInvalidResearchPlayerID)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.String())
		})
	}
}

func TestCompute_秘密鍵が異なると別のハッシュになる(t *testing.T) {
	// When
	a, errA := Compute([]byte("secret-a-secret-a-secret-a-secret"), testResearchPlayerID)
	b, errB := Compute([]byte("secret-b-secret-b-secret-b-secret"), testResearchPlayerID)

	// Then
	require.NoError(t, errA)
	require.NoError(t, errB)
	assert.False(t, a.Equal(b))
}

func TestHash_Equal(t *testing.T) {
	a, err := NewHash(strings.Repeat("a", 64))
	require.NoError(t, err)
	sameA, err := NewHash(strings.Repeat("a", 64))
	require.NoError(t, err)
	b, err := NewHash(strings.Repeat("b", 64))
	require.NoError(t, err)

	assert.True(t, a.Equal(sameA))
	assert.False(t, a.Equal(b))
}

func TestHash_ValueとScanで往復できる(t *testing.T) {
	// Given
	original, err := Compute([]byte("0123456789abcdef0123456789abcdef"), testResearchPlayerID)
	require.NoError(t, err)

	// When
	value, err := original.Value()
	require.NoError(t, err)
	var restored Hash
	err = restored.Scan([]byte(value.(string)))

	// Then
	require.NoError(t, err)
	assert.Equal(t, original, restored)
}

func TestHash_Scan_不正な値を拒否する(t *testing.T) {
	tests := []struct {
		name  string
		input any
	}{
		{name: "NULLはエラー", input: nil},
		{name: "形式不正な文字列はエラー", input: "invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given
			var hash Hash

			// When
			err := hash.Scan(tt.input)

			// Then
			assert.ErrorIs(t, err, ErrInvalidHash)
		})
	}
}

func TestHash_Value_ゼロ値はエラー(t *testing.T) {
	// Given
	var hash Hash

	// When
	_, err := hash.Value()

	// Then
	assert.ErrorIs(t, err, ErrInvalidHash)
}
