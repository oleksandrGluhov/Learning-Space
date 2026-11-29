---
last_mapped_commit: 227d5c9072b0e970be04827a81b0d3ba78d73d20
last_mapped_at: 2026-11-29
---
# Codebase Concerns

**Analysis Date:** 2026-11-29

## Tech Debt

**Disk/DB coordination lives in HTTP handlers:**
- Issue: Upload, delete-file and delete-subject handlers manage both the PostgreSQL row and the file on disk directly. There is no service layer and no reconciliation job. The on-disk layout (`<UploadDir>/<subject_id>/<stored_name>`) is hard-coded in two places.
- Files: `backend/internal/api/files.go` (`filePath`, `uploadFile`, `deleteFile`), `backend/internal/api/subjects.go` (`deleteSubject`, around line 99)
- Impact: Any crash or failed step leaves orphaned files or directories that nothing cleans up. The layout is duplicated, so a change to one site silently breaks the other.
- Fix approach: Move file-path construction into one helper (e.g. in `store` or a new `files` service), and add a startup or manual "orphan sweep" that compares `files` rows with disk contents.

**Duplicated highlight color enum:**
- Issue: Allowed colors are hard-coded in the backend validation tag `oneof=red orange green blue pink` in `backend/internal/api/highlights.go`, and separately in the frontend palette `frontend/src/highlightColors.js`. There is no shared source.
- Files: `backend/internal/api/highlights.go`, `frontend/src/highlightColors.js`
- Impact: Adding or renaming a color in one place causes 400 errors or unrendered highlights in the other.
- Fix approach: Expose the palette from the API (or keep one JSON file both sides import), and validate against it.

**Working-tree leftovers:**
- Issue: `backend/internal/ai/nim.go` has an uncommitted edit that comments out a `// "log"` import and a debug `log.Printf` line. Commented-out debug code is also present in `backend/main.go` (`// fmt.Printf("Конфігурація: %+v\n", cfg)`). The configuration struct is printed nowhere, so the commented line is dead.
- Files: `backend/internal/ai/nim.go`, `backend/main.go`
- Impact: Noise in diffs; the uncommitted `nim.go` change would be lost or mixed into unrelated commits.
- Fix approach: Either remove the commented code or restore the live logging behind a `DEBUG` flag before committing.

**Upload path logic duplicated in frontend and backend limits:**
- Issue: The chat context limits exist in both `backend/internal/api/chat.go` (`maxContexts = 5`, `maxContextRunes = 1000`, `maxHistoryItems = 20`, `maxHistoryRunes = 8000`) and `frontend/src/chat/useChat.js` (`MAX_CONTEXTS = 5`). They are not shared.
- Files: `backend/internal/api/chat.go`, `frontend/src/chat/useChat.js`
- Impact: Limits can drift; the backend silently truncates what the frontend allows.
- Fix approach: Document the contract in one place or return limits from an endpoint.

## Known Bugs and Edge Cases

**Orphaned directory on concurrent subject deletion during upload:**
- Symptoms: An upload that passes the `SubjectExists` check and then loses a race with `DELETE /api/subjects/:id` calls `os.MkdirAll` and recreates `<UploadDir>/<subject_id>/`. The insert then fails with a foreign-key error and the file is removed, but the empty directory remains.
- Files: `backend/internal/api/files.go` (`uploadFile`), `backend/internal/api/subjects.go` (`deleteSubject`)
- Trigger: Upload and subject deletion overlapping in time. Rare for a single-user app.
- Workaround: None needed in practice; empty directories are harmless but accumulate.

**Position assignment is not concurrency-safe:**
- Symptoms: Two concurrent inserts compute the same `MAX(position)+1` and get identical positions. Ordering then falls back to `id`.
- Files: `backend/internal/store/files.go` (`CreateFile`), `backend/internal/store/subjects.go` (`CreateSubject`)
- Trigger: Simultaneous uploads to the same subject or simultaneous subject creation. Also `UpdateSubject` accepts any `position` value without reordering, so duplicates can be created manually.
- Workaround: Ties resolve by `id`, so the visible order is stable but may not match intent.

**Subject-name uniqueness is case-insensitive only in the DB:**
- Symptoms: Creating "Math" and then "math" yields a 409 with the generic message "запис із такою назвою вже існує". That is correct, but the UI cannot tell which field conflicted, since file renames never map `ErrConflict` (`renameFile` has no conflict branch).
- Files: `backend/internal/api/files.go` (`renameFile`), `backend/migrations/00001_init.sql` (`subjects_name_lower_key`)
- Trigger: Renaming to an existing name. Files have no unique constraint, so this path is consistent only because files are not unique.

**Highlight coordinates are not checked against the page:**
- Symptoms: `page` is validated only as `min=1`. A highlight for a page past the document's last page is accepted and stored; it never renders.
- Files: `backend/internal/api/highlights.go`, `backend/internal/store/highlights.go`
- Trigger: A stale client or a hand-written request.
- Workaround: None; rendering simply ignores it.

**Chat failures leak upstream error text:**
- Symptoms: On a model error, the handler returns HTTP 502 with the raw upstream body (`fmt.Errorf("http %d: %s", ...)`). The body can include provider-specific details, quota messages, or request echoes.
- Files: `backend/internal/ai/nim.go` (`Generate`), `backend/internal/api/chat.go` (`generate`)
- Trigger: Any non-200 from the model provider, including context-length overflow when history is large.
- Workaround: The frontend shows the message verbatim.

## Security Considerations

**No authentication or authorization on any endpoint:**
- Risk: Every route under `/api` (subjects, files, highlights, chat) is open. Anyone who can reach the port can read, rename, or delete all documents, and can spend the AI key's quota through `POST /api/chat`.
- Files: `backend/internal/api/api.go` (`NewRouter`), `backend/main.go`
- Current mitigation: The Postgres port is bound to loopback in `docker-compose.yml` (`127.0.0.1:5432:5432`). The API has no such binding.
- Recommendations: Bind the API to loopback as well (`Addr: "127.0.0.1:" + cfg.Port` in `backend/main.go`, currently `":" + cfg.Port` which listens on all interfaces). If multi-user or network access is ever needed, add authentication before exposing it.

**Prompt injection through document fragments and history:**
- Risk: Text the user highlights from a PDF is inserted verbatim into the model prompt (`withContexts` in `backend/internal/api/chat.go`). History is also accepted from the client as-is, including `role` and `contexts` fields. A PDF containing instructions can steer the model; a crafted request can inject arbitrary prior "model" turns.
- Files: `backend/internal/api/chat.go` (`chatRequest`, `cleanHistory`, `withContexts`), `frontend/src/chat/useChat.js`
- Current mitigation: A system prompt in `systemPrompt` asks the model to explain only what the fragment contains. This is advisory only.
- Recommendations: Treat model output as untrusted in any downstream use; keep the model's output display plain text (already requested in the system prompt); consider rebuilding history server-side from stored conversations instead of trusting the client.

**Unbounded AI spend:**
- Risk: No rate limiting and no per-request budget beyond `maxTokens = 2048` per call. Each request can take up to 3 minutes (`aiTimeout`). Anyone with network access (see above) can drive usage on the configured `AI_API_KEY`.
- Files: `backend/internal/api/chat.go` (`aiTimeout`), `backend/internal/ai/nim.go` (`maxTokens`)
- Current mitigation: Chat is disabled when `AI_API_KEY` is empty.
- Recommendations: Add a simple in-process rate limiter on `/api/chat`.

**Upload validation checks only the magic bytes:**
- Risk: Only the `%PDF-` prefix is verified (`backend/internal/api/files.go`). The file is then served inline (`Content-Type: application/pdf`, `Content-Disposition: inline`) and parsed by pdf.js in the browser. Malformed or hostile PDFs are not rejected.
- Files: `backend/internal/api/files.go` (`uploadFile`, `fileContent`), `frontend/src/PdfViewer.jsx`
- Current mitigation: `X-Content-Type-Options: nosniff`; `MaxBytesReader` caps size at `MAX_UPLOAD_MB` (default 50 MB).
- Recommendations: Accept this for a personal tool; for shared use, validate with a PDF parser and keep pdf.js up to date (`pdfjs-dist` is pinned to `5.4.296` in `frontend/package.json`).

**Committed sample documents:**
- Risk: PDFs such as `frontend/public/pravki.pdf`, `frontend/public/pryvit.pdf`, `frontend/public/pryvit2.pdf` are tracked in git. If they contain personal material, it is published with the repository.
- Files: `frontend/public/*.pdf`
- Current mitigation: None verified.
- Recommendations: Confirm the contents are not personal; otherwise remove them from git history or move them out of `public/`.

**Secrets placeholders:**
- Risk: `.env.example` ships `POSTGRES_PASSWORD=change_me` and a matching `DATABASE_URL`. If copied unchanged, the database is protected only by loopback binding.
- Files: `.env.example`, `docker-compose.yml`
- Current mitigation: `.env` is in `.gitignore`. The key `AI_API_KEY` is sent only in the `Authorization` header (`backend/internal/ai/nim.go`), not logged.

## Performance Bottlenecks

**Chat requests carry the full history every time:**
- Problem: Each `POST /api/chat` sends up to 20 history messages of up to 8000 runes each, plus contexts, which can exceed the model's input window.
- Files: `frontend/src/chat/useChat.js` (`buildHistory`), `backend/internal/api/chat.go` (`cleanHistory`)
- Cause: The backend has no summarization or token counting; limits are character counts, not tokens.
- Improvement path: Count tokens, or trim history by a token budget before sending; surface a clear "conversation too long" message instead of the raw 502.

**Listing subjects loads every file in the database:**
- Problem: `ListSubjects` runs one query for all subjects and one for all files, then joins them in memory.
- Files: `backend/internal/store/subjects.go` (`ListSubjects`, `listAllFiles`)
- Cause: Acceptable at personal scale; grows linearly with total files.
- Improvement path: Fine until thousands of files; then paginate or query per subject when expanded.

**Whole-file reads for PDF serving on disk:**
- Problem: `fileContent` opens the file and uses `http.ServeContent`, which supports Range requests (good), but the frontend may fetch large files repeatedly.
- Files: `backend/internal/api/files.go` (`fileContent`), `frontend/src/PdfViewer.jsx`
- Cause: Not measured. No cache headers are set on the response.
- Improvement path: Add `Cache-Control` with an ETag tied to `stored_name` (immutable per upload).

## Fragile Areas

**`frontend/src/PdfViewer.jsx` (369 lines):**
- Files: `frontend/src/PdfViewer.jsx`, `frontend/src/pdfSelection.js`, `frontend/src/useHighlights.js`
- Why fragile: Renders pages, text layer, selection capture, and highlight overlays in one component. Highlight geometry depends on fractional coordinates (`toPageRects`, `anchorOf`) and on pdf.js internals (`TextLayer`, the worker URL built from `import.meta.url`).
- Safe modification: Keep coordinates in the 0..1 page-fraction space that the backend validates (`backend/internal/store/highlights.go` `Rect`). Test selection and highlight alignment at more than one zoom level after any change.
- Test coverage: No frontend tests exist.

**Dependence on current working directory:**
- Files: `backend/internal/config/config.go` (`godotenv.Load(".env")`, `godotenv.Load("../.env")`, default `UPLOAD_DIR=./uploads`)
- Why fragile: Running `go run .` from the repo root instead of `backend/` changes where `uploads/` is created and which `.env` is read. Existing files may appear to be missing.
- Safe modification: Resolve `UPLOAD_DIR` relative to the repository root or the config file, and log the absolute path at startup.

**Migrations run automatically at startup:**
- Files: `backend/main.go`, `backend/internal/db/db.go` (`Migrate`), `backend/migrations/*.sql`
- Why fragile: Goose applies pending migrations before the server accepts requests, using a second connection pool. A failing migration stops startup; there is no dry-run or rollback step outside goose.
- Safe modification: Test migrations against a copy of the database; keep `-- +goose Down` blocks accurate (they currently drop whole tables).

**Test database wiping:**
- Files: `backend/internal/api/api_test.go` (`setup`, `TRUNCATE subjects, files RESTART IDENTITY CASCADE`)
- Why fragile: The test helper truncates tables in whatever database `TEST_DATABASE_URL` points to. Pointing it at the development database erases all subjects and files (highlights cascade too). The README says to use a separate `learnin_test` database, but nothing enforces it.
- Safe modification: Refuse to run unless the database name ends in `_test`.

**Client-side persistence fails silently:**
- Files: `frontend/src/usePersistedState.js`, `frontend/src/chat/useChat.js`
- Why fragile: `localStorage` writes are wrapped in `try/catch` and ignored. Chat history is capped at 100 messages (`MAX_MESSAGES`), and each user message can carry up to 5 contexts of 1000 runes. Once the browser quota (about 5 MB) is exceeded, the chat stops persisting with no indication.
- Safe modification: Surface a warning when the write fails, or cap stored contexts.

## Scaling Limits

**Single-process, single-user design:**
- Current capacity: One Gin process and one Postgres instance on the developer machine.
- Limit: No horizontal scaling; the upload directory is local disk, so more than one API instance would not share files.
- Scaling path: Move uploads to object storage keyed by `stored_name`; keep metadata in Postgres as now.

**Upload size and memory:**
- Current capacity: `MAX_UPLOAD_MB` defaults to 50; `MaxMultipartMemory` is 8 MB, so larger files spill to temp files.
- Limit: Each upload is streamed to disk through `io.Copy`, but the request body limit depends on `http.MaxBytesReader`, which is applied before parsing. Very large concurrent uploads consume disk quickly and are not throttled.
- Scaling path: Limit concurrent uploads with a semaphore.

## Dependencies at Risk

**`pdfjs-dist` (frontend):**
- Risk: Pinned exactly to `5.4.296` in `frontend/package.json` while the rest of the frontend uses caret ranges. Pinning avoids surprise changes but also blocks security patches unless someone updates it.
- Impact: PDF rendering and text-layer behavior; a parser vulnerability would affect every opened document.
- Migration plan: Review `pdfjs-dist` releases on each dependency update; `frontend/package-lock.json` is present and should be kept in sync.

**`pressly/goose` and `pgx` (backend):**
- Risk: Migrations and DB access depend on these libraries; `database/sql` is used only for goose.
- Impact: Upgrading goose changes migration behavior.
- Migration plan: Pin versions in `backend/go.mod` (already done through `go.sum`) and review on upgrade.

## Missing Critical Features

**No backup or export of user data:**
- Problem: PDFs live under `backend/uploads/<subject_id>/` and metadata in the `pgdata` volume. Nothing backs them up. `docker compose down -v` (documented in `README.md`) deletes the database but not the upload directory, leaving files with no records.
- Blocks: Safe reset or migration of the app.

**No CI and no linting:**
- Problem: No CI configuration is tracked in the repository. `frontend/package.json` has no lint or test script, and there is no ESLint or Prettier config.
- Blocks: Automated enforcement of the backend tests (`go test ./...`), which are skipped unless `TEST_DATABASE_URL` and `AI_API_KEY` are set.

## Test Coverage Gaps

**Frontend has no tests:**
- What's not tested: Selection-to-highlight conversion (`frontend/src/pdfSelection.js`), highlight rendering (`frontend/src/PdfViewer.jsx`), chat history construction (`frontend/src/chat/useChat.js` `buildHistory`), persisted state (`frontend/src/usePersistedState.js`).
- Files: `frontend/src/pdfSelection.js`, `frontend/src/PdfViewer.jsx`, `frontend/src/chat/useChat.js`, `frontend/src/usePersistedState.js`
- Risk: Regressions in highlight alignment or history handling go unnoticed.
- Priority: High for `pdfSelection.js` and `buildHistory`; Medium for the rest.

**Backend tests depend on external state:**
- What's not tested: The API and store tests skip without `TEST_DATABASE_URL`; the real-model chat test in `backend/internal/api/chat_test.go` (around line 161) skips without `AI_API_KEY`. Concurrency, orphan cleanup, and disk/DB consistency are not covered.
- Files: `backend/internal/api/api_test.go`, `backend/internal/api/chat_test.go`, `backend/internal/ai/nim_test.go`
- Risk: Silent skips make a green run meaningless unless the environment is set up.
- Priority: High for orphan-file and delete-cascade behavior; Medium for the rest.

**Highlight and rename edge cases untested:**
- What's not tested: Out-of-range `page` values, duplicate subject names on rename, `UpdateSubject` with duplicate positions.
- Files: `backend/internal/api/highlights.go`, `backend/internal/api/files.go`, `backend/internal/store/subjects.go`
- Risk: Data accepted that the UI cannot render or order.
- Priority: Low.

---

*Concerns audit: 2026-11-29*
