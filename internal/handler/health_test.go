package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CongLam/s3-local-console/internal/handler"
	s3pkg "github.com/CongLam/s3-local-console/internal/s3"
)

func TestHealth_OK(t *testing.T) {
	mock := &s3pkg.MockClient{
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
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("expected status ok, got %q", body["status"])
	}
}

func TestHealth_Unavailable(t *testing.T) {
	mock := &s3pkg.MockClient{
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
	var body map[string]string
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if body["status"] != "unavailable" {
		t.Fatalf("expected status unavailable, got %q", body["status"])
	}
	if body["error"] == "" {
		t.Fatal("expected non-empty error field")
	}
}
