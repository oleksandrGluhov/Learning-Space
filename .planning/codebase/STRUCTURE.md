---
last_mapped_commit: 227d5c9072b0e970be04827a81b0d3ba78d73d20
last_mapped_at: 2026-11-29
---
# Codebase Structure

**Analysis Date:** 2026-11-29

## Directory Layout

```
learnin-space/
├── .claude/                 # Claude Code project settings (launch.json)
├── .planning/               # GSD planning artifacts (codebase maps live here)
│   └── codebase/            # Output of codebase mapping
├── backend/                 # Go service (HTTP API, DB, AI client)
│   ├── internal/
│   │   ├── ai/              # Model client interface + NVIDIA NIM implementation
│   │   ├── api/             # Gin router and HTTP handlers (+ tests)
│   │   ├── config/          # Env/.env configuration loading
│   │   ├── db/              # pgx pool open + goose migrations runner
│   │   └── store/           # SQL data access
│   ├── migrations/          # goose SQL migrations (embedded via migrations.go)
│   ├── uploads/             # Runtime PDF storage (UPLOAD_DIR default ./uploads)
│   ├── main.go              # Process entry point
│   ├── go.mod / go.sum
├── frontend/                # React + Vite SPA
│   ├── public/              # Static assets served as-is (sample PDFs)
│   ├── src/
│   │   ├── chat/            # Chat panel component and hook
│   │   ├── menu/            # Subjects/files tree components
│   │   └── *.jsx / *.js     # App root, PDF viewer, selection, hooks, api wrapper
│   ├── dist/                # Vite build output (generated)
│   ├── index.html
│   ├── package.json / package-lock.json
│   └── vite.config.js
├── docker-compose.yml       # PostgreSQL 17 service for local development
├── .env.example             # Template for backend/.env (copy to .env; never commit secrets)
├── CLAUDE.md                # Project rules (backend/ and frontend/)
├── frontend/CLAUDE.md       # Frontend-specific rules
└── README.md
```

## Directory Purposes

**`backend/internal/api/`:**
- Purpose: HTTP layer. One file per resource.
- Contains: `api.go` (router, shared helpers), `subjects.go`, `files.go`, `highlights.go`, `chat.go`, and tests `api_test.go`, `chat_test.go`.
- Key files: `backend/internal/api/api.go` (route table), `backend/internal/api/chat.go` (system prompt and limits).

**`backend/internal/store/`:**
- Purpose: all SQL, one file per table group.
- Contains: `store.go` (pool, error sentinels), `subjects.go`, `files.go`, `highlights.go`.
- Key files: `backend/internal/store/store.go`.

**`backend/internal/ai/`:**
- Purpose: model abstraction.
- Contains: `ai.go` (interface), `nim.go` (implementation), `nim_test.go`.

**`backend/internal/config/`:** single file `config.go`; defines env variables and defaults (`PORT` 8081, `UPLOAD_DIR` ./uploads, `MAX_UPLOAD_MB` 50, `AI_MODEL`, `AI_BASE_URL`).

**`backend/internal/db/`:** single file `db.go`; pool open with 5 s ping, goose migration run.

**`backend/migrations/`:**
- Purpose: versioned schema.
- Contains: `00001_init.sql`, `00002_highlights.sql`, `migrations.go` (embed).
- Generated: No. Committed: Yes.

**`backend/uploads/`:**
- Purpose: runtime PDF storage, one subfolder per subject id.
- Generated: Yes (at runtime). Committed: Should not contain user data; treat as local state (see `.gitignore`).

**`frontend/src/`:** flat set of feature modules plus two subfolders.
- `App.jsx`: layout (three columns: subjects, PDF, chat), selected file, chat contexts.
- `PdfViewer.jsx`, `pdfSelection.js`, `SelectionToolbar.jsx`, `highlightColors.js`, `useHighlights.js`: PDF viewing and highlighting.
- `api.js`: every backend call; the only place that uses `fetch`.
- `useSubjects.js`, `usePersistedState.js`: shared hooks.
- `index.css`: global styles.

**`frontend/src/menu/`:** subject and file tree UI: `SubjectMenu.jsx`, `SubjectItem.jsx`, `FileItem.jsx`, `RowMenu.jsx`, `InlineInput.jsx`, `ConfirmDelete.jsx`.

**`frontend/src/chat/`:** `Chat.jsx` (view) and `useChat.js` (state, history, `MAX_CONTEXTS`).

**`frontend/public/`:** sample PDFs (`pravki.pdf`, `pryvit.pdf`, `pryvit2.pdf`) served statically; not used by the app's API flow.

## Key File Locations

**Entry Points:**
- `backend/main.go`: backend process start.
- `frontend/src/main.jsx`: React mount; `frontend/src/App.jsx`: root component.

**Configuration:**
- `backend/internal/config/config.go`: backend env handling.
- `.env.example`: documented variables.
- `frontend/vite.config.js`: dev server port 5173 and `/api` proxy to 8081.
- `docker-compose.yml`: Postgres container.
- `.claude/launch.json`: local launch configuration for Claude Code.

**Core Logic:**
- `backend/internal/api/api.go`: routes.
- `backend/internal/api/files.go`: upload and file content serving.
- `backend/internal/api/chat.go`: chat prompt construction.
- `backend/internal/store/*.go`: persistence.
- `frontend/src/App.jsx`: top-level state.
- `frontend/src/PdfViewer.jsx`: PDF rendering and selection.

**Testing:**
- `backend/internal/api/api_test.go`, `backend/internal/api/chat_test.go`, `backend/internal/ai/nim_test.go`.
- No frontend test files present.

## Naming Conventions

**Files:**
- Go: lowercase single words, one resource per file: `files.go`, `highlights.go`, `subjects.go`. Tests `*_test.go` next to the code.
- Migrations: `NNNNN_description.sql` (5-digit prefix), e.g. `00002_highlights.sql`.
- React components: PascalCase `.jsx` (`PdfViewer.jsx`, `SubjectMenu.jsx`).
- React hooks and utilities: camelCase `.js` with `use` prefix for hooks (`useChat.js`, `usePersistedState.js`) and `pdfSelection.js`, `api.js`, `highlightColors.js` for non-component modules.

**Directories:**
- Backend: lowercase, single word (`api`, `store`, `ai`).
- Frontend: lowercase feature folders (`chat`, `menu`).

**Identifiers:**
- Go: exported names for cross-package use (`store.Store`, `ai.Client`); handlers are unexported methods on `*Handler`.
- JS: named exports for API functions in `api.js`; default exports for components and hooks.
- Comments and user-facing messages are in Ukrainian; keep that convention.

## Where to Add New Code

**New HTTP endpoint for an existing resource:**
- Handler: add a method on `*Handler` in the matching file under `backend/internal/api/` (e.g. `files.go`), and register the route in `NewRouter` in `backend/internal/api/api.go`.
- Data access: add a method on `*store.Store` in the matching file under `backend/internal/store/`.
- Frontend wrapper: add a function to `frontend/src/api.js`.
- Tests: `backend/internal/api/api_test.go` or `chat_test.go` style.

**New resource (new table):**
- Migration: `backend/migrations/0000N_<name>.sql` (next number after `00002`).
- Store: new file `backend/internal/store/<resource>.go`.
- Handlers: new file `backend/internal/api/<resource>.go`.
- Hook: `frontend/src/use<Resource>.js`; UI in a new folder if it has several components.

**New AI provider:**
- Implementation: `backend/internal/ai/<provider>.go` implementing `ai.Client`.
- Wire-up: selection logic in `backend/main.go` (currently only NIM is constructed) and config keys in `backend/internal/config/config.go`.

**New frontend feature/panel:**
- Components: `frontend/src/<feature>/` if it has multiple files, otherwise `frontend/src/<Feature>.jsx`.
- State: hook next to it in `frontend/src/`; mount in `App.jsx`.
- Network calls: only through `frontend/src/api.js`.

**Utilities:**
- Backend shared helpers: `backend/internal/api/api.go` for HTTP helpers; new package under `backend/internal/` for other shared code.
- Frontend shared helpers: `frontend/src/` top-level modules (no `utils/` folder exists).

## Special Directories

**`.planning/`:**
- Purpose: GSD planning and codebase documentation.
- Generated: Yes (by GSD commands).
- Committed: Yes (orchestrator handles commits).

**`backend/uploads/`:**
- Purpose: stored user PDFs.
- Generated: Yes (runtime).
- Committed: No; contains user data.

**`frontend/dist/` and `frontend/node_modules/`, root `node_modules/`:**
- Purpose: build output and dependencies.
- Generated: Yes.
- Committed: No.

**`.env` (root and backend):**
- Purpose: secrets and connection strings, loaded by `backend/internal/config/config.go`.
- Generated: No (copied from `.env.example`).
- Committed: No. Contents intentionally not documented here.

---

*Structure analysis: 2026-11-29*
