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
