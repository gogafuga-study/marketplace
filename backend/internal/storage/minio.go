package storage

import (
	"context"
	"io"
	"time"

	"github.com/gogafuga/marketplace/backend/internal/config"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type MinIO struct {
	client  *minio.Client
	bucket  string
	timeout time.Duration
}

func NewMinIO(cfg config.MinIOConfig) (*MinIO, error) {
	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
	})
	if err != nil {
		return nil, err
	}
	minIO := &MinIO{
		client:  client,
		bucket:  cfg.Bucket,
		timeout: cfg.OperationTimeout,
	}
	return minIO, nil
}

func (m *MinIO) Upload(ctx context.Context, objectKey string, reader io.Reader, size int64, contentType string) error {
	limitedCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	_, err := m.client.PutObject(
		limitedCtx,
		m.bucket,
		objectKey,
		reader,
		size,
		minio.PutObjectOptions{ContentType: contentType},
	)
	if err != nil {
		return err
	}
	return nil
}

func (m *MinIO) Delete(ctx context.Context, objectKey string) error {
	limitedCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	err := m.client.RemoveObject(
		limitedCtx,
		m.bucket,
		objectKey,
		minio.RemoveObjectOptions{},
	)
	if err != nil {
		return err
	}
	return nil
}

func (m *MinIO) PresignedURL(ctx context.Context, objectKey string, expires time.Duration) (string, error) {
	limitedCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	url, err := m.client.PresignedGetObject(
		limitedCtx,
		m.bucket,
		objectKey,
		expires,
		nil,
	)
	if err != nil {
		return "", err
	}
	return url.String(), nil
}
