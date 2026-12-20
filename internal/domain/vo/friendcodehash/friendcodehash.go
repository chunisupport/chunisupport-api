package friendcodehash

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"regexp"

	"github.com/chunisupport/chunisupport-api/internal/domain/vo"
)

// Hash はCHUNITHMアカウントを識別するための、フレンドコード由来の不可逆なHMAC-SHA256値です。
// サーバーはフレンドコード自体を知らずに、登録元のアカウントが切り替わったかだけを判定します。
type Hash struct {
	value string
}

// messagePrefix は同じ秘密鍵で作る他用途のHMACと値が衝突しないよう、用途とバージョンを示す接頭辞です。
const messagePrefix = "player-friend-code:v1:"

var (
	hexPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

	ErrInvalidHash = errors.New("friend code hash must be exactly 64 hexadecimal characters (lowercase)")
	// ErrInvalidResearchPlayerID は譜面定数調査用IDの形式が不正な場合に返されます。
	ErrInvalidResearchPlayerID = errors.New("research player id must be exactly 64 hexadecimal characters (lowercase)")
)

// NewHash は16進数小文字64文字の文字列からHashを生成します。
func NewHash(value string) (Hash, error) {
	if !hexPattern.MatchString(value) {
		return Hash{}, ErrInvalidHash
	}
	return Hash{value: value}, nil
}

// Compute は譜面定数調査用ID（フレンドコードのSHA-256）から、秘密鍵付きのHashを求めます。
// 調査用IDは外部サイトにも渡る値のため、そのまま保存せず秘密鍵でHMACを取り、DB流出時に照合できないようにします。
// 同一アカウントの判定に使うため、ユーザー単位のソルトは混ぜません。
func Compute(secret []byte, researchPlayerID string) (Hash, error) {
	if !hexPattern.MatchString(researchPlayerID) {
		return Hash{}, ErrInvalidResearchPlayerID
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(messagePrefix + researchPlayerID))
	return Hash{value: hex.EncodeToString(mac.Sum(nil))}, nil
}

// String はHashの16進数表現を返します。
func (h Hash) String() string {
	return h.value
}

// Equal は2つのHashが一致するかを定数時間で比較します。
func (h Hash) Equal(other Hash) bool {
	return hmac.Equal([]byte(h.value), []byte(other.value))
}

// Value は database/sql の driver.Valuer インターフェースを実装します。
// コンストラクタを通していないゼロ値は、空文字として保存されないようエラーにします。
func (h Hash) Value() (driver.Value, error) {
	if h.value == "" {
		return nil, ErrInvalidHash
	}
	return h.value, nil
}

// Scan はDBから取得した値を検証し、Hashを復元します。
// NULLはポインタ型のフィールドで表現するため、ここでは不正値として扱います。
func (h *Hash) Scan(src any) error {
	if src == nil {
		return ErrInvalidHash
	}
	s, err := vo.ToString(src)
	if err != nil {
		return err
	}
	hash, err := NewHash(s)
	if err != nil {
		return err
	}
	*h = hash
	return nil
}
