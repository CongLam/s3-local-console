# S3 Local Console Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a lightweight Go web console for managing LocalStack S3, deployable via a single `docker compose up -d` on Ubuntu server.

**Architecture:** A single Go binary serves both the REST API (backed by `aws-sdk-go-v2`) and the HTML/CSS/JS frontend (embedded via `go:embed`). Basic Auth middleware gates all routes except `/health`. LocalStack runs as a sibling service in Docker Compose, with optional persistence controlled by a `.env` flag.

**Tech Stack:** Go 1.23, `aws-sdk-go-v2`, stdlib `net/http` (Go 1.22+ pattern matching), `html/template`, `go:embed`, Docker, Docker Compose, LocalStack.

---

## File Map

```
s3-local-console/
├── go.mod
├── go.sum
├── main.go                            # config, server bootstrap, route wiring
├── Dockerfile
├── docker-compose.yml
├── .env.example
├── internal/
│   ├── auth/
│   │   ├── middleware.go              # BasicAuth handler wrapper
│   │   └── middleware_test.go
│   ├── s3/
│   │   ├── client.go                  # ClientIface interface + types + real implementation
│   │   └── mock.go                    # MockClient for use in handler tests
│   └── handler/
│       ├── handler.go                 # Handler struct, writeJSON/writeError helpers
│       ├── health.go                  # GET /health
│       ├── health_test.go
│       ├── buckets.go                 # list, create, delete bucket
│       ├── buckets_test.go
│       ├── objects.go                 # list, upload, download, delete, bulk delete, create folder, presign
│       └── objects_test.go
└── web/
    ├── static/
    │   ├── app.css
    │   └── app.js
    └── templates/
        └── index.html
```

---

## Task 1: Initialize Go module and directory structure

**Files:**
- Create: `go.mod`
- Create: all directories listed in the file map

- [ ] **Step 1: Initialize the module**

```bash
cd /path/to/s3-local-console
go mod init github.com/yourorg/s3-local-console
```

Expected: `go.mod` created with `module github.com/yourorg/s3-local-console` and `go 1.23`.

- [ ] **Step 2: Create directory structure**

```bash
mkdir -p internal/auth internal/s3 internal/handler web/static web/templates docs/superpowers/plans
```

Expected: all directories created, no output.

- [ ] **Step 3: Install AWS SDK dependencies**

```bash
go get github.com/aws/aws-sdk-go-v2/aws
go get github.com/aws/aws-sdk-go-v2/config
go get github.com/aws/aws-sdk-go-v2/credentials
go get github.com/aws/aws-sdk-go-v2/service/s3
go mod tidy
```

Expected: `go.mod` and `go.sum` updated with aws-sdk-go-v2 dependencies.

- [ ] **Step 4: Commit**

```bash
git add go.mod go.sum
git commit -m "chore: init go module with aws-sdk-go-v2"
```

---

## Task 2: Auth middleware

**Files:**
- Create: `internal/auth/middleware.go`
- Create: `internal/auth/middleware_test.go`

- [ ] **Step 1: Write the failing test**

Create `internal/auth/middleware_test.go`:

```go
package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yourorg/s3-local-console/internal/auth"
)

func TestBasicAuth_Unauthorized_NoCredentials(t *testing.T) {
	handler := auth.BasicAuth("admin", "secret", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
	if rr.Header().Get("WWW-Authenticate") == "" {
		t.Fatal("expected WWW-Authenticate header")
	}
}

func TestBasicAuth_Unauthorized_WrongPassword(t *testing.T) {
	handler := auth.BasicAuth("admin", "secret", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetBasicAuth("admin", "wrong")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rr.Code)
	}
}

func TestBasicAuth_Authorized(t *testing.T) {
	handler := auth.BasicAuth("admin", "secret", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetBasicAuth("admin", "secret")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/auth/...
```

Expected: FAIL — `auth.BasicAuth` undefined.

- [ ] **Step 3: Implement auth middleware**

Create `internal/auth/middleware.go`:

```go
package auth

import (
	"crypto/subtle"
	"net/http"
)

func BasicAuth(username, password string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok ||
			subtle.ConstantTimeCompare([]byte(u), []byte(username)) != 1 ||
			subtle.ConstantTimeCompare([]byte(p), []byte(password)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="S3 Console"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/auth/... -v
```

Expected: all 3 tests PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/auth/
git commit -m "feat: add basic auth middleware"
```

---

## Task 3: S3 interface, types, and mock client

**Files:**
- Create: `internal/s3/client.go` (interface + types only for now)
- Create: `internal/s3/mock.go`

- [ ] **Step 1: Create types and interface**

Create `internal/s3/client.go`:

```go
package s3

import (
	"context"
	"io"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type Object struct {
	Key          string    `json:"key"`
	Size         int64     `json:"size"`
	LastModified time.Time `json:"lastModified"`
	IsFolder     bool      `json:"isFolder"`
}

type ClientIface interface {
	ListBuckets(ctx context.Context) ([]string, error)
	CreateBucket(ctx context.Context, name string) error
	DeleteBucket(ctx context.Context, name string) error
	ListObjects(ctx context.Context, bucket, prefix string) ([]Object, error)
	PutObject(ctx context.Context, bucket, key string, body io.Reader, size int64, contentType string) error
	GetObject(ctx context.Context, bucket, key string) (io.ReadCloser, int64, error)
	DeleteObject(ctx context.Context, bucket, key string) error
	DeleteObjects(ctx context.Context, bucket string, keys []string) error
	PresignGetURL(ctx context.Context, bucket, key string, ttl time.Duration) (string, error)
}

// Client is the real implementation backed by LocalStack.
type Client struct {
	s3  *awss3.Client
	pre *awss3.PresignClient
}

// Ensure Client satisfies the interface at compile time.
var _ ClientIface = (*Client)(nil)

func New(endpoint, region, accessKey, secretKey string) (*Client, error) {
	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
	)
	if err != nil {
		return nil, err
	}
	c := awss3.NewFromConfig(cfg, func(o *awss3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = true
	})
	return &Client{s3: c, pre: awss3.NewPresignClient(c)}, nil
}

func (c *Client) ListBuckets(ctx context.Context) ([]string, error) {
	out, err := c.s3.ListBuckets(ctx, &awss3.ListBucketsInput{})
	if err != nil {
		return nil, err
	}
	names := make([]string, len(out.Buckets))
	for i, b := range out.Buckets {
		names[i] = aws.ToString(b.Name)
	}
	return names, nil
}

func (c *Client) CreateBucket(ctx context.Context, name string) error {
	_, err := c.s3.CreateBucket(ctx, &awss3.CreateBucketInput{
		Bucket: aws.String(name),
	})
	return err
}

func (c *Client) DeleteBucket(ctx context.Context, name string) error {
	_, err := c.s3.DeleteBucket(ctx, &awss3.DeleteBucketInput{
		Bucket: aws.String(name),
	})
	return err
}

func (c *Client) ListObjects(ctx context.Context, bucket, prefix string) ([]Object, error) {
	var objects []Object
	paginator := awss3.NewListObjectsV2Paginator(c.s3, &awss3.ListObjectsV2Input{
		Bucket:    aws.String(bucket),
		Prefix:    aws.String(prefix),
		Delimiter: aws.String("/"),
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, cp := range page.CommonPrefixes {
			objects = append(objects, Object{
				Key:      aws.ToString(cp.Prefix),
				IsFolder: true,
			})
		}
		for _, obj := range page.Contents {
			key := aws.ToString(obj.Key)
			if key == prefix {
				continue // skip the prefix directory object itself
			}
			objects = append(objects, Object{
				Key:          key,
				Size:         aws.ToInt64(obj.Size),
				LastModified: aws.ToTime(obj.LastModified),
				IsFolder:     false,
			})
		}
	}
	return objects, nil
}

func (c *Client) PutObject(ctx context.Context, bucket, key string, body io.Reader, size int64, contentType string) error {
	_, err := c.s3.PutObject(ctx, &awss3.PutObjectInput{
		Bucket:        aws.String(bucket),
		Key:           aws.String(key),
		Body:          body,
		ContentLength: aws.Int64(size),
		ContentType:   aws.String(contentType),
	})
	return err
}

func (c *Client) GetObject(ctx context.Context, bucket, key string) (io.ReadCloser, int64, error) {
	out, err := c.s3.GetObject(ctx, &awss3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, 0, err
	}
	return out.Body, aws.ToInt64(out.ContentLength), nil
}

func (c *Client) DeleteObject(ctx context.Context, bucket, key string) error {
	_, err := c.s3.DeleteObject(ctx, &awss3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	return err
}

func (c *Client) DeleteObjects(ctx context.Context, bucket string, keys []string) error {
	objs := make([]types.ObjectIdentifier, len(keys))
	for i, k := range keys {
		objs[i] = types.ObjectIdentifier{Key: aws.String(k)}
	}
	_, err := c.s3.DeleteObjects(ctx, &awss3.DeleteObjectsInput{
		Bucket: aws.String(bucket),
		Delete: &types.Delete{Objects: objs},
	})
	return err
}

func (c *Client) PresignGetURL(ctx context.Context, bucket, key string, ttl time.Duration) (string, error) {
	req, err := c.pre.PresignGetObject(ctx, &awss3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}, awss3.WithPresignExpires(ttl))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}
```

- [ ] **Step 2: Create mock client**

Create `internal/s3/mock.go`:

```go
package s3

import (
	"context"
	"io"
	"time"
)

// MockClient is a test double for ClientIface.
// Set each function field to control behavior per test case.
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
```

- [ ] **Step 3: Verify it compiles**

```bash
go build ./internal/s3/...
```

Expected: no output, no errors.

- [ ] **Step 4: Commit**

```bash
git add internal/s3/
git commit -m "feat: add s3 client interface, real implementation, and mock"
```

---

## Task 4: Handler base and health endpoint

**Files:**
- Create: `internal/handler/handler.go`
- Create: `internal/handler/health.go`
- Create: `internal/handler/health_test.go`

- [ ] **Step 1: Write failing health test**

Create `internal/handler/health_test.go`:

```go
package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yourorg/s3-local-console/internal/handler"
	s3mock "github.com/yourorg/s3-local-console/internal/s3"
)

func TestHealth_OK(t *testing.T) {
	mock := &s3mock.MockClient{
		ListBucketsFn: func(ctx context.Context) ([]string, error) {
			return []string{}, nil
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()
	h.Health(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var body map[string]string
	json.NewDecoder(rr.Body).Decode(&body)
	if body["status"] != "ok" {
		t.Fatalf("expected status ok, got %q", body["status"])
	}
}

func TestHealth_Unavailable(t *testing.T) {
	mock := &s3mock.MockClient{
		ListBucketsFn: func(ctx context.Context) ([]string, error) {
			return nil, errors.New("connection refused")
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()
	h.Health(rr, req)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rr.Code)
	}
}

```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/handler/... 2>&1 | head -20
```

Expected: FAIL — `handler.New` undefined.

- [ ] **Step 3: Create handler base**

Create `internal/handler/handler.go`:

```go
package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/yourorg/s3-local-console/internal/s3"
)

type Handler struct {
	s3              s3.ClientIface
	maxUploadBytes  int64
	presignTTL      time.Duration
	presignEndpoint string
}

func New(s3c s3.ClientIface, maxUploadMB int64, presignTTLMinutes int, presignEndpoint string) *Handler {
	return &Handler{
		s3:              s3c,
		maxUploadBytes:  maxUploadMB * 1024 * 1024,
		presignTTL:      time.Duration(presignTTLMinutes) * time.Minute,
		presignEndpoint: presignEndpoint,
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
```

- [ ] **Step 4: Create health handler**

Create `internal/handler/health.go`:

```go
package handler

import "net/http"

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	_, err := h.s3.ListBuckets(r.Context())
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status": "unavailable",
			"error":  err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
```

- [ ] **Step 5: Run tests to verify they pass**

```bash
go test ./internal/handler/... -v -run TestHealth
```

Expected: TestHealth_OK PASS, TestHealth_Unavailable PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/handler/
git commit -m "feat: add handler base and health endpoint"
```

---

## Task 5: Bucket handlers

**Files:**
- Create: `internal/handler/buckets.go`
- Create: `internal/handler/buckets_test.go`

- [ ] **Step 1: Write failing bucket tests**

Create `internal/handler/buckets_test.go`:

```go
package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yourorg/s3-local-console/internal/handler"
	s3mock "github.com/yourorg/s3-local-console/internal/s3"
)

func TestListBuckets_OK(t *testing.T) {
	mock := &s3mock.MockClient{
		ListBucketsFn: func(ctx context.Context) ([]string, error) {
			return []string{"alpha", "beta"}, nil
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodGet, "/api/buckets", nil)
	rr := httptest.NewRecorder()
	h.ListBuckets(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var body map[string][]string
	json.NewDecoder(rr.Body).Decode(&body)
	if len(body["buckets"]) != 2 {
		t.Fatalf("expected 2 buckets, got %d", len(body["buckets"]))
	}
}

func TestListBuckets_Error(t *testing.T) {
	mock := &s3mock.MockClient{
		ListBucketsFn: func(ctx context.Context) ([]string, error) {
			return nil, errors.New("s3 error")
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodGet, "/api/buckets", nil)
	rr := httptest.NewRecorder()
	h.ListBuckets(rr, req)
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rr.Code)
	}
}

func TestCreateBucket_OK(t *testing.T) {
	var created string
	mock := &s3mock.MockClient{
		CreateBucketFn: func(ctx context.Context, name string) error {
			created = name
			return nil
		},
	}
	h := handler.New(mock, 100, 60, "")
	body := bytes.NewBufferString(`{"name":"my-bucket"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/buckets", body)
	rr := httptest.NewRecorder()
	h.CreateBucket(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rr.Code)
	}
	if created != "my-bucket" {
		t.Fatalf("expected my-bucket, got %q", created)
	}
}

func TestCreateBucket_EmptyName(t *testing.T) {
	mock := &s3mock.MockClient{}
	h := handler.New(mock, 100, 60, "")
	body := bytes.NewBufferString(`{"name":""}`)
	req := httptest.NewRequest(http.MethodPost, "/api/buckets", body)
	rr := httptest.NewRecorder()
	h.CreateBucket(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rr.Code)
	}
}

func TestDeleteBucket_OK(t *testing.T) {
	var deleted string
	mock := &s3mock.MockClient{
		DeleteBucketFn: func(ctx context.Context, name string) error {
			deleted = name
			return nil
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodDelete, "/api/buckets/my-bucket", nil)
	req.SetPathValue("name", "my-bucket")
	rr := httptest.NewRecorder()
	h.DeleteBucket(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
	if deleted != "my-bucket" {
		t.Fatalf("expected my-bucket, got %q", deleted)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/handler/... -run TestListBuckets 2>&1 | head -5
```

Expected: FAIL — `h.ListBuckets` undefined.

- [ ] **Step 3: Implement bucket handlers**

Create `internal/handler/buckets.go`:

```go
package handler

import (
	"encoding/json"
	"net/http"
)

func (h *Handler) ListBuckets(w http.ResponseWriter, r *http.Request) {
	buckets, err := h.s3.ListBuckets(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"buckets": buckets})
}

func (h *Handler) CreateBucket(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if err := h.s3.CreateBucket(r.Context(), req.Name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"name": req.Name})
}

func (h *Handler) DeleteBucket(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := h.s3.DeleteBucket(r.Context(), name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/handler/... -v -run "TestListBuckets|TestCreateBucket|TestDeleteBucket"
```

Expected: all 5 bucket tests PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/handler/buckets.go internal/handler/buckets_test.go
git commit -m "feat: add bucket handlers (list, create, delete)"
```

---

## Task 6: Object handlers — list, upload, download, delete, create folder

**Files:**
- Create: `internal/handler/objects.go`
- Create: `internal/handler/objects_test.go`

- [ ] **Step 1: Write failing tests for list, upload, download, delete, create folder**

Create `internal/handler/objects_test.go`:

```go
package handler_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yourorg/s3-local-console/internal/handler"
	"github.com/yourorg/s3-local-console/internal/s3"
)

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
	req.SetPathValue("name", "mybucket")
	rr := httptest.NewRecorder()
	h.ListObjects(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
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
	req.SetPathValue("name", "mybucket")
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
	req.SetPathValue("name", "mybucket")
	req.SetPathValue("key", "readme.txt")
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
			return nil, 0, errors.New("NoSuchKey")
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodGet, "/api/buckets/mybucket/objects/missing.txt", nil)
	req.SetPathValue("name", "mybucket")
	req.SetPathValue("key", "missing.txt")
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
	req.SetPathValue("name", "mybucket")
	req.SetPathValue("key", "readme.txt")
	rr := httptest.NewRecorder()
	h.DeleteObject(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
	if deletedKey != "readme.txt" {
		t.Fatalf("expected readme.txt, got %s", deletedKey)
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
	req.SetPathValue("name", "mybucket")
	rr := httptest.NewRecorder()
	h.CreateFolder(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rr.Code)
	}
	if putKey != "images/" {
		t.Fatalf("expected images/, got %s", putKey)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/handler/... -run "TestListObjects|TestUploadObject|TestDownloadObject|TestDeleteObject|TestCreateFolder" 2>&1 | head -5
```

Expected: FAIL — methods undefined.

- [ ] **Step 3: Implement object handlers**

Create `internal/handler/objects.go`:

```go
package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
)

func (h *Handler) ListObjects(w http.ResponseWriter, r *http.Request) {
	bucket := r.PathValue("name")
	prefix := r.URL.Query().Get("prefix")
	objects, err := h.s3.ListObjects(r.Context(), bucket, prefix)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"objects": objects})
}

func (h *Handler) UploadObject(w http.ResponseWriter, r *http.Request) {
	bucket := r.PathValue("name")
	r.Body = http.MaxBytesReader(w, r.Body, h.maxUploadBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "file exceeds size limit")
		return
	}
	prefix := r.FormValue("prefix")
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file is required")
		return
	}
	defer file.Close()

	key := strings.TrimSuffix(prefix, "/")
	if key != "" {
		key = key + "/" + header.Filename
	} else {
		key = header.Filename
	}

	ct := header.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	if err := h.s3.PutObject(r.Context(), bucket, key, file, header.Size, ct); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"key": key})
}

func (h *Handler) DownloadObject(w http.ResponseWriter, r *http.Request) {
	bucket := r.PathValue("name")
	key := r.PathValue("key")
	body, size, err := h.s3.GetObject(r.Context(), bucket, key)
	if err != nil {
		writeError(w, http.StatusNotFound, "object not found")
		return
	}
	defer body.Close()
	filename := path.Base(key)
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.Header().Set("Content-Type", "application/octet-stream")
	io.Copy(w, body)
}

func (h *Handler) DeleteObject(w http.ResponseWriter, r *http.Request) {
	bucket := r.PathValue("name")
	key := r.PathValue("key")
	if err := h.s3.DeleteObject(r.Context(), bucket, key); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) BulkDeleteObjects(w http.ResponseWriter, r *http.Request) {
	bucket := r.PathValue("name")
	var req struct {
		Keys []string `json:"keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Keys) == 0 {
		writeError(w, http.StatusBadRequest, "keys is required")
		return
	}
	if err := h.s3.DeleteObjects(r.Context(), bucket, req.Keys); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) CreateFolder(w http.ResponseWriter, r *http.Request) {
	bucket := r.PathValue("name")
	var req struct {
		Prefix string `json:"prefix"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Prefix == "" {
		writeError(w, http.StatusBadRequest, "prefix is required")
		return
	}
	key := strings.TrimSuffix(req.Prefix, "/") + "/"
	if err := h.s3.PutObject(r.Context(), bucket, key, strings.NewReader(""), 0, "application/x-directory"); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"key": key})
}

func (h *Handler) PresignObject(w http.ResponseWriter, r *http.Request) {
	bucket := r.PathValue("name")
	key := r.PathValue("key")
	presignURL, err := h.s3.PresignGetURL(r.Context(), bucket, key, h.presignTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if h.presignEndpoint != "" {
		if parsed, err := url.Parse(presignURL); err == nil {
			if pub, err := url.Parse(h.presignEndpoint); err == nil {
				parsed.Scheme = pub.Scheme
				parsed.Host = pub.Host
				presignURL = parsed.String()
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": presignURL})
}

```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/handler/... -v -run "TestListObjects|TestUploadObject|TestDownloadObject|TestDeleteObject|TestCreateFolder"
```

Expected: all 6 tests PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/handler/objects.go internal/handler/objects_test.go
git commit -m "feat: add object handlers (list, upload, download, delete, create folder)"
```

---

## Task 7: Bulk delete and presign tests

**Files:**
- Modify: `internal/handler/objects_test.go`

- [ ] **Step 1: Add bulk delete and presign tests**

Append to `internal/handler/objects_test.go`:

```go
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
	req.SetPathValue("name", "mybucket")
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
	req.SetPathValue("name", "mybucket")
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
	req.SetPathValue("name", "mybucket")
	req.SetPathValue("key", "readme.txt")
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
	req.SetPathValue("name", "mybucket")
	req.SetPathValue("key", "readme.txt")
	rr := httptest.NewRecorder()
	h.PresignObject(rr, req)
	var resp map[string]string
	json.NewDecoder(rr.Body).Decode(&resp)
	if !strings.Contains(resp["url"], "192.168.1.100:4566") {
		t.Fatalf("expected host rewrite, got: %s", resp["url"])
	}
}
```

- [ ] **Step 2: Run tests to verify they pass**

```bash
go test ./internal/handler/... -v -run "TestBulkDelete|TestPresign"
```

Expected: all 4 tests PASS.

- [ ] **Step 3: Commit**

```bash
git add internal/handler/objects_test.go
git commit -m "test: add bulk delete and presign URL tests"
```

---

## Task 8: Frontend — HTML and CSS

**Files:**
- Create: `web/templates/index.html`
- Create: `web/static/app.css`

- [ ] **Step 1: Create index.html**

Create `web/templates/index.html`:

```html
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>S3 Console</title>
  <link rel="stylesheet" href="/static/app.css">
</head>
<body>
  <header>
    <h1>S3 Console</h1>
    <span id="status-badge" class="badge"></span>
  </header>

  <div class="layout">
    <aside>
      <div class="sidebar-header">
        <span>Buckets</span>
        <button id="btn-new-bucket" title="New bucket">+</button>
      </div>
      <ul id="bucket-list"></ul>
    </aside>

    <main>
      <div id="breadcrumb"></div>

      <div class="toolbar">
        <button id="btn-new-folder" disabled>+ New Folder</button>
        <label class="btn" id="btn-upload-label">
          ↑ Upload File
          <input type="file" id="input-file" multiple style="display:none">
        </label>
        <button id="btn-bulk-delete" disabled>🗑 Delete Selected</button>
      </div>

      <div
        id="drop-zone"
        class="drop-zone"
        ondragover="event.preventDefault(); this.classList.add('drag-over')"
        ondragleave="this.classList.remove('drag-over')"
        ondrop="handleDrop(event)"
      >
        Drop files here to upload
      </div>

      <table id="object-table">
        <thead>
          <tr>
            <th><input type="checkbox" id="check-all" onclick="toggleAll(this)"></th>
            <th>Name</th>
            <th>Size</th>
            <th>Last Modified</th>
            <th>Actions</th>
          </tr>
        </thead>
        <tbody id="object-list"></tbody>
      </table>

      <p id="empty-msg" style="display:none;color:#888;">No objects found.</p>
    </main>
  </div>

  <div id="modal-overlay" style="display:none">
    <div id="modal">
      <p id="modal-msg"></p>
      <input id="modal-input" type="text" placeholder="">
      <div class="modal-actions">
        <button id="modal-ok">OK</button>
        <button id="modal-cancel" onclick="closeModal()">Cancel</button>
      </div>
    </div>
  </div>

  <div id="toast"></div>

  <script src="/static/app.js"></script>
</body>
</html>
```

- [ ] **Step 2: Create app.css**

Create `web/static/app.css`:

```css
*, *::before, *::after { box-sizing: border-box; margin: 0; padding: 0; }

body { font-family: system-ui, sans-serif; font-size: 14px; background: #f5f5f5; color: #222; }

header {
  display: flex; align-items: center; gap: 12px;
  background: #1a1a2e; color: #fff; padding: 12px 20px;
}
header h1 { font-size: 18px; }

.badge { font-size: 12px; padding: 2px 8px; border-radius: 12px; background: #444; }
.badge.ok { background: #2e7d32; }
.badge.unavailable { background: #c62828; }

.layout { display: flex; height: calc(100vh - 46px); }

aside {
  width: 220px; background: #fff; border-right: 1px solid #ddd;
  display: flex; flex-direction: column;
}
.sidebar-header {
  display: flex; justify-content: space-between; align-items: center;
  padding: 10px 12px; font-weight: 600; border-bottom: 1px solid #ddd;
}
.sidebar-header button {
  background: #1a1a2e; color: #fff; border: none;
  border-radius: 4px; width: 24px; height: 24px; cursor: pointer; font-size: 16px;
}

#bucket-list { list-style: none; overflow-y: auto; flex: 1; }
#bucket-list li {
  padding: 8px 12px; cursor: pointer; border-bottom: 1px solid #f0f0f0;
  display: flex; justify-content: space-between; align-items: center;
}
#bucket-list li:hover { background: #f0f4ff; }
#bucket-list li.active { background: #e8eeff; font-weight: 600; }
#bucket-list li .del-bucket { opacity: 0; font-size: 12px; color: #c00; cursor: pointer; }
#bucket-list li:hover .del-bucket { opacity: 1; }

main { flex: 1; padding: 16px; overflow-y: auto; display: flex; flex-direction: column; gap: 12px; }

#breadcrumb { font-size: 13px; color: #555; }
#breadcrumb span { cursor: pointer; color: #1a1a2e; }
#breadcrumb span:hover { text-decoration: underline; }

.toolbar { display: flex; gap: 8px; }
.toolbar button, .toolbar .btn {
  padding: 6px 12px; border: 1px solid #ccc; border-radius: 4px;
  background: #fff; cursor: pointer; font-size: 13px;
}
.toolbar button:disabled { opacity: 0.4; cursor: default; }
.toolbar button:not(:disabled):hover, .toolbar .btn:hover { background: #f0f4ff; }

.drop-zone {
  border: 2px dashed #ccc; border-radius: 6px; padding: 16px;
  text-align: center; color: #999; font-size: 13px; background: #fafafa;
  transition: background 0.2s;
}
.drop-zone.drag-over { background: #e8f0fe; border-color: #1a1a2e; color: #1a1a2e; }

table { width: 100%; border-collapse: collapse; background: #fff; border-radius: 6px; overflow: hidden; }
thead { background: #f0f0f0; }
th, td { padding: 8px 12px; text-align: left; border-bottom: 1px solid #eee; }
td.name { cursor: pointer; color: #1a1a2e; }
td.name:hover { text-decoration: underline; }
.actions { display: flex; gap: 6px; }
.actions button { border: none; background: none; cursor: pointer; font-size: 14px; padding: 2px 4px; border-radius: 3px; }
.actions button:hover { background: #f0f0f0; }

#modal-overlay {
  position: fixed; inset: 0; background: rgba(0,0,0,0.4);
  display: flex; align-items: center; justify-content: center; z-index: 100;
}
#modal { background: #fff; border-radius: 8px; padding: 24px; width: 320px; display: flex; flex-direction: column; gap: 12px; }
#modal-input { width: 100%; padding: 6px 10px; border: 1px solid #ccc; border-radius: 4px; font-size: 14px; }
.modal-actions { display: flex; gap: 8px; justify-content: flex-end; }
.modal-actions button { padding: 6px 16px; border-radius: 4px; border: 1px solid #ccc; cursor: pointer; }
#modal-ok { background: #1a1a2e; color: #fff; border-color: #1a1a2e; }

#toast {
  position: fixed; bottom: 24px; right: 24px; background: #333; color: #fff;
  padding: 10px 16px; border-radius: 6px; font-size: 13px;
  opacity: 0; transition: opacity 0.3s; pointer-events: none; z-index: 200;
}
#toast.show { opacity: 1; }
```

- [ ] **Step 3: Commit**

```bash
git add web/
git commit -m "feat: add frontend HTML and CSS"
```

---

## Task 9: Frontend — JavaScript

**Files:**
- Create: `web/static/app.js`

- [ ] **Step 1: Create app.js**

Create `web/static/app.js`:

```javascript
let currentBucket = null;
let currentPrefix = '';

// ── Bootstrap ─────────────────────────────────────────────────────────────────

document.addEventListener('DOMContentLoaded', () => {
  checkHealth();
  loadBuckets();
  document.getElementById('btn-new-bucket').addEventListener('click', promptNewBucket);
  document.getElementById('btn-new-folder').addEventListener('click', promptNewFolder);
  document.getElementById('btn-bulk-delete').addEventListener('click', bulkDelete);
  document.getElementById('input-file').addEventListener('change', e => {
    for (const f of e.target.files) uploadFile(f);
    e.target.value = '';
  });
});

// ── Health ────────────────────────────────────────────────────────────────────

async function checkHealth() {
  const badge = document.getElementById('status-badge');
  try {
    const r = await fetch('/health');
    const d = await r.json();
    badge.textContent = d.status === 'ok' ? '● Connected' : '● Unavailable';
    badge.className = 'badge ' + (d.status === 'ok' ? 'ok' : 'unavailable');
  } catch {
    badge.textContent = '● Unavailable';
    badge.className = 'badge unavailable';
  }
}

// ── Buckets ───────────────────────────────────────────────────────────────────

async function loadBuckets() {
  const r = await fetch('/api/buckets');
  const d = await r.json();
  const ul = document.getElementById('bucket-list');
  ul.innerHTML = '';
  for (const name of (d.buckets || [])) {
    const li = document.createElement('li');
    li.dataset.name = name;
    li.innerHTML = `<span>${name}</span><span class="del-bucket" onclick="deleteBucket('${name}',event)">✕</span>`;
    li.querySelector('span').addEventListener('click', () => selectBucket(name));
    if (name === currentBucket) li.classList.add('active');
    ul.appendChild(li);
  }
}

function selectBucket(name) {
  currentBucket = name;
  currentPrefix = '';
  document.querySelectorAll('#bucket-list li').forEach(li => li.classList.toggle('active', li.dataset.name === name));
  document.getElementById('btn-new-folder').disabled = false;
  loadObjects();
}

async function promptNewBucket() {
  const name = await showModal('New bucket name:', '');
  if (!name) return;
  const r = await fetch('/api/buckets', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }) });
  if (r.ok) { toast('Bucket created'); loadBuckets(); }
  else { const d = await r.json(); toast('Error: ' + d.error, true); }
}

async function deleteBucket(name, e) {
  e.stopPropagation();
  if (!confirm(`Delete bucket "${name}"? This cannot be undone.`)) return;
  const r = await fetch(`/api/buckets/${name}`, { method: 'DELETE' });
  if (r.ok) {
    if (currentBucket === name) { currentBucket = null; currentPrefix = ''; renderObjects([]); }
    toast('Bucket deleted');
    loadBuckets();
  } else toast('Error deleting bucket', true);
}

// ── Objects ───────────────────────────────────────────────────────────────────

async function loadObjects() {
  if (!currentBucket) return;
  const r = await fetch(`/api/buckets/${currentBucket}/objects?prefix=${encodeURIComponent(currentPrefix)}`);
  const d = await r.json();
  renderObjects(d.objects || []);
  renderBreadcrumb();
}

function renderObjects(objects) {
  const tbody = document.getElementById('object-list');
  const empty = document.getElementById('empty-msg');
  tbody.innerHTML = '';
  if (!objects.length) { empty.style.display = ''; return; }
  empty.style.display = 'none';

  for (const obj of objects) {
    const tr = document.createElement('tr');
    const displayName = obj.isFolder
      ? '📁 ' + obj.key.replace(currentPrefix, '').replace(/\/$/, '')
      : '📄 ' + obj.key.replace(currentPrefix, '');
    const size = obj.isFolder ? '—' : formatBytes(obj.size);
    const modified = obj.isFolder ? '—' : new Date(obj.lastModified).toLocaleString();
    const actions = obj.isFolder ? '' : `
      <button onclick="downloadObject('${obj.key}')" title="Download">↓</button>
      <button onclick="presignObject('${obj.key}')" title="Copy link">🔗</button>
      <button onclick="deleteObject('${obj.key}')" title="Delete">🗑</button>
    `;
    tr.innerHTML = `
      <td><input type="checkbox" class="row-check" data-key="${obj.key}" ${obj.isFolder ? 'disabled' : ''}></td>
      <td class="name">${displayName}</td>
      <td>${size}</td>
      <td>${modified}</td>
      <td><div class="actions">${actions}</div></td>
    `;
    if (obj.isFolder) {
      tr.querySelector('.name').addEventListener('click', () => {
        currentPrefix = obj.key;
        loadObjects();
      });
    }
    tbody.appendChild(tr);
  }
  updateBulkDeleteBtn();
  document.querySelectorAll('.row-check').forEach(cb =>
    cb.addEventListener('change', updateBulkDeleteBtn)
  );
}

function renderBreadcrumb() {
  const bc = document.getElementById('breadcrumb');
  if (!currentBucket) { bc.innerHTML = ''; return; }
  const parts = currentPrefix.split('/').filter(Boolean);
  let html = `<span onclick="selectBucket('${currentBucket}')">${currentBucket}</span>`;
  let path = '';
  for (const part of parts) {
    path += part + '/';
    const p = path;
    html += ` / <span onclick="navigateTo('${p}')">${part}</span>`;
  }
  bc.innerHTML = html;
}

function navigateTo(prefix) {
  currentPrefix = prefix;
  loadObjects();
}

function toggleAll(master) {
  document.querySelectorAll('.row-check:not(:disabled)').forEach(cb => cb.checked = master.checked);
  updateBulkDeleteBtn();
}

function updateBulkDeleteBtn() {
  const anyChecked = [...document.querySelectorAll('.row-check:not(:disabled)')].some(cb => cb.checked);
  document.getElementById('btn-bulk-delete').disabled = !anyChecked;
}

async function deleteObject(key) {
  if (!confirm(`Delete "${key}"?`)) return;
  const r = await fetch(`/api/buckets/${currentBucket}/objects/${encodeKey(key)}`, { method: 'DELETE' });
  if (r.ok) { toast('Deleted'); loadObjects(); }
  else toast('Error deleting', true);
}

async function bulkDelete() {
  const keys = [...document.querySelectorAll('.row-check:checked')].map(cb => cb.dataset.key);
  if (!keys.length) return;
  if (!confirm(`Delete ${keys.length} object(s)?`)) return;
  const r = await fetch(`/api/buckets/${currentBucket}/objects`, {
    method: 'DELETE',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ keys }),
  });
  if (r.ok) { toast(`${keys.length} object(s) deleted`); loadObjects(); }
  else toast('Error deleting', true);
}

function downloadObject(key) {
  window.location.href = `/api/buckets/${currentBucket}/objects/${encodeKey(key)}`;
}

async function presignObject(key) {
  const r = await fetch(`/api/buckets/${currentBucket}/presign/${encodeKey(key)}`);
  const d = await r.json();
  if (r.ok) {
    await navigator.clipboard.writeText(d.url);
    toast('Link copied to clipboard');
  } else toast('Error generating link', true);
}

async function promptNewFolder() {
  const name = await showModal('Folder name:', '');
  if (!name) return;
  const prefix = currentPrefix + name;
  const r = await fetch(`/api/buckets/${currentBucket}/folders`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ prefix }),
  });
  if (r.ok) { toast('Folder created'); loadObjects(); }
  else { const d = await r.json(); toast('Error: ' + d.error, true); }
}

// ── Upload ────────────────────────────────────────────────────────────────────

async function uploadFile(file) {
  if (!currentBucket) return toast('Select a bucket first', true);
  const fd = new FormData();
  fd.append('file', file);
  fd.append('prefix', currentPrefix);
  const r = await fetch(`/api/buckets/${currentBucket}/objects`, { method: 'POST', body: fd });
  if (r.ok) { toast(`Uploaded ${file.name}`); loadObjects(); }
  else { const d = await r.json(); toast('Upload failed: ' + d.error, true); }
}

function handleDrop(e) {
  e.preventDefault();
  document.getElementById('drop-zone').classList.remove('drag-over');
  for (const f of e.dataTransfer.files) uploadFile(f);
}

// ── Modal ─────────────────────────────────────────────────────────────────────

function showModal(message, placeholder) {
  return new Promise(resolve => {
    document.getElementById('modal-msg').textContent = message;
    const input = document.getElementById('modal-input');
    input.placeholder = placeholder;
    input.value = '';
    document.getElementById('modal-overlay').style.display = 'flex';
    input.focus();

    const ok = document.getElementById('modal-ok');
    const done = val => { closeModal(); resolve(val); };
    ok.onclick = () => done(input.value.trim() || null);
    input.onkeydown = e => { if (e.key === 'Enter') done(input.value.trim() || null); };
    document.getElementById('modal-cancel').onclick = () => done(null);
  });
}

function closeModal() {
  document.getElementById('modal-overlay').style.display = 'none';
}

// ── Helpers ───────────────────────────────────────────────────────────────────

function toast(msg, isError = false) {
  const t = document.getElementById('toast');
  t.textContent = msg;
  t.style.background = isError ? '#c62828' : '#333';
  t.classList.add('show');
  setTimeout(() => t.classList.remove('show'), 3000);
}

function formatBytes(bytes) {
  if (bytes === 0) return '0 B';
  const k = 1024, sizes = ['B', 'KB', 'MB', 'GB'];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return (bytes / Math.pow(k, i)).toFixed(1) + ' ' + sizes[i];
}

function encodeKey(key) {
  return key.split('/').map(encodeURIComponent).join('/');
}
```

- [ ] **Step 2: Commit**

```bash
git add web/static/app.js
git commit -m "feat: add frontend JavaScript"
```

---

## Task 10: main.go — wire server and routes

**Files:**
- Create: `main.go`

- [ ] **Step 1: Create main.go**

Create `main.go`:

```go
package main

import (
	"embed"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/yourorg/s3-local-console/internal/auth"
	"github.com/yourorg/s3-local-console/internal/handler"
	s3client "github.com/yourorg/s3-local-console/internal/s3"
)

//go:embed web/static web/templates
var webFS embed.FS

type appConfig struct {
	Username           string
	Password           string
	Port               string
	LocalstackEndpoint string
	AWSRegion          string
	AWSAccessKeyID     string
	AWSSecretAccessKey string
	MaxUploadMB        int64
	PresignTTLMinutes  int
	PresignEndpoint    string
}

func loadConfig() appConfig {
	maxMB, _ := strconv.ParseInt(getenv("MAX_UPLOAD_MB", "100"), 10, 64)
	ttl, _ := strconv.Atoi(getenv("PRESIGN_TTL_MINUTES", "60"))
	return appConfig{
		Username:           getenv("CONSOLE_USERNAME", "admin"),
		Password:           getenv("CONSOLE_PASSWORD", "changeme"),
		Port:               getenv("PORT", "8088"),
		LocalstackEndpoint: getenv("LOCALSTACK_ENDPOINT", "http://localstack:4566"),
		AWSRegion:          getenv("AWS_REGION", "us-east-1"),
		AWSAccessKeyID:     getenv("AWS_ACCESS_KEY_ID", "test"),
		AWSSecretAccessKey: getenv("AWS_SECRET_ACCESS_KEY", "test"),
		MaxUploadMB:        maxMB,
		PresignTTLMinutes:  ttl,
		PresignEndpoint:    getenv("PRESIGN_ENDPOINT", ""),
	}
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func main() {
	cfg := loadConfig()

	s3c, err := s3client.New(cfg.LocalstackEndpoint, cfg.AWSRegion, cfg.AWSAccessKeyID, cfg.AWSSecretAccessKey)
	if err != nil {
		log.Fatalf("failed to create S3 client: %v", err)
	}

	h := handler.New(s3c, cfg.MaxUploadMB, cfg.PresignTTLMinutes, cfg.PresignEndpoint)

	tmpl := template.Must(template.ParseFS(webFS, "web/templates/index.html"))
	staticFS, _ := fs.Sub(webFS, "web/static")

	mux := http.NewServeMux()

	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	mux.HandleFunc("GET /health", h.Health)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		tmpl.Execute(w, nil)
	})

	mux.HandleFunc("GET /api/buckets", h.ListBuckets)
	mux.HandleFunc("POST /api/buckets", h.CreateBucket)
	mux.HandleFunc("DELETE /api/buckets/{name}", h.DeleteBucket)
	mux.HandleFunc("GET /api/buckets/{name}/objects", h.ListObjects)
	mux.HandleFunc("POST /api/buckets/{name}/objects", h.UploadObject)
	mux.HandleFunc("GET /api/buckets/{name}/objects/{key...}", h.DownloadObject)
	mux.HandleFunc("DELETE /api/buckets/{name}/objects/{key...}", h.DeleteObject)
	mux.HandleFunc("DELETE /api/buckets/{name}/objects", h.BulkDeleteObjects)
	mux.HandleFunc("POST /api/buckets/{name}/folders", h.CreateFolder)
	mux.HandleFunc("GET /api/buckets/{name}/presign/{key...}", h.PresignObject)

	// /health and /static are exempt from auth
	protected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" || len(r.URL.Path) >= 8 && r.URL.Path[:8] == "/static/" {
			mux.ServeHTTP(w, r)
			return
		}
		auth.BasicAuth(cfg.Username, cfg.Password, mux).ServeHTTP(w, r)
	})

	log.Printf("S3 Console listening on :%s", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, protected); err != nil {
		log.Fatal(err)
	}
}
```

- [ ] **Step 2: Verify the full project compiles**

```bash
go build ./...
```

Expected: binary `s3-local-console` produced, no errors.

- [ ] **Step 3: Run all tests**

```bash
go test ./... -v
```

Expected: all tests PASS.

- [ ] **Step 4: Commit**

```bash
git add main.go
git commit -m "feat: wire server routes and main entry point"
```

---

## Task 11: Docker and deployment files

**Files:**
- Create: `Dockerfile`
- Create: `docker-compose.yml`
- Create: `.env.example`

- [ ] **Step 1: Create Dockerfile**

Create `Dockerfile`:

```dockerfile
FROM golang:1.23-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o s3-console .

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/s3-console .
EXPOSE 8088
CMD ["./s3-console"]
```

- [ ] **Step 2: Create docker-compose.yml**

Create `docker-compose.yml`:

```yaml
services:
  localstack:
    image: localstack/localstack:latest
    environment:
      - PERSISTENCE=${LOCALSTACK_PERSISTENCE:-0}
    volumes:
      - localstack-data:/var/lib/localstack
    ports:
      - "4566:4566"
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:4566/_localstack/health"]
      interval: 5s
      timeout: 3s
      retries: 10

  s3-console:
    build: .
    ports:
      - "${PORT:-8088}:8088"
    env_file: .env
    depends_on:
      localstack:
        condition: service_healthy
    restart: unless-stopped

volumes:
  localstack-data:
```

- [ ] **Step 3: Create .env.example**

Create `.env.example`:

```env
# Basic Auth credentials for the web console
CONSOLE_USERNAME=admin
CONSOLE_PASSWORD=changeme

# LocalStack S3 endpoint (internal Docker network address)
LOCALSTACK_ENDPOINT=http://localstack:4566
AWS_REGION=us-east-1
AWS_ACCESS_KEY_ID=test
AWS_SECRET_ACCESS_KEY=test

# Set to 1 to persist S3 data across container restarts, 0 for ephemeral
LOCALSTACK_PERSISTENCE=0

# Web console port
PORT=8088

# Upload size limit in MB
MAX_UPLOAD_MB=100

# Pre-signed URL TTL in minutes
PRESIGN_TTL_MINUTES=60

# Public endpoint for pre-signed URLs (replace with server public IP if needed)
# Example: http://192.168.1.100:4566
# Leave empty to use the internal LocalStack endpoint
PRESIGN_ENDPOINT=
```

- [ ] **Step 4: Create .gitignore**

Create `.gitignore`:

```
.env
s3-console
*.exe
```

- [ ] **Step 5: Commit**

```bash
git add Dockerfile docker-compose.yml .env.example .gitignore
git commit -m "feat: add Dockerfile, docker-compose, and .env.example"
```

---

## Task 12: End-to-end smoke test

- [ ] **Step 1: Copy env and start services**

```bash
cp .env.example .env
docker compose up -d --build
```

Expected: both `localstack` and `s3-console` containers start. Wait ~15 seconds for LocalStack to be healthy.

- [ ] **Step 2: Check health endpoint**

```bash
curl http://localhost:8088/health
```

Expected:
```json
{"status":"ok"}
```

- [ ] **Step 3: Open browser and run through all features**

Open `http://localhost:8088` in a browser. Log in with `admin` / `changeme`.

Verify each feature works end-to-end:
- [ ] Create a bucket → appears in sidebar
- [ ] Select bucket → object panel loads (empty)
- [ ] Create a folder → folder row appears
- [ ] Upload a file via button → file row appears with size and date
- [ ] Upload a file via drag-and-drop → file row appears
- [ ] Click download button → file downloads
- [ ] Click 🔗 button → toast shows "Link copied to clipboard"
- [ ] Paste the presigned link in a new browser tab → file downloads
- [ ] Check bulk select → checkboxes appear, "Delete Selected" enables
- [ ] Bulk delete two files → both removed, toast confirms
- [ ] Click 🗑 on a single file → confirm dialog, file removed
- [ ] Delete a bucket → removed from sidebar

- [ ] **Step 4: Test persistence toggle**

```bash
# Stop, enable persistence, restart
docker compose down
sed -i 's/LOCALSTACK_PERSISTENCE=0/LOCALSTACK_PERSISTENCE=1/' .env
docker compose up -d
```

Create a bucket and upload a file. Then:

```bash
docker compose restart localstack
```

Wait 10 seconds, reload browser — bucket and file should still be present.

- [ ] **Step 5: Final commit**

```bash
git add .
git commit -m "chore: finalize implementation and verify e2e"
```
