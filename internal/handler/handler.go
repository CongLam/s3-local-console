package handler

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/CongLam/s3-local-console/internal/s3"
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
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("json encode error: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
