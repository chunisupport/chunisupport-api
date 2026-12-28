package valueobject

import "github.com/chunisupport/chunisupport-api/internal/domain/vo/displayid"

// DisplayID はマスタデータの表示用IDを表す値オブジェクト
type DisplayID string

// NewDisplayID はランダムな16文字の16進数IDを生成します。
func NewDisplayID() (DisplayID, error) {
	generated, err := displayid.Generate()
	if err != nil {
		return "", err
	}
	return DisplayID(generated.String()), nil
}

// String はDisplayIDを文字列として返します
func (d DisplayID) String() string {
	return string(d)
}

// IsEmpty はDisplayIDが空かどうかを返します
func (d DisplayID) IsEmpty() bool {
	return d == ""
}
