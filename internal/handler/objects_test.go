package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/go-chi/chi"
	"github.com/yourorg/s3-local-console/internal/handler"
	"github.com/yourorg/s3-local-console/internal/s3"
)

func chiCtx(req *http.Request, params map[string]string) *http.Request {
	rctx := chi.NewRouteContext()
	for k, v := range params {
		rctx.URLParams.Add(k, v)
	}
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestListObjects_OK(t *testing.T) {
	mock := &s3.MockClient{
		ListObjectsFn: func(ctx context.Context, bucket, prefix string) ([]s3.Object, error) {
			return []s3.Object{
				{Key: "images/", IsFolder: true},
				{Key: "readme.txt", Size: 100, LastModified: time.Now()},
			}, nil
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodGet, "/api/buckets/mybucket/objects?prefix=", nil)
	req = chiCtx(req, map[string]string{"name": "mybucket"})
	rr := httptest.NewRecorder()
	h.ListObjects(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestUploadObject_OK(t *testing.T) {
	var putBucket, putKey string
	mock := &s3.MockClient{
		PutObjectFn: func(ctx context.Context, bucket, key string, body io.Reader, size int64, ct string) error {
			putBucket = bucket
			putKey = key
			return nil
		},
	}
	h := handler.New(mock, 100, 60, "")

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("prefix", "docs/")
	fw, _ := mw.CreateFormFile("file", "hello.txt")
	fw.Write([]byte("hello world"))
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/buckets/mybucket/objects", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req = chiCtx(req, map[string]string{"name": "mybucket"})
	rr := httptest.NewRecorder()
	h.UploadObject(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	if putBucket != "mybucket" {
		t.Fatalf("wrong bucket: %s", putBucket)
	}
	if putKey != "docs/hello.txt" {
		t.Fatalf("wrong key: %s", putKey)
	}
}

func TestDownloadObject_OK(t *testing.T) {
	mock := &s3.MockClient{
		GetObjectFn: func(ctx context.Context, bucket, key string) (io.ReadCloser, int64, error) {
			return io.NopCloser(strings.NewReader("file content")), 12, nil
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodGet, "/api/buckets/mybucket/objects/readme.txt", nil)
	req = chiCtx(req, map[string]string{"name": "mybucket", "*": "readme.txt"})
	rr := httptest.NewRecorder()
	h.DownloadObject(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if rr.Body.String() != "file content" {
		t.Fatalf("unexpected body: %s", rr.Body.String())
	}
}

func TestDownloadObject_NotFound(t *testing.T) {
	mock := &s3.MockClient{
		GetObjectFn: func(ctx context.Context, bucket, key string) (io.ReadCloser, int64, error) {
			return nil, 0, &types.NoSuchKey{}
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodGet, "/api/buckets/mybucket/objects/missing.txt", nil)
	req = chiCtx(req, map[string]string{"name": "mybucket", "*": "missing.txt"})
	rr := httptest.NewRecorder()
	h.DownloadObject(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rr.Code)
	}
}

func TestDeleteObject_OK(t *testing.T) {
	var deletedKey string
	mock := &s3.MockClient{
		DeleteObjectFn: func(ctx context.Context, bucket, key string) error {
			deletedKey = key
			return nil
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodDelete, "/api/buckets/mybucket/objects/readme.txt", nil)
	req = chiCtx(req, map[string]string{"name": "mybucket", "*": "readme.txt"})
	rr := httptest.NewRecorder()
	h.DeleteObject(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
	if deletedKey != "readme.txt" {
		t.Fatalf("expected readme.txt, got %s", deletedKey)
	}
}

func TestDeleteFolder_OK(t *testing.T) {
	var deletedPrefix string
	mock := &s3.MockClient{
		DeleteFolderFn: func(ctx context.Context, bucket, prefix string) error {
			deletedPrefix = prefix
			return nil
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodDelete, "/api/buckets/mybucket/folders/images/", nil)
	req = chiCtx(req, map[string]string{"name": "mybucket", "*": "images/"})
	rr := httptest.NewRecorder()
	h.DeleteFolder(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
	if deletedPrefix != "images/" {
		t.Fatalf("expected images/, got %s", deletedPrefix)
	}
}

func TestDeleteFolder_EmptyPrefix(t *testing.T) {
	mock := &s3.MockClient{}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodDelete, "/api/buckets/mybucket/folders/", nil)
	req = chiCtx(req, map[string]string{"name": "mybucket", "*": ""})
	rr := httptest.NewRecorder()
	h.DeleteFolder(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestCreateFolder_OK(t *testing.T) {
	var putKey string
	mock := &s3.MockClient{
		PutObjectFn: func(ctx context.Context, bucket, key string, body io.Reader, size int64, ct string) error {
			putKey = key
			return nil
		},
	}
	h := handler.New(mock, 100, 60, "")
	body := bytes.NewBufferString(`{"prefix":"images"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/buckets/mybucket/folders", body)
	req = chiCtx(req, map[string]string{"name": "mybucket"})
	rr := httptest.NewRecorder()
	h.CreateFolder(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	if putKey != "images/" {
		t.Fatalf("expected images/, got %s", putKey)
	}
}

func TestBulkDeleteObjects_OK(t *testing.T) {
	var deletedKeys []string
	mock := &s3.MockClient{
		DeleteObjectsFn: func(ctx context.Context, bucket string, keys []string) error {
			deletedKeys = keys
			return nil
		},
	}
	h := handler.New(mock, 100, 60, "")
	body := bytes.NewBufferString(`{"keys":["a.txt","b.txt"]}`)
	req := httptest.NewRequest(http.MethodDelete, "/api/buckets/mybucket/objects", body)
	req = chiCtx(req, map[string]string{"name": "mybucket"})
	rr := httptest.NewRecorder()
	h.BulkDeleteObjects(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
	if len(deletedKeys) != 2 {
		t.Fatalf("expected 2 keys deleted, got %d", len(deletedKeys))
	}
}

func TestBulkDeleteObjects_EmptyKeys(t *testing.T) {
	mock := &s3.MockClient{}
	h := handler.New(mock, 100, 60, "")
	body := bytes.NewBufferString(`{"keys":[]}`)
	req := httptest.NewRequest(http.MethodDelete, "/api/buckets/mybucket/objects", body)
	req = chiCtx(req, map[string]string{"name": "mybucket"})
	rr := httptest.NewRecorder()
	h.BulkDeleteObjects(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestPresignObject_OK(t *testing.T) {
	mock := &s3.MockClient{
		PresignGetURLFn: func(ctx context.Context, bucket, key string, ttl time.Duration) (string, error) {
			return "http://localstack:4566/mybucket/readme.txt?X-Amz-Expires=3600", nil
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodGet, "/api/buckets/mybucket/presign/readme.txt", nil)
	req = chiCtx(req, map[string]string{"name": "mybucket", "*": "readme.txt"})
	rr := httptest.NewRecorder()
	h.PresignObject(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var resp map[string]string
	json.NewDecoder(rr.Body).Decode(&resp)
	if resp["url"] == "" {
		t.Fatal("expected url in response")
	}
}

func TestPresignObject_HostRewrite(t *testing.T) {
	mock := &s3.MockClient{
		PresignGetURLFn: func(ctx context.Context, bucket, key string, ttl time.Duration) (string, error) {
			return "http://localstack:4566/mybucket/readme.txt?sig=abc", nil
		},
	}
	h := handler.New(mock, 100, 60, "http://192.168.1.100:4566")
	req := httptest.NewRequest(http.MethodGet, "/api/buckets/mybucket/presign/readme.txt", nil)
	req = chiCtx(req, map[string]string{"name": "mybucket", "*": "readme.txt"})
	rr := httptest.NewRecorder()
	h.PresignObject(rr, req)
	var resp map[string]string
	json.NewDecoder(rr.Body).Decode(&resp)
	if !strings.Contains(resp["url"], "192.168.1.100:4566") {
		t.Fatalf("expected host rewrite, got: %s", resp["url"])
	}
}
