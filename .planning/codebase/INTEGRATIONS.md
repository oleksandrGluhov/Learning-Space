---
last_mapped_commit: 227d5c9072b0e970be04827a81b0d3ba78d73d20
last_mapped_at: 2026-11-29
---
# External Integrations

**Analysis Date:** 2026-11-29

## APIs & External Services

**LLM chat (optional):**
- NVIDIA NIM hosted API (build.nvidia.com) by default; any OpenAI-compatible service via `AI_BASE_URL` (README and `.env.example` mention Groq and local Ollama as examples)
  - SDK/Client: none; custom `net/http` client in `backend/internal/ai/nim.go` (`NIM` type, `Generate` method)
  - Endpoint: `POST {AI_BASE_URL}/chat/completions`
  - Auth: `AI_API_KEY` sent as `Authorization: Bearer` header only
  - Model: `AI_MODEL` (default `meta/llama-3.3-70b-instruct`)
  - Called from: `backend/internal/api/chat.go` via `POST /api/chat`
  - Interface: `ai.Client` in `backend/internal/ai/ai.go`; nil when no key is set, and chat endpoints return 503

No other third-party HTTP APIs, SDKs, or cloud services were detected in `backend/` or `frontend/src/`.

## Data Storage

**Databases:**
- PostgreSQL 17 (`postgres:17-alpine` image, `docker-compose.yml`, service `db`, container `learnin-db`)
  - Connection: `DATABASE_URL` env var (`backend/internal/config/config.go`)
  - Driver/pool: pgx v5 `pgxpool` (`backend/internal/db/db.go`, `Open`), with a 5-second ping on startup
  - Migrations: goose, embedded via `backend/migrations/migrations.go`, applied on every backend start (`db.Migrate`)
  - Tables (from migrations): `subjects` (`00001_init.sql`), `files` (`00001_init.sql`), `highlights` (`00002_highlights.sql`)
  - Store layer: `backend/internal/store/store.go`, `subjects.go`, `files.go`, `highlights.go`
  - Host port bound to `127.0.0.1:5432` only

**File Storage:**
- Local filesystem only
  - Location: `UPLOAD_DIR` (default `./uploads`, in the repo at `backend/uploads/`, gitignored)
  - Layout: per-subject subdirectories, per README (`backend/uploads/<subject id>/`); the database stores metadata and a unique `stored_name` (UUID-based)
  - Upload handling: `backend/internal/api/files.go`; size limit `MAX_UPLOAD_MB` via `http.MaxBytesReader`
  - Serving: `GET /api/files/:id/content` uses `http.ServeContent` (supports Range requests)
  - Frontend fetches the PDF bytes directly (`frontend/src/PdfViewer.jsx`, `fetch(file, ...)`)

**Caching:**
- None detected

## Authentication & Identity

**Auth Provider:**
- None. The API has no authentication or user model; all endpoints are open to anyone who can reach the backend port.
- Secrets handling: the NIM key is kept in the `Authorization` header and not written to URLs or logs (`backend/internal/ai/nim.go`, comment at line 75).

## Monitoring & Observability

**Error Tracking:**
- None detected

**Logs:**
- Standard library `log` package. Startup messages in `backend/main.go` (in Ukrainian). Chat request logging is commented out in `backend/internal/ai/nim.go`.

**Health:**
- `GET /api/health` (`backend/internal/api/api.go`), called by `frontend/src/App.jsx` to show backend status

## CI/CD & Deployment

**Hosting:**
- Not detected. Local development only, per `README.md`.

**CI Pipeline:**
- None detected (no `.github/workflows`, no CI config files found)

## Environment Configuration

**Required env vars:**
- `DATABASE_URL` - required by backend (`config.Load` returns an error if empty)

**Optional env vars:**
- `PORT` (default `8081`), `UPLOAD_DIR`, `MAX_UPLOAD_MB` (default `50`), `AI_API_KEY`, `AI_MODEL`, `AI_BASE_URL`, `GIN_MODE`
- Compose: `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`

**Secrets location:**
- Root `.env` file (gitignored by `.gitignore`), copied from `.env.example`. The `.env` file exists in the working tree; its values were not read for this document.
- Note: `.env.example` contains a placeholder password `change_me` that must match `POSTGRES_PASSWORD` and the password inside `DATABASE_URL`.

## Webhooks & Callbacks

**Incoming:**
- None. The backend exposes only the REST routes under `/api` (health, subjects, files, highlights, chat).

**Outgoing:**
- Chat completions request to the configured `AI_BASE_URL` (only when `AI_API_KEY` is set). No other outbound calls detected.

## Internal Service Wiring

- Vite dev server (`frontend/vite.config.js`, port 5173) proxies `/api` to the Go backend on `localhost:8081`. No CORS configuration is used.
- Backend connects to PostgreSQL over `DATABASE_URL`; the Docker Compose service is the default target.

---

*Integration audit: 2026-11-29*
