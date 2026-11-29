---
last_mapped_commit: 227d5c9072b0e970be04827a81b0d3ba78d73d20
last_mapped_at: 2026-11-29
---
# Coding Conventions

**Analysis Date:** 2026-11-29

## Naming Patterns

**Files:**
- Go: lowercase single-word files by domain: `backend/internal/api/chat.go`, `backend/internal/store/subjects.go`, `backend/internal/ai/nim.go`. Tests are `*_test.go` next to the code.
- React components: PascalCase `.jsx`: `frontend/src/PdfViewer.jsx`, `frontend/src/menu/RowMenu.jsx`, `frontend/src/chat/Chat.jsx`.
- Non-component JS modules: camelCase `.js`: `frontend/src/api.js`, `frontend/src/pdfSelection.js`, `frontend/src/usePersistedState.js`.
- Hooks: `use` prefix, one default export per file: `frontend/src/useSubjects.js`, `frontend/src/useHighlights.js`, `frontend/src/chat/useChat.js`.
- Migrations: numbered `backend/migrations/00001_init.sql`, `backend/migrations/00002_highlights.sql`.

**Functions (Go):**
- Exported API of a package uses PascalCase (`store.ListSubjects`, `ai.NewNIM`). Package-private HTTP handlers are lowercase methods on `*Handler`: `func (h *Handler) chat(c *gin.Context)` in `backend/internal/api/chat.go`.
- Constructors are `New<Type>`: `store.New`, `ai.NewNIM`, `NewRouter` in `backend/internal/api/api.go`.

**Functions (JS):**
- camelCase. Event handlers prefixed `on` inside components (`onDown`, `onKey` in `frontend/src/menu/RowMenu.jsx`).
- API wrappers are arrow-function constants in `frontend/src/api.js`: `export const getSubjects = (signal) => request(...)`.
- Components are `export default function Name()` (not arrow functions): `frontend/src/App.jsx`, `frontend/src/menu/RowMenu.jsx`.

**Variables:**
- Go: short receiver names (`h`, `s`, `n`, `f`), camelCase locals, struct fields exported only when used across packages.
- JS: camelCase; constants in UPPER_SNAKE_CASE for module-level exports: `MAX_CONTEXTS` (`frontend/src/chat/useChat.js`), `HIGHLIGHT_COLORS` (`frontend/src/highlightColors.js`).

**Types:**
- Go structs use `json:"camelCase"` tags on API-facing types: `store.Subject` in `backend/internal/store/subjects.go`, `chatMessage` in `backend/internal/api/chat.go`.
- Request bodies are separate unexported types with `binding:` tags: `createSubjectRequest`, `updateSubjectRequest` in `backend/internal/api/subjects.go`.
- Optional fields are pointers (`*string`, `*int`); a nil pointer means "do not change" in patch types (`store.SubjectPatch`).
- No TypeScript. Frontend is plain JavaScript (`"type": "module"` in `frontend/package.json`).

**Language of identifiers and text:**
- Code identifiers are English. User-facing strings and most Go/JS comments are Ukrainian: error messages (`"назва не може бути порожньою"`), the system prompt in `backend/internal/api/chat.go`, and comments in `frontend/src/useSubjects.js`. Keep new user-facing text in Ukrainian and comments in Ukrainian to match.

## Code Style

**Formatting:**
- Go: standard `gofmt` formatting (tabs, grouped imports). No `.golangci` or other lint config is present.
- Frontend: 2-space indentation, single quotes, no semicolons, trailing commas in multi-line literals, as seen in `frontend/src/App.jsx` and `frontend/src/useSubjects.js`. Prettier-style but no `.prettierrc` is committed.
- Go code and JS code use no formatter config files in the repo; match the existing style exactly.

**Linting:**
- No ESLint, Biome, or golangci-lint configuration is committed. `frontend/package.json` only defines `dev`, `build`, `preview` scripts.
- `go vet` is the only static check implied by the toolchain; use `go vet ./...` in `backend/`.

## Import Organization

**Go order** (see `backend/internal/api/chat.go`):
1. Standard library
2. Third-party (`github.com/gin-gonic/gin`)
3. Internal module (`learnin-space/internal/ai`), separated by blank lines

**JS order** (see `frontend/src/PdfViewer.jsx`):
1. React and react-dom named imports
2. Third-party (`pdfjs-dist`)
3. Local relative imports, roughly alphabetical by path (`./highlightColors.js`, `./pdfSelection.js`, `./SelectionToolbar.jsx`, `./useHighlights.js`)

**Path Aliases:**
- None. Use relative paths. Local imports include explicit extensions (`'./api.js'`, `'./chat/Chat.jsx'`), which is required for Vite ESM resolution.

## Error Handling

**Go backend:**
- All HTTP error responses go through `fail(c, status, msg)` in `backend/internal/api/api.go`, producing `{"error": "..."}`.
- Store errors go through `failStore(c, err)`, which maps `store.ErrNotFound` to 404, `store.ErrConflict` to 409, and everything else to a logged 500 with a generic message. Do not expose raw DB errors to clients.
- Store layer maps Postgres error codes to sentinels via `pgCode(err)` and `pgUniqueViolation` in `backend/internal/store/store.go`; return `ErrConflict`/`ErrNotFound` from store methods rather than pgx errors.
- Validation: parse and validate input before calling the store. Use `c.ShouldBindJSON` with `binding:` tags for shape, then manual checks (trim, empty, rune-length) with a Ukrainian message. Use `idParam(c)` for `:id` path params.
- Model/external errors are logged with `log.Printf` and returned as 502 with the error text (`generate` in `backend/internal/api/chat.go`).
- Best-effort cleanup failures are logged, not returned: `log.Printf("не вдалося видалити %s: %v", ...)` in `backend/internal/api/files.go` and `backend/internal/api/subjects.go`.
- Wrap errors with context via `fmt.Errorf` where the caller benefits; sentinels are checked with `errors.Is`.

**Go example (store → handler pattern):**
```go
sub, err := h.store.CreateSubject(c.Request.Context(), name, req.Color)
if err != nil {
	failStore(c, err)
	return
}
c.JSON(http.StatusCreated, sub)
```

**Frontend:**
- `frontend/src/api.js` `request()` is the single fetch wrapper. It throws `Error` with the server's `error` message, falls back to `'Бекенд недоступний'` for 5xx or non-JSON bodies, and re-throws `AbortError` untouched.
- Components show errors from hook state (`error` in `frontend/src/useSubjects.js`); mutations reject to the caller.
- Swallow storage failures silently in `frontend/src/usePersistedState.js` (try/catch with a comment explaining why).
- Always check `err.name === 'AbortError'` before treating an error as a failure.

## Logging

**Backend:** standard library `log` only (`log.Printf`, `log.Println`, `log.Fatalf` in `backend/main.go`). Log messages are Ukrainian and prefixed by context, e.g. `"ШІ: %v"`, `"health: база недоступна: %v"`.
- Log server-side failures; do not log request bodies or the AI API key. The one commented-out debug print in `backend/internal/ai/nim.go` must stay commented or be removed.
- Do not add `fmt.Print` to production code. The `fmt.Printf` in `backend/internal/api/chat_test.go` is test-only tooling.

**Frontend:** no logging library. Use `console` only for debugging; none is committed in `frontend/src`.

## Comments

**When to comment:**
- Explain *why* and constraints, in Ukrainian: `// Стеля на весь запит до моделі.` (`backend/internal/api/chat.go`), `// Помилка моделі доходить до клієнта як є.` (tests).
- Document package-level behavior above exported or key functions, starting with the function name (Go doc style): `// withContexts додає до питання ...`, `// cleanHistory прибирає ...`.
- Frontend JSDoc-style block comments on hooks and utilities (`frontend/src/usePersistedState.js`, `frontend/src/useSubjects.js`) describing behavior and edge cases.

**JSDoc/TSDoc:**
- Not used as typed docs. Plain `/** ... */` prose blocks only, no `@param` tags.

## Function Design

**Size:** Handlers are short: validate → call store/ai → respond. Longer logic is split into helpers (`withContexts`, `cleanHistory`, `generate` in `backend/internal/api/chat.go`).

**Parameters:**
- Go: `context.Context` is always the first parameter for I/O (`ListSubjects(ctx)`, `Generate(ctx, req)`). Pass `c.Request.Context()` from handlers.
- JS: positional parameters; hooks take a single key/id (`usePersistedState(key, initial)`, `useHighlights(fileId)`).

**Return Values:**
- Go: `(value, error)`; for "found" lookups use `(value, bool)` helpers like `idParam` and `generate`.
- JS: async functions return data or throw; hooks return a state object plus action functions (`useSubjects` returns `{ subjects, error, loading, reload, addSubject, ... }`).

## Module Design

**Exports:**
- Go: one domain per file inside a package. Handlers hang off a single `Handler` struct (`backend/internal/api/api.go`); store methods hang off `*Store` (`backend/internal/store/*.go`).
- Interfaces are defined at the consumer: `ai.Client` (`backend/internal/ai/ai.go`) is implemented by `NIM`; tests inject a fake (`fakeAI` in `backend/internal/api/chat_test.go`). Pass `nil` to disable a feature (`NewRouter(nil, config.Config{}, nil)`).
- JS: one default export per component/hook file; small pure helpers use named exports (`frontend/src/pdfSelection.js`, `frontend/src/highlightColors.js`).

**Barrel Files:**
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

---

*Convention analysis: 2026-11-29*
