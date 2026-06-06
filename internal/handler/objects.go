package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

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
	bucket := chi.URLParam(r, "name")
	key := chi.URLParam(r, "key")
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
	bucket := chi.URLParam(r, "name")
	key := chi.URLParam(r, "key")
	if err := h.s3.DeleteObject(r.Context(), bucket, key); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) BulkDeleteObjects(w http.ResponseWriter, r *http.Request) {
	bucket := chi.URLParam(r, "name")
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
	bucket := chi.URLParam(r, "name")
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
	bucket := chi.URLParam(r, "name")
	key := chi.URLParam(r, "key")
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
