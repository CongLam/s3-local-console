package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/go-chi/chi"
)

func (h *Handler) ListObjects(w http.ResponseWriter, r *http.Request) {
	bucket := chi.URLParam(r, "name")
	prefix := r.URL.Query().Get("prefix")
	objects, err := h.s3.ListObjects(r.Context(), bucket, prefix)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"objects": objects})
}

func (h *Handler) UploadObject(w http.ResponseWriter, r *http.Request) {
	bucket := chi.URLParam(r, "name")
	r.Body = http.MaxBytesReader(w, r.Body, h.maxUploadBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "file exceeds size limit")
		} else {
			writeError(w, http.StatusBadRequest, "invalid multipart form")
		}
		return
	}
	prefix := r.FormValue("prefix")
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file is required")
		return
	}
	defer file.Close()

	filename := path.Base(header.Filename)
	key := strings.TrimSuffix(prefix, "/")
	if key != "" {
		key = key + "/" + filename
	} else {
		key = filename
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
	bucket := chi.URLParam(r, "name")
	key := chi.URLParam(r, "*")
	body, size, err := h.s3.GetObject(r.Context(), bucket, key)
	if err != nil {
		var noSuchKey *types.NoSuchKey
		if errors.As(err, &noSuchKey) {
			writeError(w, http.StatusNotFound, "object not found")
		} else {
			writeError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	defer body.Close()
	filename := path.Base(key)
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": filename})
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.Header().Set("Content-Type", "application/octet-stream")
	if _, err := io.Copy(w, body); err != nil {
		log.Printf("download copy error: %v", err)
	}
}

func (h *Handler) DeleteObject(w http.ResponseWriter, r *http.Request) {
	bucket := chi.URLParam(r, "name")
	key := chi.URLParam(r, "*")
	if err := h.s3.DeleteObject(r.Context(), bucket, key); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) BulkDeleteObjects(w http.ResponseWriter, r *http.Request) {
	bucket := chi.URLParam(r, "name")
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Keys []string `json:"keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.Keys) == 0 {
		writeError(w, http.StatusBadRequest, "keys is required")
		return
	}
	if len(req.Keys) > 1000 {
		writeError(w, http.StatusBadRequest, "cannot delete more than 1000 objects at once")
		return
	}
	if err := h.s3.DeleteObjects(r.Context(), bucket, req.Keys); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) CreateFolder(w http.ResponseWriter, r *http.Request) {
	bucket := chi.URLParam(r, "name")
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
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

func (h *Handler) DeleteFolder(w http.ResponseWriter, r *http.Request) {
	bucket := chi.URLParam(r, "name")
	prefix := chi.URLParam(r, "*")
	if prefix == "" {
		writeError(w, http.StatusBadRequest, "folder prefix is required")
		return
	}
	if err := h.s3.DeleteFolder(r.Context(), bucket, prefix); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) PresignObject(w http.ResponseWriter, r *http.Request) {
	bucket := chi.URLParam(r, "name")
	key := chi.URLParam(r, "*")
	presignURL, err := h.s3.PresignGetURL(r.Context(), bucket, key, h.presignTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if h.presignEndpoint != "" {
		parsed, err := url.Parse(presignURL)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to parse presigned URL")
			return
		}
		pub, err := url.Parse(h.presignEndpoint)
		if err != nil || pub.Host == "" {
			writeError(w, http.StatusInternalServerError, "invalid presign endpoint configuration")
			return
		}
		parsed.Scheme = pub.Scheme
		parsed.Host = pub.Host
		presignURL = parsed.String()
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": presignURL})
}
