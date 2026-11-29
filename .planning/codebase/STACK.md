---
last_mapped_commit: 227d5c9072b0e970be04827a81b0d3ba78d73d20
last_mapped_at: 2026-11-29
---
# Technology Stack

**Analysis Date:** 2026-11-29

## Languages

**Primary:**
- Go - backend API, DB access, migrations, AI client (`backend/main.go`, `backend/internal/**`)
- JavaScript (ES modules, JSX) - frontend SPA (`frontend/src/**/*.jsx`, `frontend/src/**/*.js`)

**Secondary:**
- SQL - schema migrations, goose format (`backend/migrations/00001_init.sql`, `backend/migrations/00002_highlights.sql`)
- CSS - global styles (`frontend/src/index.css`)
- YAML - local infrastructure (`docker-compose.yml`)

## Runtime

**Environment:**
- Go module `learnin-space`, declared `go 1.27` (`backend/go.mod`)
- Node.js (version not pinned; no `.nvmrc` or `engines` field detected)
- PostgreSQL 17 (Docker image `postgres:17-alpine`, `docker-compose.yml`)

**Package Managers:**
- Go modules - `backend/go.mod`, `backend/go.sum`
- npm - `frontend/package.json`
- Lockfile: `frontend/package-lock.json` present; `backend/go.sum` present
- No root-level package manager manifest (root `node_modules/` exists but is not declared in any manifest at the root)

## Frameworks

**Core (backend):**
- Gin `v1.12.0` - HTTP router and middleware (`backend/internal/api/api.go`, `NewRouter`)
- pgx `v5.13.0` (`github.com/jackc/pgx/v5`) - PostgreSQL driver and `pgxpool` connection pool (`backend/internal/db/db.go`)
- goose `v3.30.1` (`github.com/pressly/goose/v3`) - schema migrations, embedded FS, run automatically on startup (`backend/migrations/migrations.go`, `backend/internal/db/db.go`)

**Core (frontend):**
- React `^18.3.1` and react-dom `^18.3.1` - UI (`frontend/src/main.jsx`, `frontend/src/App.jsx`)
- pdfjs-dist `5.4.296` - in-browser PDF rendering and text selection (`frontend/src/PdfViewer.jsx`, `frontend/src/pdfSelection.js`)

**Testing:**
- Go `testing` standard library - backend tests (`backend/internal/api/api_test.go`, `backend/internal/api/chat_test.go`, `backend/internal/ai/nim_test.go`). Tests require a real PostgreSQL via `TEST_DATABASE_URL`; they are skipped when it is unset.
- No frontend test framework detected (no Jest, Vitest, or test script in `frontend/package.json`).

**Build/Dev:**
- Vite `^5.4.11` - dev server and bundler; dev server on port 5173, proxies `/api` to `http://localhost:8081` (`frontend/vite.config.js`)
- `@vitejs/plugin-react` `^4.3.4` - React Fast Refresh and JSX transform (`frontend/vite.config.js`)
- npm scripts: `dev`, `build`, `preview` (`frontend/package.json`)
- Build output: `frontend/dist/` (gitignored)

## Key Dependencies

**Critical (backend, direct):**
- `github.com/gin-gonic/gin` v1.12.0 - web framework for all `/api` routes
- `github.com/jackc/pgx/v5` v5.13.0 - Postgres access; also registered as `database/sql` driver `pgx` for goose
- `github.com/pressly/goose/v3` v3.30.1 - migrations at startup
- `github.com/google/uuid` v1.6.0 - UUID generation (used for stored file names)
- `github.com/joho/godotenv` v1.5.1 - loads `.env` from `backend/` or repo root (`backend/internal/config/config.go`)

**Critical (frontend, direct):**
- `pdfjs-dist` 5.4.296 - PDF rendering; worker is loaded via `import.meta.url` (`frontend/src/PdfViewer.jsx`)
- `react` / `react-dom` ^18.3.1

**Infrastructure (backend, indirect, notable):**
- `github.com/bytedance/sonic` v1.15.0, `github.com/goccy/go-json` v0.10.5 - JSON codecs used by Gin
- `github.com/go-playground/validator/v10` v10.30.1 - request binding validation (via Gin)
- `go.mongodb.org/mongo-driver/v2` v2.5.0 - listed as indirect; no direct use found in `backend/internal` (transitive, likely from goose)
- `github.com/quic-go/quic-go` v0.59.0 - transitive (via Gin/net stack)

## AI Client

- No vendor SDK. Plain `net/http` client calling an OpenAI-compatible `POST {base}/chat/completions` (`backend/internal/ai/nim.go`).
- Default base URL `https://integrate.api.nvidia.com/v1`, model `meta/llama-3.3-70b-instruct`, `max_tokens` 2048, non-streaming, single attempt, 8 MiB response cap.
- Disabled (`nil` client) when `AI_API_KEY` is empty.

## Configuration

**Environment:**
- Loaded in `backend/internal/config/config.go` (`config.Load`). Real environment variables take precedence over `.env` values.
- Template: `.env.example` at repo root. Live `.env` exists at repo root; its contents are not recorded here.
- Backend variables:
  - `DATABASE_URL` - required, Postgres connection string
  - `PORT` - default `8081`
  - `UPLOAD_DIR` - default `./uploads`
  - `MAX_UPLOAD_MB` - default `50`, must be a positive integer
  - `AI_API_KEY` - optional; empty disables chat
  - `AI_MODEL` - default `meta/llama-3.3-70b-instruct`
  - `AI_BASE_URL` - default `https://integrate.api.nvidia.com/v1`
  - `GIN_MODE` - optional (commented in `.env.example`)
- Compose variables: `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`
- Frontend: no `import.meta.env` usage detected; API base is the relative path `/api`.

**Build:**
- `frontend/vite.config.js` - Vite + React plugin, dev proxy
- `frontend/package.json` - scripts and dependencies
- `backend/go.mod`, `backend/go.sum`
- `docker-compose.yml` - PostgreSQL service only (port bound to `127.0.0.1:5432`, named volume `pgdata`)

## Platform Requirements

**Development:**
- Go toolchain able to build `go 1.27` module
- Node.js with npm (for Vite 5 and React 18)
- Docker Desktop (or any PostgreSQL 17-compatible server) for the database
- Run flow documented in `README.md`: `docker compose up -d db`, `cd backend && go run .`, `cd frontend && npm run dev`

**Production:**
- No deployment configuration detected (no Dockerfile for backend or frontend, no CI config).
- The backend serves only `/api`; the frontend is built to `frontend/dist/` as static files, with no serving config for production detected.
- Persistent storage: PostgreSQL volume plus local filesystem directory `backend/uploads/` (gitignored).

---

*Stack analysis: 2026-11-29*
