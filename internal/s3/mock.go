package s3

import (
	"context"
	"fmt"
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
	DeleteFolderFn  func(ctx context.Context, bucket, prefix string) error
	PresignGetURLFn func(ctx context.Context, bucket, key string, ttl time.Duration) (string, error)
}

var _ ClientIface = (*MockClient)(nil)

func (m *MockClient) ListBuckets(ctx context.Context) ([]string, error) {
	if m.ListBucketsFn == nil {
		return nil, fmt.Errorf("ListBuckets not configured in mock")
	}
	return m.ListBucketsFn(ctx)
}
func (m *MockClient) CreateBucket(ctx context.Context, name string) error {
	if m.CreateBucketFn == nil {
		return fmt.Errorf("CreateBucket not configured in mock")
	}
	return m.CreateBucketFn(ctx, name)
}
func (m *MockClient) DeleteBucket(ctx context.Context, name string) error {
	if m.DeleteBucketFn == nil {
		return fmt.Errorf("DeleteBucket not configured in mock")
	}
	return m.DeleteBucketFn(ctx, name)
}
func (m *MockClient) ListObjects(ctx context.Context, bucket, prefix string) ([]Object, error) {
	if m.ListObjectsFn == nil {
		return nil, fmt.Errorf("ListObjects not configured in mock")
	}
	return m.ListObjectsFn(ctx, bucket, prefix)
}
func (m *MockClient) PutObject(ctx context.Context, bucket, key string, body io.Reader, size int64, ct string) error {
	if m.PutObjectFn == nil {
		return fmt.Errorf("PutObject not configured in mock")
	}
	return m.PutObjectFn(ctx, bucket, key, body, size, ct)
}
func (m *MockClient) GetObject(ctx context.Context, bucket, key string) (io.ReadCloser, int64, error) {
	if m.GetObjectFn == nil {
		return nil, 0, fmt.Errorf("GetObject not configured in mock")
	}
	return m.GetObjectFn(ctx, bucket, key)
}
func (m *MockClient) DeleteObject(ctx context.Context, bucket, key string) error {
	if m.DeleteObjectFn == nil {
		return fmt.Errorf("DeleteObject not configured in mock")
	}
	return m.DeleteObjectFn(ctx, bucket, key)
}
func (m *MockClient) DeleteObjects(ctx context.Context, bucket string, keys []string) error {
	if m.DeleteObjectsFn == nil {
		return fmt.Errorf("DeleteObjects not configured in mock")
	}
	return m.DeleteObjectsFn(ctx, bucket, keys)
}
func (m *MockClient) DeleteFolder(ctx context.Context, bucket, prefix string) error {
	if m.DeleteFolderFn == nil {
		return fmt.Errorf("DeleteFolder not configured in mock")
	}
	return m.DeleteFolderFn(ctx, bucket, prefix)
}
func (m *MockClient) PresignGetURL(ctx context.Context, bucket, key string, ttl time.Duration) (string, error) {
	if m.PresignGetURLFn == nil {
		return "", fmt.Errorf("PresignGetURL not configured in mock")
	}
	return m.PresignGetURLFn(ctx, bucket, key, ttl)
}
