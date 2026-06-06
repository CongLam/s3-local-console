package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi"
	"github.com/yourorg/s3-local-console/internal/handler"
	s3pkg "github.com/yourorg/s3-local-console/internal/s3"
)

func TestListBuckets_OK(t *testing.T) {
	mock := &s3pkg.MockClient{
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
	mock := &s3pkg.MockClient{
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
	mock := &s3pkg.MockClient{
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
	mock := &s3pkg.MockClient{}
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
	mock := &s3pkg.MockClient{
		DeleteBucketFn: func(ctx context.Context, name string) error {
			deleted = name
			return nil
		},
	}
	h := handler.New(mock, 100, 60, "")
	req := httptest.NewRequest(http.MethodDelete, "/api/buckets/my-bucket", nil)
	// Inject chi path param (Go 1.21 compatible — no r.PathValue)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("name", "my-bucket")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rr := httptest.NewRecorder()
	h.DeleteBucket(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rr.Code)
	}
	if deleted != "my-bucket" {
		t.Fatalf("expected my-bucket, got %q", deleted)
	}
}
