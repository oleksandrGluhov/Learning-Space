---
last_mapped_commit: 227d5c9072b0e970be04827a81b0d3ba78d73d20
last_mapped_at: 2026-11-29
---
<!-- refreshed: 2026-11-29 -->
# Architecture

**Analysis Date:** 2026-11-29

## System Overview

```text
┌──────────────────────────────────────────────────────────────────┐
│                 React SPA (Vite dev server :5173)                 │
│  `frontend/src/App.jsx`                                           │
├──────────────────┬───────────────────────┬───────────────────────┤
│ Subjects menu    │  PDF viewer           │  Chat panel           │
│ `menu/*`,        │  `PdfViewer.jsx`,     │  `chat/Chat.jsx`,     │
│ `useSubjects.js` │  `useHighlights.js`   │  `chat/useChat.js`    │
└────────┬─────────┴──────────┬────────────┴──────────┬────────────┘
         │  fetch /api/*      │                       │
         ▼ (Vite proxy)       ▼                       ▼
┌──────────────────────────────────────────────────────────────────┐
│             Go HTTP API (Gin, :8081)                              │
│  `backend/main.go` → `backend/internal/api/api.go` (NewRouter)    │
│  handlers: `subjects.go`, `files.go`, `highlights.go`, `chat.go`  │
└────────┬───────────────────────────────┬─────────────────────────┘
         │ SQL (pgx pool)                │ Generate(ctx, ai.Request)
         ▼                               ▼
┌─────────────────────────────┐  ┌──────────────────────────────────┐
│ Store `backend/internal/store`│  │ AI client `backend/internal/ai`   │
│ subjects/files/highlights    │  │ `nim.go` (NVIDIA NIM, OpenAI-compat)│
└────────┬────────────────────┘  └──────────────────────────────────┘
         ▼
┌─────────────────────────────┐  ┌──────────────────────────────────┐
│ PostgreSQL 17                │  │ Local disk: `backend/uploads/`    │
│ schema: `backend/migrations` │  │ `<subject_id>/<stored_name>` PDFs │
└─────────────────────────────┘  └──────────────────────────────────┘
```

## Pattern Overview

**Overall:** Two-tier client/server monolith. A single Go service exposes a JSON/REST API; a React SPA is the only client. Backend is organised in layers (handler → store / ai client) with interfaces only at the AI boundary.

**Key Characteristics:**
- One Go binary (`backend/main.go`) owns HTTP, DB access, file storage and AI calls. No separate worker or queue process.
- Frontend talks to backend only through `/api/*`; Vite dev server proxies to `http://localhost:8081` (`frontend/vite.config.js`), so no CORS configuration is needed.
- Persistence is split: metadata in PostgreSQL (`files.stored_name` points into disk), binary PDFs on the local filesystem under `UPLOAD_DIR`.
- Chat is request/response (no streaming). Conversation history is kept entirely in the browser (`localStorage`) and sent with every request; the server is stateless with respect to chat.
- Client state is local to hooks: no global store library (no Redux/Zustand). Shared state is lifted into `App.jsx`.

## Layers

**HTTP / Handler layer (Go):**
- Purpose: parse and validate requests, map errors to the uniform `{"error": "..."}` shape, call store or AI client.
- Location: `backend/internal/api/`
- Contains: `api.go` (router, `Handler` struct, `fail`/`failStore`/`idParam` helpers), `subjects.go`, `files.go`, `highlights.go`, `chat.go`.
- Depends on: `backend/internal/store`, `backend/internal/ai`, `backend/internal/config`, Gin.
- Used by: `backend/main.go` through `api.NewRouter`.

**Store layer (Go, data access):**
- Purpose: all SQL. Methods on `*store.Store`; no SQL outside this package.
- Location: `backend/internal/store/`
- Contains: `store.go` (pool wrapper, error sentinels `ErrNotFound`/`ErrConflict`, `pgCode` helper), `subjects.go`, `files.go`, `highlights.go`.
- Depends on: `github.com/jackc/pgx/v5` (`pgxpool`, `pgconn`).
- Used by: handlers only.

**AI abstraction (Go):**
- Purpose: model-agnostic chat completion.
- Location: `backend/internal/ai/`
- Contains: `ai.go` defines the `Client` interface (`Generate(ctx, Request) (string, error)`) and the `Request`/`Message` types; `nim.go` is the only implementation (NVIDIA NIM / OpenAI-compatible HTTP).
- Depends on: stdlib only.
- Used by: `backend/internal/api/chat.go`. When `AI_API_KEY` is empty, `main.go` passes a nil `ai.Client` and chat endpoint returns 503.

**Config and DB bootstrap (Go):**
- `backend/internal/config/config.go`: reads env (and `.env` / `../.env` via godotenv). Env vars win over `.env`.
- `backend/internal/db/db.go`: `Open` creates the pgx pool and pings it; `Migrate` runs goose migrations from the embedded `backend/migrations` package.

**Presentation layer (React):**
- Purpose: subject/file tree, PDF rendering with text selection and highlights, chat UI.
- Location: `frontend/src/`
- Contains: `App.jsx` (root layout, selected file, chat contexts), feature folders `menu/`, `chat/`, and top-level feature modules (`PdfViewer.jsx`, `SelectionToolbar.jsx`, `pdfSelection.js`).
- Depends on: `frontend/src/api.js` (only fetch wrapper), hooks.
- Used by: `frontend/src/main.jsx` mounts `App`.

**Client data hooks (React):**
- `useSubjects.js`: owns subjects+files list; every mutation reloads the full list (no optimistic updates); aborts in-flight loads.
- `useHighlights.js`: per-file highlights.
- `chat/useChat.js`: message list (persisted, capped at 100), pending/error state, abort on unmount, builds history (only user turns that received an answer).
- `usePersistedState.js`: `useState` mirrored to `localStorage`. Used for `learnin.selectedFileId` and `learnin.chat`.

## Data Flow

### Primary Request Path: open a PDF

1. User clicks a file in `frontend/src/menu/FileItem.jsx`, which calls `setSelectedFileId` in `frontend/src/App.jsx`.
2. `App.jsx` derives `selectedFile` from the list in `useSubjects` and renders `PdfViewer` with `fileUrl(id)` (`frontend/src/api.js`).
3. Browser requests `GET /api/files/:id/content` → `backend/internal/api/files.go` (`fileContent`) → `store` looks up the record → file is streamed from `UploadDir/<subject_id>/<stored_name>`.
4. Highlights are loaded with `GET /api/files/:id/highlights` (`backend/internal/api/highlights.go`) via `useHighlights.js`.

### Secondary Flow: upload a PDF

1. `menu/SubjectMenu.jsx` / `SubjectItem.jsx` sends `FormData` through `uploadFile` in `frontend/src/api.js`.
2. `backend/internal/api/files.go` (`uploadFile`) checks subject exists, enforces `MaxBytesReader` (`MAX_UPLOAD_MB`, default 50 MB + 1 MB slack), checks `%PDF-` magic bytes, writes to disk under `UploadDir/<subject_id>/` with a UUID stored name.
3. `store.CreateFile` inserts the row, position = max+1 within the subject.
4. Frontend reloads the whole subjects list via `useSubjects.reload()`.

### Chat Flow

1. `frontend/src/chat/Chat.jsx` collects the question plus up to `MAX_CONTEXTS` (5) text fragments added with «Додати контекст» in `App.jsx` (`contexts` state).
2. `useChat.ask` builds history with `buildHistory` and calls `askChat` → `POST /api/chat` with `{question, contexts, history}`.
3. `backend/internal/api/chat.go` (`chat`): validates question (≤2000 runes), `cleanHistory` (≤20 items, ≤8000 runes, valid roles), `withContexts` (≤5 fragments, ≤1000 runes each) builds the prompt; the fixed Ukrainian `systemPrompt` is attached.
4. `h.ai.Generate` runs under a 3-minute timeout; the full answer is returned as `{"answer": "..."}`. Model errors are returned as 502 with the model's message.

**State Management:**
- Server: stateless except PostgreSQL rows and files on disk.
- Client: component state in hooks; persistence only through `localStorage` keys `learnin.selectedFileId` and `learnin.chat`.

## Key Abstractions

**`store.Store`:**
- Purpose: single data-access facade over the pgx pool.
- Examples: `backend/internal/store/store.go`, `subjects.go`, `files.go`, `highlights.go`
- Pattern: exported methods (`CreateFile`, `SubjectExists`, `Ping`) plus unexported `list*` helpers; errors normalised to `ErrNotFound`/`ErrConflict` via `pgCode` (SQLSTATE 23505 unique, 23503 foreign key).

**`ai.Client`:**
- Purpose: seam allowing the model provider to be swapped (comment in `ai.go` lists Groq, Ollama, Gemini as candidates).
- Examples: `backend/internal/ai/ai.go` (interface), `backend/internal/ai/nim.go` (implementation)
- Pattern: interface injected into `api.NewRouter`; nil means "feature disabled".

**`api.Handler`:**
- Purpose: holds store, config and AI client for all handlers.
- Examples: `backend/internal/api/api.go`
- Pattern: method handlers (`func (h *Handler) chat(c *gin.Context)`) registered in `NewRouter`.

**`PdfViewer` + `pdfSelection.js`:**
- Purpose: render PDF pages, convert text selection into rectangles expressed as fractions of page size (so highlights are zoom-independent), and send them to `/api/files/:id/highlights`.
- Examples: `frontend/src/PdfViewer.jsx`, `frontend/src/pdfSelection.js`, `frontend/src/SelectionToolbar.jsx`, `frontend/src/highlightColors.js`

## Entry Points

**Backend binary:**
- Location: `backend/main.go`
- Triggers: `go run .` / built binary, typically started from `backend/`.
- Responsibilities: load config, open DB pool, run migrations, create `UploadDir`, build AI client if `AI_API_KEY` set, start HTTP server with graceful shutdown on SIGINT/SIGTERM.

**Frontend:**
- Location: `frontend/index.html` → `frontend/src/main.jsx` → `frontend/src/App.jsx`
- Triggers: Vite dev server (`:5173`) or built `frontend/dist`.

**HTTP API:**
- Location: `backend/internal/api/api.go` (`NewRouter`)
- Routes: `GET /api/health`; `GET|POST /api/subjects`; `PATCH|DELETE /api/subjects/:id`; `POST /api/subjects/:id/files`; `PATCH|DELETE /api/files/:id`; `GET /api/files/:id/content`; `GET|POST /api/files/:id/highlights`; `DELETE /api/highlights/:id`; `POST /api/chat`.

**Database migrations:**
- Location: `backend/migrations/` (`00001_init.sql`, `00002_highlights.sql`, embedded through `migrations.go`), applied at startup by `db.Migrate`.

## Architectural Constraints

- **Threading:** Go HTTP server with goroutine-per-request (Gin/net/http). Frontend is single-threaded browser JS.
- **Global state:** No package-level mutable state in backend; `Handler` and `Store` are constructed once in `main.go`. Frontend uses `localStorage` as a shared, cross-tab store for chat and selection.
- **Circular imports:** None observed. Dependency direction is `main → api → store/ai/config`, `db` used only by `main`.
- **Non-streaming chat:** Responses are returned only after the full model reply; the 3-minute `aiTimeout` in `chat.go` bounds this.
- **Filesystem coupling:** Stored PDFs live at `UploadDir` relative to the process working directory (`./uploads` by default). Moving the backend working directory changes where files are found.
- **Single-user design:** No authentication or user table; all subjects and files are global.

## Anti-Patterns

### Full-list reload after each mutation

**What happens:** `frontend/src/useSubjects.js` re-fetches `GET /api/subjects` after every create/rename/delete/upload.
**Why it's wrong:** Acceptable at the current data size, but cost grows with the number of subjects and files and the whole tree is re-rendered.
**Do this instead:** Keep the current approach for small lists; if it becomes a bottleneck, apply the returned entity to local state (the comment in `useSubjects.js` explicitly says optimistic updates are unnecessary at this scale).

### Chat sends full history from the client

**What happens:** `buildHistory` in `frontend/src/chat/useChat.js` sends up to 100 stored messages' worth of history each time; the server trims to 20 items / 8000 runes in `cleanHistory` (`backend/internal/api/chat.go`).
**Why it's wrong:** Client-side history is the source of truth, so trimming rules live in two places that must agree.
**Do this instead:** When changing limits, update both `MAX_MESSAGES` / history building in `useChat.js` and the `max*` constants in `chat.go`.

### Handler-level SQL-free business rules mixed with HTTP

**What happens:** Upload validation (magic bytes, size, name length) lives in `backend/internal/api/files.go` rather than a service layer.
**Why it's wrong:** Logic cannot be reused outside HTTP and is harder to unit test without Gin.
**Do this instead:** For new non-trivial rules, add a function in `store` or a new `service` package and call it from the handler; keep handlers to parsing and status mapping.

## Error Handling

**Strategy:** Errors are converted at the boundary. Store returns sentinel errors; handlers map them with `failStore` (`backend/internal/api/api.go`). Unknown errors are logged and returned as a generic 500.

**Patterns:**
- Input errors: `fail(c, http.StatusBadRequest, "...")` with Ukrainian messages.
- Model errors: returned as 502 with the provider's message (`chat.go` `generate`).
- Frontend: `api.js` `request()` extracts `error` from JSON, maps 5xx without a message to "Бекенд недоступний", and wraps network failures.

## Cross-Cutting Concerns

**Logging:** Standard `log` package in backend (`log.Printf`), Gin request logging via `gin.Default()`. No structured logging. Frontend uses `console` only implicitly.
**Validation:** Gin `binding` tags for JSON (`renameFileRequest` uses `binding:"required,max=200"`), manual checks in handlers for files and chat limits.
**Authentication:** Not implemented. The API is open; `docker-compose.yml` binds Postgres to `127.0.0.1` only.

---

*Architecture analysis: 2026-11-29*
