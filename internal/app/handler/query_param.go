package handler

import (
	"fmt"
	"slices"

	"github.com/chunisupport/chunisupport-api/internal/app/apierror"
)

// ParseEnumQuery は列挙値のクエリパラメータを解析します。
// 未指定は空文字を返し、許可された値以外は既定の挙動へ丸めず検証エラーにします。
func ParseEnumQuery(name string, value string, allowed ...string) (string, *apierror.APIError) {
	if value == "" || slices.Contains(allowed, value) {
		return value, nil
	}
	return "", apierror.ErrValidationFailed.WithInternal(fmt.Errorf("%s must be one of %v", name, allowed))
}
