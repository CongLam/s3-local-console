package main

import (
	"embed"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/go-chi/chi"
	"github.com/CongLam/s3-local-console/internal/auth"
	"github.com/CongLam/s3-local-console/internal/handler"
	s3client "github.com/CongLam/s3-local-console/internal/s3"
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
	return appConfig{
		Username:           getenv("CONSOLE_USERNAME", "admin"),
		Password:           getenv("CONSOLE_PASSWORD", "changeme"),
		Port:               getenv("PORT", "8088"),
		LocalstackEndpoint: getenv("LOCALSTACK_ENDPOINT", "http://localstack:4566"),
		AWSRegion:          getenv("AWS_REGION", "us-east-1"),
		AWSAccessKeyID:     getenv("AWS_ACCESS_KEY_ID", "test"),
		AWSSecretAccessKey: getenv("AWS_SECRET_ACCESS_KEY", "test"),
		MaxUploadMB:        int64(getenvInt("MAX_UPLOAD_MB", 100)),
		PresignTTLMinutes:  getenvInt("PRESIGN_TTL_MINUTES", 60),
		PresignEndpoint:    getenv("PRESIGN_ENDPOINT", ""),
	}
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		log.Printf("invalid %s=%q, using default %d", key, v, fallback)
		return fallback
	}
	return n
}

func main() {
	cfg := loadConfig()

	s3c, err := s3client.New(cfg.LocalstackEndpoint, cfg.AWSRegion, cfg.AWSAccessKeyID, cfg.AWSSecretAccessKey)
	if err != nil {
		log.Fatalf("failed to create S3 client: %v", err)
	}

	h := handler.New(s3c, cfg.MaxUploadMB, cfg.PresignTTLMinutes, cfg.PresignEndpoint)

	tmpl := template.Must(template.ParseFS(webFS, "web/templates/index.html"))
	staticFS, err := fs.Sub(webFS, "web/static")
	if err != nil {
		log.Fatalf("failed to create static FS: %v", err)
	}

	r := chi.NewRouter()

	// /health and /static are exempt from auth
	r.Get("/health", h.Health)
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))

	// Protected routes
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return auth.BasicAuth(cfg.Username, cfg.Password, next)
		})

		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			if err := tmpl.Execute(w, nil); err != nil {
				log.Printf("template error: %v", err)
			}
		})

		r.Get("/api/buckets", h.ListBuckets)
		r.Post("/api/buckets", h.CreateBucket)
		r.Delete("/api/buckets/{name}", h.DeleteBucket)

		r.Get("/api/buckets/{name}/objects", h.ListObjects)
		r.Post("/api/buckets/{name}/objects", h.UploadObject)
		r.Delete("/api/buckets/{name}/objects", h.BulkDeleteObjects)
		r.Get("/api/buckets/{name}/objects/*", h.DownloadObject)
		r.Delete("/api/buckets/{name}/objects/*", h.DeleteObject)
		r.Post("/api/buckets/{name}/folders", h.CreateFolder)
		r.Delete("/api/buckets/{name}/folders/*", h.DeleteFolder)
		r.Get("/api/buckets/{name}/presign/*", h.PresignObject)
	})

	log.Printf("S3 Console listening on :%s", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, r); err != nil {
		log.Fatal(err)
	}
}
