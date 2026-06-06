package s3

import (
	"context"
	"io"
	"time"
)

type MockClient struct {
	ListBucketsFn   func(ctx context.Context) ([]string, error)
	CreateBucketFn  func(ctx context.Context, name string) error
	DeleteBucketFn  func(ctx context.Context, name string) error
	ListObjectsFn   func(ctx context.Context, bucket, prefix string) ([]Object, error)
	PutObjectFn     func(ctx context.Context, bucket, key string, body io.Reader, size int64, ct string) error
	GetObjectFn     func(ctx context.Context, bucket, key string) (io.ReadCloser, int64, error)
	DeleteObjectFn  func(ctx context.Context, bucket, key string) error
	DeleteObjectsFn func(ctx context.Context, bucket string, keys []string) error
	PresignGetURLFn func(ctx context.Context, bucket, key string, ttl time.Duration) (string, error)
}

var _ ClientIface = (*MockClient)(nil)

func (m *MockClient) ListBuckets(ctx context.Context) ([]string, error) {
	return m.ListBucketsFn(ctx)
}
func (m *MockClient) CreateBucket(ctx context.Context, name string) error {
	return m.CreateBucketFn(ctx, name)
}
func (m *MockClient) DeleteBucket(ctx context.Context, name string) error {
	return m.DeleteBucketFn(ctx, name)
}
func (m *MockClient) ListObjects(ctx context.Context, bucket, prefix string) ([]Object, error) {
	return m.ListObjectsFn(ctx, bucket, prefix)
}
func (m *MockClient) PutObject(ctx context.Context, bucket, key string, body io.Reader, size int64, ct string) error {
	return m.PutObjectFn(ctx, bucket, key, body, size, ct)
}
func (m *MockClient) GetObject(ctx context.Context, bucket, key string) (io.ReadCloser, int64, error) {
	return m.GetObjectFn(ctx, bucket, key)
}
func (m *MockClient) DeleteObject(ctx context.Context, bucket, key string) error {
	return m.DeleteObjectFn(ctx, bucket, key)
}
func (m *MockClient) DeleteObjects(ctx context.Context, bucket string, keys []string) error {
	return m.DeleteObjectsFn(ctx, bucket, keys)
}
func (m *MockClient) PresignGetURL(ctx context.Context, bucket, key string, ttl time.Duration) (string, error) {
	return m.PresignGetURLFn(ctx, bucket, key, ttl)
}
