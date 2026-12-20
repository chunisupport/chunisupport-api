package config

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/chunisupport/chunisupport-api/internal/info"
)

// decodeHMACSecret は環境変数 envName に設定されたBase64のHMAC秘密鍵を検証してデコードします。
func decodeHMACSecret(envName, encodedSecret string, required bool) ([]byte, error) {
	if !required {
		return nil, nil
	}
	encodedSecret = strings.TrimSpace(encodedSecret)
	if encodedSecret == "" {
		return nil, fmt.Errorf("%s environment variable is required", envName)
	}
	secret, err := base64.StdEncoding.Strict().DecodeString(encodedSecret)
	if err != nil {
		return nil, fmt.Errorf("%s must be valid Base64", envName)
	}
	if len(secret) < info.HMACSecretMinBytes {
		return nil, fmt.Errorf("%s must decode to at least %d bytes", envName, info.HMACSecretMinBytes)
	}
	return bytes.Clone(secret), nil
}
