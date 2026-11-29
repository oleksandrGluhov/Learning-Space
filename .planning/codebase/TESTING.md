---
last_mapped_commit: 227d5c9072b0e970be04827a81b0d3ba78d73d20
last_mapped_at: 2026-11-29
---
# Testing Patterns

**Analysis Date:** 2026-11-29

## Test Framework

**Runner:**
- Go `testing` package (standard library), module `learnin-space` with Go 1.27 per `backend/go.mod`.
- Frontend: no test runner is installed. `frontend/package.json` has no `test` script and no Vitest/Jest dependency. Frontend has zero automated tests.
- Config: none (no `*.config` for tests in the repo).

**Assertion Library:**
- None beyond the standard library: `t.Fatal`, `t.Fatalf`, `t.Errorf`, `t.Skip`, `t.Cleanup`, `t.TempDir`, `t.Helper`.

**Run Commands:**
```bash
cd backend && go test ./...                                   # Run all tests (DB tests skip without TEST_DATABASE_URL)
cd backend && go test ./internal/api -run TestChatConversation -v   # Live AI conversation test (needs AI_API_KEY)
cd backend && go test ./internal/ai -v                         # AI client tests only (no network, httptest)
cd backend && go test ./... -cover                             # Coverage summary
cd backend && go test ./... -coverprofile=cover.out && go tool cover -html=cover.out   # Coverage report
```
PowerShell equivalent for the DB tests (from `README.md`):
```powershell
$env:TEST_DATABASE_URL = "postgres://learnin:PASSWORD@localhost:5432/learnin_test?sslmode=disable"
go test ./...
```
Watch mode: not configured.

## Test File Organization

**Location:**
- Co-located with the package under test, same directory, same package name (white-box, not `_test` package):
  - `backend/internal/ai/nim_test.go` (package `ai`)
  - `backend/internal/api/api_test.go`, `backend/internal/api/chat_test.go` (package `api`)
- No tests in `backend/internal/store/`, `backend/internal/config/`, `backend/internal/db/`, or `backend/migrations/`.
- No frontend test files exist (no `*.test.*` or `*.spec.*` under `frontend/`).

**Naming:**
- Files: `<source>_test.go`.
- Functions: `Test<Feature>` or `Test<Feature><Aspect>`: `TestChat`, `TestChatValidation`, `TestChatModelError`, `TestChatNotConfigured`, `TestCleanHistory`, `TestChatContexts`, `TestChatConversation` (`backend/internal/api/chat_test.go`); `TestNIMGenerate`, `TestNIMBaseURLTrailingSlash`, `TestNIMErrorPassedAsIs` (`backend/internal/ai/nim_test.go`); `TestSubjects`, `TestFileLifecycle`, `TestUploadNonUTF8Filename`, `TestHealth` (`backend/internal/api/api_test.go`).

**Structure:**
```
backend/internal/api/
├── api.go
├── api_test.go      # DB-backed endpoint tests (subjects, files, health)
├── chat_test.go     # In-memory chat tests with fake AI client + live conversation test
backend/internal/ai/
├── nim.go
└── nim_test.go      # httptest server, no network
```

## Test Structure

**Suite Organization:**
Flat table-free test functions; one scenario per function, comments in Ukrainian above each test explaining intent. Example from `backend/internal/api/chat_test.go`:
```go
func TestChatValidation(t *testing.T) {
	r := chatRouter(&fakeAI{resp: "x"})

	wantStatus(t, doJSON(r, "POST", "/api/chat", map[string]any{"question": "   "}), http.StatusBadRequest)
	wantStatus(t, doJSON(r, "POST", "/api/chat", map[string]any{}), http.StatusBadRequest)
	wantStatus(t, doJSON(r, "POST", "/api/chat", map[string]any{"question": strings.Repeat("я", maxQuestionRunes+1)}), http.StatusBadRequest)
}
```

**Helpers (shared across the `api` package, defined in `backend/internal/api/api_test.go`):**
- `setup(t)` returns `(*gin.Engine, uploadsDir)`: runs migrations on `TEST_DATABASE_URL`, opens a pool, truncates `subjects, files` with `RESTART IDENTITY CASCADE`, and uses `t.TempDir()` for uploads. Skips if the env var is unset.
- `doJSON(r, method, path, body)` builds a JSON request and returns `*httptest.ResponseRecorder`.
- `doUpload(r, subjectID, filename, content)` builds a multipart upload.
- `decode[T](t, w)` generic JSON decoder for response bodies.
- `wantStatus(t, w, code)` fails with the response body included in the message.
- `chatRouter(client ai.Client)` in `chat_test.go` builds a router with no DB (`NewRouter(nil, config.Config{}, client)`), so chat tests run without Postgres.

**Patterns:**
- Setup: call `setup(t)` at the top of each DB test; each test starts with truncated tables.
- Teardown: `t.Cleanup(pool.Close)` and `t.Cleanup(srv.Close)`; temp dirs via `t.TempDir()`.
- Assertions: status first with `wantStatus`, then decode and compare fields; use `t.Errorf` for field diffs so later checks still run, `t.Fatalf` when continuing is pointless.
- Error messages in tests are written in Ukrainian with the actual and expected values, e.g. `t.Errorf("answer %q", got)`.

## Mocking

**Framework:** None. Mocks are hand-written structs that implement the interface.

**Patterns:**
```go
// backend/internal/api/chat_test.go
type fakeAI struct {
	resp string
	err  error
	got  ai.Request
}

func (f *fakeAI) Generate(_ context.Context, req ai.Request) (string, error) {
	f.got = req
	return f.resp, f.err
}
```
Use the struct to both return canned data and record the request for assertions (`fake.got.Prompt`).

HTTP upstream mocking uses `net/http/httptest` servers, as in `backend/internal/ai/nim_test.go`:
```go
func newTestNIM(t *testing.T, handler http.HandlerFunc) *NIM {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return NewNIM("test-key", "test-model", srv.URL)
}
```

**What to Mock:**
- The AI model: use `ai.Client` with `fakeAI` in API-level tests.
- The upstream HTTP service: use `httptest.NewServer` and point `NewNIM` at it (base URL is a constructor argument).

**What NOT to Mock:**
- Postgres in endpoint tests: `api_test.go` runs against a real database via `TEST_DATABASE_URL`. Do not replace the store with a fake for those tests; they verify SQL, constraints, and cascades.
- Gin: use the real router via `NewRouter` and `ServeHTTP` with `httptest.NewRecorder`.

## Fixtures and Factories

**Test Data:**
- Inline literals per test. Request bodies are built with `map[string]any{...}` or `[]map[string]string{...}`.
- Shared scripted data: `conversationScript` (a slice of turns with `text` and `contexts`) in `backend/internal/api/chat_test.go` drives the live conversation test.
- Uploaded file content is inline bytes passed to `doUpload`.
- Frontend: no fixtures. Sample PDFs exist only as runtime assets in `frontend/public/` (`pravki.pdf`, `pryvit.pdf`, `pryvit2.pdf`), not as test fixtures.

**Location:**
- Helpers and fakes live in the `_test.go` files of the package; there is no `testdata/` directory.

## Coverage

**Requirements:** None enforced. No coverage threshold, no CI config in the repo.

**View Coverage:**
```bash
cd backend && go test ./... -cover
```

## Test Types

**Unit Tests:**
- `ai` package: request shaping (system message, history filtering, trailing-slash base URL, key not in URL), and error pass-through. Covered by `nim_test.go`.
- `api` package helpers: `cleanHistory` and `withContexts` (`TestCleanHistory`, `TestChatContexts`) in `chat_test.go`.

**Integration Tests:**
- HTTP handler tests through `NewRouter` against real Postgres for subjects, file upload/rename/delete, non-UTF-8 filenames, and health (`api_test.go`). Requires `TEST_DATABASE_URL`; skipped otherwise.
- Chat handler tests use the fake AI client and need no database (`chat_test.go`).

**Live/Manual Tests:**
- `TestChatConversation` calls the real model through `ai.NewNIM` and prints a judge prompt to stdout. It is skipped unless `AI_API_KEY` is set (loaded from `.env` via `godotenv` at `../../.env`). Its output is meant for manual review, not automated assertions. Do not make it a required CI check; it costs API calls and is non-deterministic.

**E2E Tests:**
- Not used. No Playwright, Cypress, or similar. Frontend behavior is verified manually.

## Common Patterns

**Async/Context Testing:**
```go
ctx := context.Background()
out, err := n.Generate(ctx, Request{...})
```
Tests that need timeouts should use `context.WithTimeout`; the handler's own 3-minute timeout is `aiTimeout` in `backend/internal/api/chat.go`.

**Error Testing:**
```go
fake := &fakeAI{err: errors.New("http 503: busy")}
r := chatRouter(fake)
w := doJSON(r, "POST", "/api/chat", map[string]any{"question": "q"})
wantStatus(t, w, http.StatusBadGateway)
if got := decode[map[string]string](t, w)["error"]; got != "http 503: busy" {
	t.Errorf("error %q", got)
}
```
Also test the 503 path when the AI client is nil (`TestChatNotConfigured`).

**Guidance for new tests:**
- Put new endpoint tests in `backend/internal/api/` next to the handler file; use `setup(t)` if the endpoint touches the store.
- Put new store tests in `backend/internal/store/<domain>_test.go` using the same `TEST_DATABASE_URL` convention; note that `setup` in `api_test.go` is unexported, so either duplicate the small bootstrap or move it to a shared test helper package.
- Prefer table-driven checks only where cases share one assertion; the existing style is one function per scenario.
- For frontend, no harness exists. If tests are added, Vitest is the natural fit with the Vite setup in `frontend/vite.config.js`; that would be a new dependency and needs a decision before adding.

---

*Testing analysis: 2026-11-29*
