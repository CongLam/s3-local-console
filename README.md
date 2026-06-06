# S3 Local Console

A web UI for managing S3 (LocalStack) — no CLI, no SSH required.

Access it from a browser at `http://<server-ip>:8088`.

---

## Requirements

- Docker ≥ 20
- Docker Compose ≥ 2

---

## Getting Started

```bash
# 1. Copy the config file
cp .env.example .env

# 2. Set login credentials (required)
#    Open .env and edit CONSOLE_USERNAME, CONSOLE_PASSWORD

# 3. Start
docker compose up -d

# 4. Open the browser
http://localhost:8088
```

On first start, LocalStack needs about 10–20 seconds to become ready.

---

## Configuration (`.env`)

| Variable | Default | Description |
|---|---|---|
| `CONSOLE_USERNAME` | `admin` | Login username |
| `CONSOLE_PASSWORD` | `changeme` | Password — **change it before use** |
| `PORT` | `8088` | Web console port |
| `LOCALSTACK_ENDPOINT` | `http://localstack:4566` | LocalStack address (keep as-is when using Docker Compose) |
| `LOCALSTACK_PORT` | `4566` | LocalStack port exposed on the host |
| `LOCALSTACK_PERSISTENCE` | `0` | `1` = keep data across restarts, `0` = wipe on restart |
| `MAX_UPLOAD_MB` | `100` | Upload file size limit (MB) |
| `PRESIGN_TTL_MINUTES` | `60` | Pre-signed link lifetime (minutes) |
| `PRESIGN_ENDPOINT` | _(empty)_ | Public address used to build download links (see below) |

### Pre-signed URL

If the server runs on a different machine (not localhost), set `PRESIGN_ENDPOINT` so download links are usable from the browser:

```env
PRESIGN_ENDPOINT=http://192.168.1.100:4566
```

Replace `192.168.1.100` with the server's actual IP.

---

## Features

### Bucket

| Action | How to use |
|---|---|
| List buckets | The left panel loads automatically when the page opens |
| Create bucket | Click the **+** button on the left panel, enter a name |
| Select bucket | Click a bucket name in the list |
| Delete bucket | Click **✕** next to the bucket name |

> Deleting a bucket also deletes all files inside it. The console empties the bucket automatically before removing it.

### File & Folder

| Action | How to use |
|---|---|
| Browse files | Click a bucket to see its contents; click a folder to go deeper |
| Create folder | Click **+ New Folder**, enter a name |
| Upload file | Click **↑ Upload File** or drag and drop a file onto the drop zone |
| Upload multiple files | Select several files at once or drag and drop multiple files |
| Download | Click the **↓** button next to a file |
| Delete a file | Click the **🗑** button next to a file, then confirm |
| Delete multiple files | Tick the checkboxes, then click **🗑 Delete Selected** |
| Navigate | Click the breadcrumb to go back to a parent folder |

### Temporary Download Links (Pre-signed URL)

Click the **🔗** button next to a file to generate a time-limited download link (default 60 minutes). The link is copied to the clipboard automatically — you can send it to others to download the file without logging in.

---

## Stop / Restart

```bash
# Stop (keep volume data)
docker compose stop

# Restart
docker compose start

# Stop and remove containers (volume kept)
docker compose down

# Stop and remove everything, including data
docker compose down -v
```

---

## Deploy to a Server

```bash
# On the Ubuntu server
git clone <repo-url> s3-local-console
cd s3-local-console
cp .env.example .env
# Edit .env: CONSOLE_PASSWORD, PRESIGN_ENDPOINT
docker compose up -d
```

To keep S3 data after the server restarts:

```env
LOCALSTACK_PERSISTENCE=1
```

> **Note:** Persistence depends on the LocalStack version. LocalStack Community edition v4 may not fully support it. If you need guaranteed persistence, consider [LocalStack Pro](https://localstack.cloud/).

---

## Health Check

```bash
# View logs
docker compose logs -f s3-console
docker compose logs -f localstack

# Check health
curl http://localhost:8088/health
```

Response `{"status":"ok"}` means the system is working normally.
