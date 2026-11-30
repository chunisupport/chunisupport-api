package utils

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
)

// ErrGunzipSizeExceeded は展開後のサイズが上限を超えた場合に返されます。
var ErrGunzipSizeExceeded = errors.New("gunzip size limit exceeded")

// GzipBytes は value を gzip で圧縮します。
func GzipBytes(value []byte) ([]byte, error) {
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	if _, err := writer.Write(value); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GunzipBytes は value を展開します。
// 圧縮爆弾でメモリを使い切らないよう maxBytes+1 バイトまでしか読まず、超えた場合は ErrGunzipSizeExceeded を返します。
func GunzipBytes(value []byte, maxBytes int) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(value))
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	raw, err := io.ReadAll(io.LimitReader(reader, int64(maxBytes)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxBytes {
		return nil, ErrGunzipSizeExceeded
	}
	return raw, nil
}
