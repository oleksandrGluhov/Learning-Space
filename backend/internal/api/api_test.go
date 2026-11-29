package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"learnin-space/internal/config"
	"learnin-space/internal/db"
	"learnin-space/internal/store"
)

// testStore готує базу для тестів: міграції, підключення, очищення таблиць.
// TEST_DATABASE_URL береться із середовища або з .env у корені репозиторію (вже задані змінні мають пріоритет).
// Таблиці очищаються, тож база має закінчуватись на _test; без змінної тест пропускається.
func testStore(t *testing.T) *store.Store {
	t.Helper()
	// Load зупиняється на першому відсутньому файлі, тому шляхи завантажуємо окремо.
	_ = godotenv.Load("../../.env")
	_ = godotenv.Load("../../../.env")
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL != "" {
		u, err := url.Parse(dbURL)
		if err != nil {
			t.Fatalf("TEST_DATABASE_URL не розбирається: %v", err)
		}
		if !strings.HasSuffix(u.Path, "_test") {
			t.Fatalf("TEST_DATABASE_URL має вказувати на базу з суфіксом _test, а не %q", strings.TrimPrefix(u.Path, "/"))
		}
	}
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL не задано")
	}
	if err := db.Migrate(dbURL); err != nil {
		t.Fatalf("міграції: %v", err)
	}
	pool, err := db.Open(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(context.Background(), `TRUNCATE subjects, files RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return store.New(pool)
}

// Тести ходять у справжній Postgres. TEST_DATABASE_URL береться із середовища або з .env
// у корені репозиторію і має вказувати на ОКРЕМУ базу з назвою на _test (напр. learnin_test):
// перед кожним тестом її таблиці очищаються. Без цієї змінної тести пропускаються.
func setup(t *testing.T) (*gin.Engine, string) {
	t.Helper()
	st := testStore(t)

	gin.SetMode(gin.TestMode)
	uploads := t.TempDir()
	cfg := config.Config{UploadDir: uploads, MaxUploadBytes: 1 << 20}
	return NewRouter(st, cfg, nil, nil), uploads
}

func doJSON(r http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func doUpload(r http.Handler, subjectID int64, filename string, content []byte) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("file", filename)
	_, _ = part.Write(content)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/subjects/"+strconv.FormatInt(subjectID, 10)+"/files", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("не JSON: %q: %v", w.Body.String(), err)
	}
	return v
}

func wantStatus(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Fatalf("статус %d, очікували %d; тіло: %s", w.Code, want, w.Body.String())
	}
}

var samplePDF = []byte("%PDF-1.4\n" + strings.Repeat("x", 500) + "\n%%EOF\n")

func TestSubjects(t *testing.T) {
	r, _ := setup(t)

	// порожній список — це [], а не null
	w := doJSON(r, "GET", "/api/subjects", nil)
	wantStatus(t, w, http.StatusOK)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("очікували [], отримали %s", w.Body.String())
	}

	w = doJSON(r, "POST", "/api/subjects", map[string]any{"name": "  Математика ", "color": "#4f8cff"})
	wantStatus(t, w, http.StatusCreated)
	sub := decode[store.Subject](t, w)
	if sub.Name != "Математика" {
		t.Errorf("назва %q, очікували обрізану «Математика»", sub.Name)
	}

	wantStatus(t, doJSON(r, "POST", "/api/subjects", map[string]any{"name": "математика"}), http.StatusConflict)
	wantStatus(t, doJSON(r, "POST", "/api/subjects", map[string]any{"name": "   "}), http.StatusBadRequest)

	w = doJSON(r, "PATCH", "/api/subjects/"+strconv.FormatInt(sub.ID, 10), map[string]any{"name": "Алгебра", "color": ""})
	wantStatus(t, w, http.StatusOK)
	patched := decode[store.Subject](t, w)
	if patched.Name != "Алгебра" || patched.Color != nil {
		t.Errorf("після PATCH: %+v", patched)
	}

	wantStatus(t, doJSON(r, "PATCH", "/api/subjects/999999", map[string]any{"name": "x"}), http.StatusNotFound)
	wantStatus(t, doJSON(r, "PATCH", "/api/subjects/abc", map[string]any{"name": "x"}), http.StatusBadRequest)

	wantStatus(t, doJSON(r, "DELETE", "/api/subjects/"+strconv.FormatInt(sub.ID, 10), nil), http.StatusNoContent)
	wantStatus(t, doJSON(r, "DELETE", "/api/subjects/"+strconv.FormatInt(sub.ID, 10), nil), http.StatusNotFound)
}

func TestFileLifecycle(t *testing.T) {
	r, uploads := setup(t)

	w := doJSON(r, "POST", "/api/subjects", map[string]any{"name": "Фізика"})
	wantStatus(t, w, http.StatusCreated)
	sub := decode[store.Subject](t, w)
	subDir := filepath.Join(uploads, strconv.FormatInt(sub.ID, 10))

	// завантаження
	w = doUpload(r, sub.ID, "Лекція 1.pdf", samplePDF)
	wantStatus(t, w, http.StatusCreated)
	f := decode[store.File](t, w)
	if f.Name != "Лекція 1" || f.OriginalName != "Лекція 1.pdf" || f.SizeBytes != int64(len(samplePDF)) {
		t.Errorf("метадані файлу: %+v", f)
	}
	if strings.Contains(w.Body.String(), "stored") {
		t.Errorf("ім'я на диску не має потрапляти клієнту: %s", w.Body.String())
	}
	entries, _ := os.ReadDir(subDir)
	if len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), ".pdf") {
		t.Fatalf("на диску має бути рівно один .pdf, є: %v", entries)
	}

	// відхилення
	wantStatus(t, doUpload(r, sub.ID, "fake.pdf", []byte("not a pdf")), http.StatusBadRequest)
	wantStatus(t, doUpload(r, 999999, "a.pdf", samplePDF), http.StatusNotFound)
	big := append([]byte("%PDF-"), make([]byte, 3<<20)...)
	wantStatus(t, doUpload(r, sub.ID, "big.pdf", big), http.StatusRequestEntityTooLarge)

	// віддача і Range
	content := "/api/files/" + strconv.FormatInt(f.ID, 10) + "/content"
	w = doJSON(r, "GET", content, nil)
	wantStatus(t, w, http.StatusOK)
	if !bytes.Equal(w.Body.Bytes(), samplePDF) || w.Header().Get("Content-Type") != "application/pdf" {
		t.Errorf("content: тип %q, %d байт", w.Header().Get("Content-Type"), w.Body.Len())
	}

	req := httptest.NewRequest("GET", content, nil)
	req.Header.Set("Range", "bytes=0-4")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	wantStatus(t, w, http.StatusPartialContent)
	if w.Body.String() != "%PDF-" {
		t.Errorf("Range: %q", w.Body.String())
	}

	// перейменування і список
	w = doJSON(r, "PATCH", "/api/files/"+strconv.FormatInt(f.ID, 10), map[string]any{"name": "Конспект"})
	wantStatus(t, w, http.StatusOK)
	w = doJSON(r, "GET", "/api/subjects", nil)
	list := decode[[]store.Subject](t, w)
	if len(list) != 1 || len(list[0].Files) != 1 || list[0].Files[0].Name != "Конспект" {
		t.Fatalf("список: %s", w.Body.String())
	}

	// видалення файлу
	wantStatus(t, doJSON(r, "DELETE", "/api/files/"+strconv.FormatInt(f.ID, 10), nil), http.StatusNoContent)
	if entries, _ := os.ReadDir(subDir); len(entries) != 0 {
		t.Errorf("файл мав зникнути з диска, лишилось: %v", entries)
	}
	wantStatus(t, doJSON(r, "GET", content, nil), http.StatusNotFound)

	// видалення предмета прибирає його папку
	wantStatus(t, doUpload(r, sub.ID, "ще.pdf", samplePDF), http.StatusCreated)
	wantStatus(t, doJSON(r, "DELETE", "/api/subjects/"+strconv.FormatInt(sub.ID, 10), nil), http.StatusNoContent)
	if _, err := os.Stat(subDir); !os.IsNotExist(err) {
		t.Errorf("папка предмета мала зникнути: %v", err)
	}
}

// Регресія: ім'я файлу не в UTF-8 (так надіслав curl на Windows) давало 500.
func TestUploadNonUTF8Filename(t *testing.T) {
	r, _ := setup(t)
	w := doJSON(r, "POST", "/api/subjects", map[string]any{"name": "Хімія"})
	sub := decode[store.Subject](t, w)

	wantStatus(t, doUpload(r, sub.ID, "\xcb\xe5.pdf", samplePDF), http.StatusCreated)
}

func TestHealth(t *testing.T) {
	r, _ := setup(t)
	w := doJSON(r, "GET", "/api/health", nil)
	wantStatus(t, w, http.StatusOK)
	if got := decode[map[string]string](t, w); got["status"] != "ok" || got["db"] != "up" {
		t.Errorf("health: %v", got)
	}
}
