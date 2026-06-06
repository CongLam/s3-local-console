# S3 Local Console — Design Spec

**Date:** 2026-06-06  
**Status:** Approved

## Overview

A lightweight web-based console for managing S3 objects on a LocalStack instance running in Docker Compose. The goal is to let all team members perform S3 operations (browse, upload, download, delete) via a browser without needing SSH access or CLI knowledge.

## Goals

- Team members can manage S3 buckets and objects via browser at `http://server-ip:8088`
- Simple shared Basic Auth protects the UI
- Single `docker compose up -d` to deploy everything
- Optional persistent storage via a single `.env` flag

## Non-Goals

- Multi-user accounts or role-based access control
- Integration with real AWS (LocalStack only)
- File preview or editing

## Architecture

```
┌─────────────────────────────────────────────┐
│              docker-compose.yml             │
│                                             │
│  ┌──────────────────┐  ┌─────────────────┐  │
│  │   s3-console     │  │   localstack    │  │
│  │  (Go binary)     │──▶  (S3 endpoint) │  │
│  │  port: 8088      │  │  port: 4566     │  │
│  └──────────────────┘  └────────┬────────┘  │
│                                 │           │
│                         ┌───────▼────────┐  │
│                         │  Docker Volume │  │
│                         │  (optional     │  │
│                         │   persistence) │  │
│                         └───────────────┘  │
└─────────────────────────────────────────────┘
         │
         ▼ HTTP :8088
    Browser (team members)
```

## Tech Stack

| Layer | Choice | Reason |
|---|---|---|
| Backend | Go (aws-sdk-go-v2) | Single binary, lightweight, no runtime needed |
| Frontend | Vanilla HTML/CSS/JS | Zero JS dependencies, embedded into binary |
| S3 | LocalStack | Local S3-compatible endpoint |
| Container | Docker + Docker Compose | Easy deploy, process management |

## File Structure

```
s3-local-console/
├── docker-compose.yml
├── .env.example
├── Dockerfile
├── main.go
├── internal/
│   ├── auth/         # basic auth middleware
│   ├── s3/           # s3 client wrapper (aws-sdk-go-v2)
│   └── handler/      # HTTP handlers
└── web/
    ├── static/       # CSS, JS (embedded into binary via go:embed)
    └── templates/    # HTML templates (embedded into binary via go:embed)
```

## UI Layout

```
┌─────────────────────────────────────────────────┐
│  S3 Console          [Bucket: my-bucket ▼] [+] │
├──────────────┬──────────────────────────────────┤
│ BUCKETS      │ ☐ 📁 images/                     │
│ ──────────   │ ☐ 📁 uploads/                    │
│ my-bucket ◀  │ ☐ 📄 readme.txt  2KB  [↓][🔗][🗑]│
│ other-bucket │ ☐ 📄 data.json  15KB  [↓][🔗][🗑]│
│              │                                  │
│ [+ New]      │ [☐ Select All] [🗑 Delete Selected]│
│              │ [+ New Folder]  [↑ Upload File]  │
│              │  ┌─────────────────────────────┐ │
│              │  │  Drop files here to upload  │ │
│              │  └─────────────────────────────┘ │
└──────────────┴──────────────────────────────────┘
```

Breadcrumb navigation when browsing nested prefixes: `my-bucket / images / 2024 /`

## Features

| Feature | Description |
|---|---|
| List buckets | Sidebar, click to select active bucket |
| Create bucket | "+ New" button in sidebar |
| Browse objects | Right panel, click folder to navigate into prefix |
| Create folder | "+ New Folder" creates an empty object ending with `/` |
| Upload file | "↑ Upload File" uploads to current prefix (multipart form) |
| Download file | "↓" button next to each file |
| Delete file | "🗑" button with confirm dialog |
| Delete bucket | Action on bucket name in sidebar |
| Bulk delete | Checkbox per file + "Delete Selected" button; confirm before executing |
| Pre-signed URL | "🔗" button generates a temporary link valid for 1 hour (configurable via `PRESIGN_TTL_MINUTES`) |
| Drag & drop upload | Drop zone in the file panel; uses HTML5 native drag events, no JS library needed |

## HTTP API

All endpoints require Basic Auth.

```
GET    /                                     HTML UI
GET    /api/buckets                          List buckets
POST   /api/buckets                          Create bucket        {name}
DELETE /api/buckets/:name                    Delete bucket
GET    /api/buckets/:name/objects?prefix=    List objects
POST   /api/buckets/:name/objects            Upload file (multipart)
GET    /api/buckets/:name/objects/*key       Download file
DELETE /api/buckets/:name/objects/*key       Delete file
POST   /api/buckets/:name/folders            Create key prefix    {prefix}
DELETE /api/buckets/:name/objects            Bulk delete          {keys: [...]}
POST   /api/buckets/:name/objects/*key/presign  Generate pre-signed URL
GET    /health                               LocalStack health check (no auth required)
```

## Configuration (`.env.example`)

```env
# Basic Auth
CONSOLE_USERNAME=admin
CONSOLE_PASSWORD=changeme

# LocalStack
LOCALSTACK_ENDPOINT=http://localstack:4566
AWS_REGION=us-east-1
AWS_ACCESS_KEY_ID=test
AWS_SECRET_ACCESS_KEY=test

# Persistence (1 = persist data across restarts, 0 = ephemeral)
LOCALSTACK_PERSISTENCE=0

# Server
PORT=8088

# Upload limit in MB (default 100)
MAX_UPLOAD_MB=100

# Pre-signed URL TTL in minutes (default 60)
PRESIGN_TTL_MINUTES=60
```

## Error Handling

| Scenario | Behavior |
|---|---|
| LocalStack unreachable | Banner "S3 unavailable" shown on UI; server stays up |
| File exceeds `MAX_UPLOAD_MB` | HTTP 413 with clear message |
| Bucket or object not found | HTTP 404 with message |
| Wrong Basic Auth credentials | HTTP 401, browser shows login prompt again |

## Docker Setup

**Dockerfile (multi-stage):**
```dockerfile
FROM golang:1.23-alpine AS builder
WORKDIR /app
COPY . .
RUN go build -o s3-console .

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/s3-console .
EXPOSE 8088
CMD ["./s3-console"]
```

Final image size: ~15MB.

**docker-compose.yml:**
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

  s3-console:
    build: .
    ports:
      - "${PORT:-8088}:8088"
    env_file: .env
    depends_on:
      - localstack

volumes:
  localstack-data:
```

## Deploy Steps

```bash
git clone <repo> && cd s3-local-console
cp .env.example .env   # set CONSOLE_USERNAME and CONSOLE_PASSWORD
docker compose up -d
# open http://server-ip:8088
```
