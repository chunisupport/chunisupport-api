package objectstorage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/chunisupport/chunisupport-api/internal/config"
	"github.com/chunisupport/chunisupport-api/internal/info"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

const jsonContentType = "application/json; charset=utf-8"

type putObjectClient interface {
	PutObject(
		ctx context.Context,
		bucketName string,
		objectName string,
		reader io.Reader,
		objectSize int64,
		opts minio.PutObjectOptions,
	) (minio.UploadInfo, error)
}

// Writer はminio-goを使用してオブジェクトストレージへJSONを保存します。
type Writer struct {
	client     putObjectClient
	bucketName string
}

// NewWriter はS3互換エンドポイントへ接続するJSON Writerを生成します。
func NewWriter(cfg config.ObjectStorageConfig) (*Writer, error) {
	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:        credentials.NewStaticV4(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		Secure:       cfg.Secure,
		Region:       "auto",
		BucketLookup: minio.BucketLookupPath,
		// SDKの再試行と重なると PutJSON の試行上限を超えるため、再試行は PutJSON で管理します。
		MaxRetries: 1,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create object storage client: %w", err)
	}
	return newWriter(client, cfg.BucketName), nil
}

func newWriter(client putObjectClient, bucketName string) *Writer {
	return &Writer{client: client, bucketName: bucketName}
}

// PutJSON は指定した固定キーへJSONを上書きします。
func (w *Writer) PutJSON(ctx context.Context, objectKey string, body []byte) error {
	var err error
	for attempt := range info.StaticDataPutMaxAttempts {
		_, err = w.client.PutObject(
			ctx, w.bucketName, objectKey, bytes.NewReader(body), int64(len(body)),
			minio.PutObjectOptions{ContentType: jsonContentType, CacheControl: info.StaticDataJSONCacheControl()},
		)
		if err == nil {
			return nil
		}
		if attempt == info.StaticDataPutMaxAttempts-1 || !retryablePutError(err) {
			break
		}

		delay := time.NewTimer(info.StaticDataPutRetryBaseDelay << attempt)
		select {
		case <-ctx.Done():
			delay.Stop()
			return fmt.Errorf("failed to put object storage object %s: %w", objectKey, ctx.Err())
		case <-delay.C:
		}
	}
	return fmt.Errorf("failed to put object storage object %s: %w", objectKey, err)
}

func retryablePutError(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if response, ok := errors.AsType[minio.ErrorResponse](err); ok {
		switch response.Code {
		case "InternalError", "ServiceUnavailable", "SlowDown", "RequestTimeout", "Throttling", "ThrottlingException":
			return true
		}
		return (response.StatusCode >= 500 && response.StatusCode < 600) ||
			response.StatusCode == http.StatusTooManyRequests || response.StatusCode == http.StatusRequestTimeout
	}
	if _, ok := errors.AsType[*net.OpError](err); ok {
		return true
	}
	networkError, ok := errors.AsType[net.Error](err)
	return (ok && networkError.Timeout()) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}
