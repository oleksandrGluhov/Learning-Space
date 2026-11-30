<!-- GSD:project-start source:PROJECT.md -->

## Project

**Learnin Space**

Навчальний застосунок для однієї людини: предмети з PDF-файлами, перегляд PDF з виділенням тексту та підсвітками, чат зі ШІ, куди можна додавати виділені фрагменти документа як контекст. Поточна ціль — щоб усе це працювало і зі сканованими PDF, які не мають текстового шару.

**Core Value:** Будь-який завантажений PDF, навіть скан, можна читати так само, як звичайний: виділяти текст, підсвічувати і відправляти фрагменти в чат.

### Constraints

- **Движок**: Tesseract, локально — дані документів не покидають машину
- **Мови**: українська + англійська (`ukr+eng`)
- **Сумісність**: наявні підсвітки й координати як частки сторінки мають працювати з розпізнаним шаром без міграції старих даних
- **Тести**: тести бекенду ходять у реальний Postgres (`TEST_DATABASE_URL`); розпізнавання покривається через підміну движка, як `ai.Client`
- **Frontend**: за `frontend/CLAUDE.md` результат не перевіряється самостійно в браузері; користувач дивиться сам

<!-- GSD:project-end -->

<!-- GSD:stack-start source:codebase/STACK.md -->

## Technology Stack

## Languages

- Go - backend API, DB access, migrations, AI client (`backend/main.go`, `backend/internal/**`)
- JavaScript (ES modules, JSX) - frontend SPA (`frontend/src/**/*.jsx`, `frontend/src/**/*.js`)
- SQL - schema migrations, goose format (`backend/migrations/00001_init.sql`, `backend/migrations/00002_highlights.sql`)
- CSS - global styles (`frontend/src/index.css`)
- YAML - local infrastructure (`docker-compose.yml`)

## Runtime

- Go module `learnin-space`, declared `go 1.27` (`backend/go.mod`)
- Node.js (version not pinned; no `.nvmrc` or `engines` field detected)
- PostgreSQL 17 (Docker image `postgres:17-alpine`, `docker-compose.yml`)
- Go modules - `backend/go.mod`, `backend/go.sum`
- npm - `frontend/package.json`
- Lockfile: `frontend/package-lock.json` present; `backend/go.sum` present
- No root-level package manager manifest (root `node_modules/` exists but is not declared in any manifest at the root)

## Frameworks

- Gin `v1.12.0` - HTTP router and middleware (`backend/internal/api/api.go`, `NewRouter`)
- pgx `v5.13.0` (`github.com/jackc/pgx/v5`) - PostgreSQL driver and `pgxpool` connection pool (`backend/internal/db/db.go`)
- goose `v3.30.1` (`github.com/pressly/goose/v3`) - schema migrations, embedded FS, run automatically on startup (`backend/migrations/migrations.go`, `backend/internal/db/db.go`)
- React `^18.3.1` and react-dom `^18.3.1` - UI (`frontend/src/main.jsx`, `frontend/src/App.jsx`)
- pdfjs-dist `5.4.296` - in-browser PDF rendering and text selection (`frontend/src/PdfViewer.jsx`, `frontend/src/pdfSelection.js`)
- Go `testing` standard library - backend tests (`backend/internal/api/api_test.go`, `backend/internal/api/chat_test.go`, `backend/internal/ai/nim_test.go`). Tests require a real PostgreSQL via `TEST_DATABASE_URL`; they are skipped when it is unset.
- No frontend test framework detected (no Jest, Vitest, or test script in `frontend/package.json`).
- Vite `^5.4.11` - dev server and bundler; dev server on port 5173, proxies `/api` to `http://localhost:8081` (`frontend/vite.config.js`)
- `@vitejs/plugin-react` `^4.3.4` - React Fast Refresh and JSX transform (`frontend/vite.config.js`)
- npm scripts: `dev`, `build`, `preview` (`frontend/package.json`)
- Build output: `frontend/dist/` (gitignored)

## Key Dependencies

- `github.com/gin-gonic/gin` v1.12.0 - web framework for all `/api` routes
- `github.com/jackc/pgx/v5` v5.13.0 - Postgres access; also registered as `database/sql` driver `pgx` for goose
- `github.com/pressly/goose/v3` v3.30.1 - migrations at startup
- `github.com/google/uuid` v1.6.0 - UUID generation (used for stored file names)
- `github.com/joho/godotenv` v1.5.1 - loads `.env` from `backend/` or repo root (`backend/internal/config/config.go`)
- `pdfjs-dist` 5.4.296 - PDF rendering; worker is loaded via `import.meta.url` (`frontend/src/PdfViewer.jsx`)
- `react` / `react-dom` ^18.3.1
- `github.com/bytedance/sonic` v1.15.0, `github.com/goccy/go-json` v0.10.5 - JSON codecs used by Gin
- `github.com/go-playground/validator/v10` v10.30.1 - request binding validation (via Gin)
- `go.mongodb.org/mongo-driver/v2` v2.5.0 - listed as indirect; no direct use found in `backend/internal` (transitive, likely from goose)
- `github.com/quic-go/quic-go` v0.59.0 - transitive (via Gin/net stack)

## AI Client

- No vendor SDK. Plain `net/http` client calling an OpenAI-compatible `POST {base}/chat/completions` (`backend/internal/ai/nim.go`).
- Default base URL `https://integrate.api.nvidia.com/v1`, model `meta/llama-3.3-70b-instruct`, `max_tokens` 2048, non-streaming, single attempt, 8 MiB response cap.
- Disabled (`nil` client) when `AI_API_KEY` is empty.

## Configuration

- Loaded in `backend/internal/config/config.go` (`config.Load`). Real environment variables take precedence over `.env` values.
- Template: `.env.example` at repo root. Live `.env` exists at repo root; its contents are not recorded here.
- Backend variables:
- Compose variables: `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`
- Frontend: no `import.meta.env` usage detected; API base is the relative path `/api`.
- `frontend/vite.config.js` - Vite + React plugin, dev proxy
- `frontend/package.json` - scripts and dependencies
- `backend/go.mod`, `backend/go.sum`
- `docker-compose.yml` - PostgreSQL service only (port bound to `127.0.0.1:5432`, named volume `pgdata`)

## Platform Requirements

- Go toolchain able to build `go 1.27` module
- Node.js with npm (for Vite 5 and React 18)
- Docker Desktop (or any PostgreSQL 17-compatible server) for the database
- Run flow documented in `README.md`: `docker compose up -d db`, `cd backend && go run .`, `cd frontend && npm run dev`
- No deployment configuration detected (no Dockerfile for backend or frontend, no CI config).
- The backend serves only `/api`; the frontend is built to `frontend/dist/` as static files, with no serving config for production detected.
- Persistent storage: PostgreSQL volume plus local filesystem directory `backend/uploads/` (gitignored).

<!-- GSD:stack-end -->

<!-- GSD:conventions-start source:CONVENTIONS.md -->

## Conventions

## Naming Patterns

- Go: lowercase single-word files by domain: `backend/internal/api/chat.go`, `backend/internal/store/subjects.go`, `backend/internal/ai/nim.go`. Tests are `*_test.go` next to the code.
- React components: PascalCase `.jsx`: `frontend/src/PdfViewer.jsx`, `frontend/src/menu/RowMenu.jsx`, `frontend/src/chat/Chat.jsx`.
- Non-component JS modules: camelCase `.js`: `frontend/src/api.js`, `frontend/src/pdfSelection.js`, `frontend/src/usePersistedState.js`.
- Hooks: `use` prefix, one default export per file: `frontend/src/useSubjects.js`, `frontend/src/useHighlights.js`, `frontend/src/chat/useChat.js`.
- Migrations: numbered `backend/migrations/00001_init.sql`, `backend/migrations/00002_highlights.sql`.
- Exported API of a package uses PascalCase (`store.ListSubjects`, `ai.NewNIM`). Package-private HTTP handlers are lowercase methods on `*Handler`: `func (h *Handler) chat(c *gin.Context)` in `backend/internal/api/chat.go`.
- Constructors are `New<Type>`: `store.New`, `ai.NewNIM`, `NewRouter` in `backend/internal/api/api.go`.
- camelCase. Event handlers prefixed `on` inside components (`onDown`, `onKey` in `frontend/src/menu/RowMenu.jsx`).
- API wrappers are arrow-function constants in `frontend/src/api.js`: `export const getSubjects = (signal) => request(...)`.
- Components are `export default function Name()` (not arrow functions): `frontend/src/App.jsx`, `frontend/src/menu/RowMenu.jsx`.
- Go: short receiver names (`h`, `s`, `n`, `f`), camelCase locals, struct fields exported only when used across packages.
- JS: camelCase; constants in UPPER_SNAKE_CASE for module-level exports: `MAX_CONTEXTS` (`frontend/src/chat/useChat.js`), `HIGHLIGHT_COLORS` (`frontend/src/highlightColors.js`).
- Go structs use `json:"camelCase"` tags on API-facing types: `store.Subject` in `backend/internal/store/subjects.go`, `chatMessage` in `backend/internal/api/chat.go`.
- Request bodies are separate unexported types with `binding:` tags: `createSubjectRequest`, `updateSubjectRequest` in `backend/internal/api/subjects.go`.
- Optional fields are pointers (`*string`, `*int`); a nil pointer means "do not change" in patch types (`store.SubjectPatch`).
- No TypeScript. Frontend is plain JavaScript (`"type": "module"` in `frontend/package.json`).
- Code identifiers are English. User-facing strings and most Go/JS comments are Ukrainian: error messages (`"назва не може бути порожньою"`), the system prompt in `backend/internal/api/chat.go`, and comments in `frontend/src/useSubjects.js`. Keep new user-facing text in Ukrainian and comments in Ukrainian to match.

## Code Style

- Go: standard `gofmt` formatting (tabs, grouped imports). No `.golangci` or other lint config is present.
- Frontend: 2-space indentation, single quotes, no semicolons, trailing commas in multi-line literals, as seen in `frontend/src/App.jsx` and `frontend/src/useSubjects.js`. Prettier-style but no `.prettierrc` is committed.
- Go code and JS code use no formatter config files in the repo; match the existing style exactly.
- No ESLint, Biome, or golangci-lint configuration is committed. `frontend/package.json` only defines `dev`, `build`, `preview` scripts.
- `go vet` is the only static check implied by the toolchain; use `go vet ./...` in `backend/`.

## Import Organization

- None. Use relative paths. Local imports include explicit extensions (`'./api.js'`, `'./chat/Chat.jsx'`), which is required for Vite ESM resolution.

## Error Handling

- All HTTP error responses go through `fail(c, status, msg)` in `backend/internal/api/api.go`, producing `{"error": "..."}`.
- Store errors go through `failStore(c, err)`, which maps `store.ErrNotFound` to 404, `store.ErrConflict` to 409, and everything else to a logged 500 with a generic message. Do not expose raw DB errors to clients.
- Store layer maps Postgres error codes to sentinels via `pgCode(err)` and `pgUniqueViolation` in `backend/internal/store/store.go`; return `ErrConflict`/`ErrNotFound` from store methods rather than pgx errors.
- Validation: parse and validate input before calling the store. Use `c.ShouldBindJSON` with `binding:` tags for shape, then manual checks (trim, empty, rune-length) with a Ukrainian message. Use `idParam(c)` for `:id` path params.
- Model/external errors are logged with `log.Printf` and returned as 502 with the error text (`generate` in `backend/internal/api/chat.go`).
- Best-effort cleanup failures are logged, not returned: `log.Printf("не вдалося видалити %s: %v", ...)` in `backend/internal/api/files.go` and `backend/internal/api/subjects.go`.
- Wrap errors with context via `fmt.Errorf` where the caller benefits; sentinels are checked with `errors.Is`.
- `frontend/src/api.js` `request()` is the single fetch wrapper. It throws `Error` with the server's `error` message, falls back to `'Бекенд недоступний'` for 5xx or non-JSON bodies, and re-throws `AbortError` untouched.
- Components show errors from hook state (`error` in `frontend/src/useSubjects.js`); mutations reject to the caller.
- Swallow storage failures silently in `frontend/src/usePersistedState.js` (try/catch with a comment explaining why).
- Always check `err.name === 'AbortError'` before treating an error as a failure.

## Logging

- Log server-side failures; do not log request bodies or the AI API key. The one commented-out debug print in `backend/internal/ai/nim.go` must stay commented or be removed.
- Do not add `fmt.Print` to production code. The `fmt.Printf` in `backend/internal/api/chat_test.go` is test-only tooling.

## Comments

- Explain *why* and constraints, in Ukrainian: `// Стеля на весь запит до моделі.` (`backend/internal/api/chat.go`), `// Помилка моделі доходить до клієнта як є.` (tests).
- Document package-level behavior above exported or key functions, starting with the function name (Go doc style): `// withContexts додає до питання ...`, `// cleanHistory прибирає ...`.
- Frontend JSDoc-style block comments on hooks and utilities (`frontend/src/usePersistedState.js`, `frontend/src/useSubjects.js`) describing behavior and edge cases.
- Not used as typed docs. Plain `/** ... */` prose blocks only, no `@param` tags.

## Function Design

- Go: `context.Context` is always the first parameter for I/O (`ListSubjects(ctx)`, `Generate(ctx, req)`). Pass `c.Request.Context()` from handlers.
- JS: positional parameters; hooks take a single key/id (`usePersistedState(key, initial)`, `useHighlights(fileId)`).
- Go: `(value, error)`; for "found" lookups use `(value, bool)` helpers like `idParam` and `generate`.
- JS: async functions return data or throw; hooks return a state object plus action functions (`useSubjects` returns `{ subjects, error, loading, reload, addSubject, ... }`).

## Module Design

- Go: one domain per file inside a package. Handlers hang off a single `Handler` struct (`backend/internal/api/api.go`); store methods hang off `*Store` (`backend/internal/store/*.go`).
- Interfaces are defined at the consumer: `ai.Client` (`backend/internal/ai/ai.go`) is implemented by `NIM`; tests inject a fake (`fakeAI` in `backend/internal/api/chat_test.go`). Pass `nil` to disable a feature (`NewRouter(nil, config.Config{}, nil)`).
- JS: one default export per component/hook file; small pure helpers use named exports (`frontend/src/pdfSelection.js`, `frontend/src/highlightColors.js`).
- None. Import modules directly by path.

## Frontend Conventions

- Styling: one global stylesheet `frontend/src/index.css` with BEM-like class names (`row-menu__btn`, `row-menu__list`, `column--left`, `layout`). Add new styles there using the same block__element and block--modifier pattern.
- Accessibility attributes are set on interactive controls: `aria-label`, `aria-haspopup`, `aria-expanded`, `role="menu"` (`frontend/src/menu/RowMenu.jsx`).
- State: React hooks only; no global store library. Persist UI state with `usePersistedState` using `learnin.`-prefixed keys (e.g. `'learnin.selectedFileId'` in `frontend/src/App.jsx`).
- Server calls go through `frontend/src/api.js` only; components must not call `fetch` directly (exception: the health check in `frontend/src/App.jsx`). Prefer adding a wrapper to `api.js`.
- Mutations in hooks reload data after the change instead of optimistic updates (`mutate` in `frontend/src/useSubjects.js`).
- Use `useMemo`/`useCallback`/`memo` where the PDF viewer or lists are performance-sensitive (`frontend/src/PdfViewer.jsx`); do not add them speculatively elsewhere.

## Backend Conventions Summary

- HTTP routes are registered in one place: `NewRouter` in `backend/internal/api/api.go`, under the `/api` group. Add new routes there.
- Responses use `c.JSON` with `gin.H` for ad hoc bodies and typed structs for resources. Return empty slices, not `nil`, for list endpoints (`if subjects == nil { subjects = []store.Subject{} }`).
- HTTP status codes: 201 on create, 204 on delete with no body (`api.go` frontend side treats 204 as `null`), 400 for validation, 404/409 via `failStore`, 502 for upstream AI errors, 503 when AI is not configured.
- Configuration comes from environment variables loaded in `backend/internal/config/config.go`; never read `.env` values into code or docs.

<!-- GSD:conventions-end -->

<!-- GSD:architecture-start source:ARCHITECTURE.md -->

## Architecture

## System Overview

```text

```

## Pattern Overview

- One Go binary (`backend/main.go`) owns HTTP, DB access, file storage and AI calls. No separate worker or queue process.
- Frontend talks to backend only through `/api/*`; Vite dev server proxies to `http://localhost:8081` (`frontend/vite.config.js`), so no CORS configuration is needed.
- Persistence is split: metadata in PostgreSQL (`files.stored_name` points into disk), binary PDFs on the local filesystem under `UPLOAD_DIR`.
- Chat is request/response (no streaming). Conversation history is kept entirely in the browser (`localStorage`) and sent with every request; the server is stateless with respect to chat.
- Client state is local to hooks: no global store library (no Redux/Zustand). Shared state is lifted into `App.jsx`.

## Layers

- Purpose: parse and validate requests, map errors to the uniform `{"error": "..."}` shape, call store or AI client.
- Location: `backend/internal/api/`
- Contains: `api.go` (router, `Handler` struct, `fail`/`failStore`/`idParam` helpers), `subjects.go`, `files.go`, `highlights.go`, `chat.go`.
- Depends on: `backend/internal/store`, `backend/internal/ai`, `backend/internal/config`, Gin.
- Used by: `backend/main.go` through `api.NewRouter`.
- Purpose: all SQL. Methods on `*store.Store`; no SQL outside this package.
- Location: `backend/internal/store/`
- Contains: `store.go` (pool wrapper, error sentinels `ErrNotFound`/`ErrConflict`, `pgCode` helper), `subjects.go`, `files.go`, `highlights.go`.
- Depends on: `github.com/jackc/pgx/v5` (`pgxpool`, `pgconn`).
- Used by: handlers only.
- Purpose: model-agnostic chat completion.
- Location: `backend/internal/ai/`
- Contains: `ai.go` defines the `Client` interface (`Generate(ctx, Request) (string, error)`) and the `Request`/`Message` types; `nim.go` is the only implementation (NVIDIA NIM / OpenAI-compatible HTTP).
- Depends on: stdlib only.
- Used by: `backend/internal/api/chat.go`. When `AI_API_KEY` is empty, `main.go` passes a nil `ai.Client` and chat endpoint returns 503.
- `backend/internal/config/config.go`: reads env (and `.env` / `../.env` via godotenv). Env vars win over `.env`.
- `backend/internal/db/db.go`: `Open` creates the pgx pool and pings it; `Migrate` runs goose migrations from the embedded `backend/migrations` package.
- Purpose: subject/file tree, PDF rendering with text selection and highlights, chat UI.
- Location: `frontend/src/`
- Contains: `App.jsx` (root layout, selected file, chat contexts), feature folders `menu/`, `chat/`, and top-level feature modules (`PdfViewer.jsx`, `SelectionToolbar.jsx`, `pdfSelection.js`).
- Depends on: `frontend/src/api.js` (only fetch wrapper), hooks.
- Used by: `frontend/src/main.jsx` mounts `App`.
- `useSubjects.js`: owns subjects+files list; every mutation reloads the full list (no optimistic updates); aborts in-flight loads.
- `useHighlights.js`: per-file highlights.
- `chat/useChat.js`: message list (persisted, capped at 100), pending/error state, abort on unmount, builds history (only user turns that received an answer).
- `usePersistedState.js`: `useState` mirrored to `localStorage`. Used for `learnin.selectedFileId` and `learnin.chat`.

## Data Flow

### Primary Request Path: open a PDF

### Secondary Flow: upload a PDF

### Chat Flow

- Server: stateless except PostgreSQL rows and files on disk.
- Client: component state in hooks; persistence only through `localStorage` keys `learnin.selectedFileId` and `learnin.chat`.

## Key Abstractions

- Purpose: single data-access facade over the pgx pool.
- Examples: `backend/internal/store/store.go`, `subjects.go`, `files.go`, `highlights.go`
- Pattern: exported methods (`CreateFile`, `SubjectExists`, `Ping`) plus unexported `list*` helpers; errors normalised to `ErrNotFound`/`ErrConflict` via `pgCode` (SQLSTATE 23505 unique, 23503 foreign key).
- Purpose: seam allowing the model provider to be swapped (comment in `ai.go` lists Groq, Ollama, Gemini as candidates).
- Examples: `backend/internal/ai/ai.go` (interface), `backend/internal/ai/nim.go` (implementation)
- Pattern: interface injected into `api.NewRouter`; nil means "feature disabled".
- Purpose: holds store, config and AI client for all handlers.
- Examples: `backend/internal/api/api.go`
- Pattern: method handlers (`func (h *Handler) chat(c *gin.Context)`) registered in `NewRouter`.
- Purpose: render PDF pages, convert text selection into rectangles expressed as fractions of page size (so highlights are zoom-independent), and send them to `/api/files/:id/highlights`.
- Examples: `frontend/src/PdfViewer.jsx`, `frontend/src/pdfSelection.js`, `frontend/src/SelectionToolbar.jsx`, `frontend/src/highlightColors.js`

## Entry Points

- Location: `backend/main.go`
- Triggers: `go run .` / built binary, typically started from `backend/`.
- Responsibilities: load config, open DB pool, run migrations, create `UploadDir`, build AI client if `AI_API_KEY` set, start HTTP server with graceful shutdown on SIGINT/SIGTERM.
- Location: `frontend/index.html` → `frontend/src/main.jsx` → `frontend/src/App.jsx`
- Triggers: Vite dev server (`:5173`) or built `frontend/dist`.
- Location: `backend/internal/api/api.go` (`NewRouter`)
- Routes: `GET /api/health`; `GET|POST /api/subjects`; `PATCH|DELETE /api/subjects/:id`; `POST /api/subjects/:id/files`; `PATCH|DELETE /api/files/:id`; `GET /api/files/:id/content`; `GET|POST /api/files/:id/highlights`; `DELETE /api/highlights/:id`; `POST /api/chat`.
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

### Chat sends full history from the client

### Handler-level SQL-free business rules mixed with HTTP

## Error Handling

- Input errors: `fail(c, http.StatusBadRequest, "...")` with Ukrainian messages.
- Model errors: returned as 502 with the provider's message (`chat.go` `generate`).
- Frontend: `api.js` `request()` extracts `error` from JSON, maps 5xx without a message to "Бекенд недоступний", and wraps network failures.

## Cross-Cutting Concerns

<!-- GSD:architecture-end -->

<!-- GSD:skills-start source:skills/ -->

## Project Skills

No project skills found. Add skills to any of: `.claude/skills/`, `.agents/skills/`, `.cursor/skills/`, `.github/skills/`, or `.codex/skills/` with a `SKILL.md` index file.
<!-- GSD:skills-end -->

<!-- GSD:workflow-start source:GSD defaults -->

## GSD Workflow Enforcement

Before using Edit, Write, or other file-changing tools, start work through a GSD command so planning artifacts and execution context stay in sync.

Use these entry points:
- `/gsd-fast` for a trivial task inline, with no subagents and no PLAN.md
- `/gsd-quick` for small fixes, doc updates, and ad-hoc tasks
- `/gsd-debug` for investigation and bug fixing
- `/gsd-execute-phase` for planned phase work

Do not make direct repo edits outside a GSD workflow unless the user explicitly asks to bypass it.
<!-- GSD:workflow-end -->

<!-- GSD:profile-start -->

## Developer Profile

> Profile not yet configured. Run `/gsd-profile-user` to generate your developer profile.
> This section is managed by `generate-claude-profile` -- do not edit manually.
<!-- GSD:profile-end -->
