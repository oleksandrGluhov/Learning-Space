package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"learnin-space/internal/ai"
	"learnin-space/internal/config"
	"learnin-space/internal/store"
)

// setupChat — роутер з базою і підміненою моделлю.
func setupChat(t *testing.T, client ai.Client) *gin.Engine {
	t.Helper()
	st := testStore(t)
	gin.SetMode(gin.TestMode)
	return NewRouter(st, config.Config{UploadDir: t.TempDir(), MaxUploadBytes: 1 << 20}, client, nil)
}

// newSubjectWithFile створює предмет і файл у ньому.
func newSubjectWithFile(t *testing.T, r http.Handler, subject, file string) (store.Subject, store.File) {
	t.Helper()
	w := doJSON(r, "POST", "/api/subjects", map[string]any{"name": subject})
	wantStatus(t, w, http.StatusCreated)
	sub := decode[store.Subject](t, w)

	w = doUpload(r, sub.ID, file, samplePDF)
	wantStatus(t, w, http.StatusCreated)
	return sub, decode[store.File](t, w)
}

func TestChatOpenFileContext(t *testing.T) {
	fake := &fakeAI{resp: "ок"}
	r := setupChat(t, fake)
	_, f := newSubjectWithFile(t, r, "Матаналіз", "lecture1.pdf")

	w := doJSON(r, "POST", "/api/chat", map[string]any{"question": "q", "fileId": f.ID})
	wantStatus(t, w, http.StatusOK)
	if !strings.Contains(fake.got.System, f.Name) || !strings.Contains(fake.got.System, "Матаналіз") {
		t.Errorf("у системному промпті немає назви файлу й предмета: %q", fake.got.System)
	}
}

// Застарілий fileId (файл видалено) не ламає чат: просто немає контексту.
func TestChatStaleFileID(t *testing.T) {
	fake := &fakeAI{resp: "ок"}
	r := setupChat(t, fake)

	wantStatus(t, doJSON(r, "POST", "/api/chat", map[string]any{"question": "q", "fileId": 999}), http.StatusOK)
	if strings.Contains(fake.got.System, "відкрив файл") {
		t.Errorf("контекст файлу не мав потрапити в промпт: %q", fake.got.System)
	}
}
