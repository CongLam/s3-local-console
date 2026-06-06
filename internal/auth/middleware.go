package auth

import (
	"crypto/subtle"
	"net/http"
)

func BasicAuth(username, password string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		uOK := subtle.ConstantTimeCompare([]byte(u), []byte(username))
		pOK := subtle.ConstantTimeCompare([]byte(p), []byte(password))
		if !ok || uOK+pOK != 2 {
			w.Header().Set("WWW-Authenticate", `Basic realm="S3 Console"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
