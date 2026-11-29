package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"learnin-space/internal/config"
	"learnin-space/internal/ocr"
	"learnin-space/internal/store"
)

// fakeSecret імітує сиру помилку движка зі шляхом на диску: до клієнта вона потрапляти не повинна.
const fakeSecret = `tesseract: C:\secret\scan.png: помилка`

// fakeEngine підміняє Tesseract: віддає заготовлене слово і вміє падати та блокуватись.
type fakeEngine struct {
	info       ocr.Info
	inspectErr error
	failPages  map[int]int   // скільки разів ще падати на сторінці
	gate       chan struct{} // не nil: RecognizePage чекає, доки його закриють

	mu    sync.Mutex
	calls []int
}

func (f *fakeEngine) Inspect(_ context.Context, _ string) (ocr.Info, error) {
	return f.info, f.inspectErr
}

func (f *fakeEngine) RecognizePage(ctx context.Context, _ string, page int) ([]store.OCRWord, error) {
	f.mu.Lock()
	f.calls = append(f.calls, page)
	f.mu.Unlock()

	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	f.mu.Lock()
	if f.failPages[page] > 0 {
		f.failPages[page]--
		f.mu.Unlock()
		return nil, errors.New(fakeSecret)
	}
	f.mu.Unlock()
	return []store.OCRWord{{Text: "слово", X: 0.1, Y: 0.2, W: 0.3, H: 0.05, Line: 0}}, nil
}

// pageCalls — копія списку сторінок, які движок розпізнавав.
func (f *fakeEngine) pageCalls() []int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int(nil), f.calls...)
}

// startOCRWorker запускає воркер у фоні; зупинка дочекається виходу Run (не довше 5 с).
func startOCRWorker(t *testing.T, st *store.Store, e ocr.Engine) (*ocr.Worker, func()) {
	t.Helper()
	w := ocr.NewWorker(e, st)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("воркер не зупинився за 5 с")
			}
		})
	}
	t.Cleanup(stop)
	return w, stop
}

// setupOCR — роутер із фейковим движком і справжнім Postgres.
func setupOCR(t *testing.T, fake *fakeEngine) (*gin.Engine, *store.Store, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	st := testStore(t)
	uploads := t.TempDir()
	cfg := config.Config{UploadDir: uploads, MaxUploadBytes: 1 << 20}
	worker, _ := startOCRWorker(t, st, fake)
	return NewRouter(st, cfg, nil, worker), st, uploads
}

// waitOCRStatus опитує GET /api/subjects, доки файл не отримає потрібний ocrStatus (до 5 с).
func waitOCRStatus(t *testing.T, r http.Handler, fileID int64, want string) store.File {
	t.Helper()
	var last string
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		w := doJSON(r, "GET", "/api/subjects", nil)
		last = w.Body.String()
		for _, s := range decode[[]store.Subject](t, w) {
			for _, f := range s.Files {
				if f.ID == fileID && f.OCRStatus != nil && *f.OCRStatus == want {
					return f
				}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("файл %d не отримав ocrStatus %q за 5 с; останнє тіло: %s", fileID, want, last)
	return store.File{}
}

// uploadScan створює предмет і завантажує в нього PDF.
func uploadScan(t *testing.T, r http.Handler) store.File {
	t.Helper()
	w := doJSON(r, "POST", "/api/subjects", map[string]any{"name": "Скани"})
	wantStatus(t, w, http.StatusCreated)
	sub := decode[store.Subject](t, w)
	w = doUpload(r, sub.ID, "скан.pdf", samplePDF)
	wantStatus(t, w, http.StatusCreated)
	return decode[store.File](t, w)
}

func ocrPath(id int64) string { return "/api/files/" + strconv.FormatInt(id, 10) + "/ocr" }

func TestOCRLifecycle(t *testing.T) {
	fake := &fakeEngine{info: ocr.Info{HasText: false, PageCount: 3}}
	r, st, _ := setupOCR(t, fake)

	w := doJSON(r, "POST", "/api/subjects", map[string]any{"name": "Скани"})
	sub := decode[store.Subject](t, w)
	w = doUpload(r, sub.ID, "скан.pdf", samplePDF)
	wantStatus(t, w, http.StatusCreated)
	if !strings.Contains(w.Body.String(), `"hasText":false`) {
		t.Errorf("очікували hasText:false: %s", w.Body.String())
	}
	f := decode[store.File](t, w)
	if f.PageCount == nil || *f.PageCount != 3 || f.OCRStatus != nil {
		t.Fatalf("після завантаження: %+v", f)
	}

	w = doJSON(r, "POST", ocrPath(f.ID), nil)
	wantStatus(t, w, http.StatusAccepted)
	if started := decode[store.File](t, w); started.OCRStatus == nil || *started.OCRStatus != store.OCRRunning {
		t.Errorf("очікували ocrStatus running: %s", w.Body.String())
	}

	done := waitOCRStatus(t, r, f.ID, store.OCRDone)
	if done.OCRError != nil {
		t.Errorf("ocrError має бути null, є %q", *done.OCRError)
	}

	pages, err := st.ListOCRPages(context.Background(), f.ID)
	if err != nil {
		t.Fatalf("ListOCRPages: %v", err)
	}
	if len(pages) != 3 {
		t.Fatalf("очікували 3 сторінки, є %d", len(pages))
	}
	for i, p := range pages {
		if p.Page != i+1 || len(p.Words) != 1 {
			t.Fatalf("сторінка %d: %+v", i+1, p)
		}
		wd := p.Words[0]
		if wd.Text != "слово" || wd.X != 0.1 || wd.Y != 0.2 || wd.W != 0.3 || wd.H != 0.05 {
			t.Errorf("слово: %+v", wd)
		}
		for _, v := range []float64{wd.X, wd.Y, wd.W, wd.H} {
			if v < 0 || v > 1 {
				t.Errorf("координата поза 0..1: %+v", wd)
			}
		}
	}

	w = doJSON(r, "POST", ocrPath(f.ID), nil)
	wantStatus(t, w, http.StatusConflict)
	if got := decode[map[string]string](t, w)["error"]; got != "файл уже розпізнано" {
		t.Errorf("error %q", got)
	}
}

// OCR-02: документ із текстом не розпізнається.
func TestOCRTextDocument(t *testing.T) {
	fake := &fakeEngine{info: ocr.Info{HasText: true, PageCount: 2}}
	r, st, _ := setupOCR(t, fake)

	f := uploadScan(t, r)
	if f.HasText == nil || !*f.HasText {
		t.Fatalf("очікували hasText:true: %+v", f)
	}

	w := doJSON(r, "POST", ocrPath(f.ID), nil)
	wantStatus(t, w, http.StatusBadRequest)
	if got := decode[map[string]string](t, w)["error"]; got != "документ уже має текст, розпізнавання не потрібне" {
		t.Errorf("error %q", got)
	}

	pages, err := st.ListOCRPages(context.Background(), f.ID)
	if err != nil || len(pages) != 0 {
		t.Errorf("сторінок не має бути: %v, %v", pages, err)
	}
	if calls := fake.pageCalls(); len(calls) != 0 {
		t.Errorf("движок не мав викликатись: %v", calls)
	}
	got, err := st.GetFile(context.Background(), f.ID)
	if err != nil || got.OCRStatus != nil {
		t.Errorf("ocrStatus має лишитись null: %+v, %v", got.OCRStatus, err)
	}
}

// Файл, перевірку якого не вдалось зробити, вантажиться, але розпізнавання йому не пропонується.
func TestOCRUncheckedFile(t *testing.T) {
	fake := &fakeEngine{inspectErr: errors.New("pdftotext зламався")}
	r, _, _ := setupOCR(t, fake)

	f := uploadScan(t, r)
	if f.HasText != nil || f.PageCount != nil {
		t.Fatalf("очікували hasText і pageCount null: %+v", f)
	}

	w := doJSON(r, "POST", ocrPath(f.ID), nil)
	wantStatus(t, w, http.StatusBadRequest)
	if got := decode[map[string]string](t, w)["error"]; got != "файл завантажено до появи розпізнавання: завантажте його ще раз" {
		t.Errorf("error %q", got)
	}
}

// D-11: без воркера завантаження працює як раніше, а запуск розпізнавання відповідає 503.
func TestOCRNotConfigured(t *testing.T) {
	r, _ := setup(t)

	f := uploadScan(t, r)
	if f.HasText != nil || f.PageCount != nil || f.OCRStatus != nil {
		t.Fatalf("очікували hasText, pageCount і ocrStatus null: %+v", f)
	}

	w := doJSON(r, "POST", ocrPath(f.ID), nil)
	wantStatus(t, w, http.StatusServiceUnavailable)
	if got := decode[map[string]string](t, w)["error"]; got != "розпізнавання не налаштоване" {
		t.Errorf("error %q", got)
	}
}

// OCR-03: POST відповідає одразу, а поки движок зайнятий, решта API працює.
func TestOCRRunsInBackground(t *testing.T) {
	gate := make(chan struct{})
	fake := &fakeEngine{info: ocr.Info{HasText: false, PageCount: 2}, gate: gate}
	r, _, _ := setupOCR(t, fake)

	w := doJSON(r, "POST", "/api/subjects", map[string]any{"name": "Скани"})
	wantStatus(t, w, http.StatusCreated)
	sub := decode[store.Subject](t, w)
	w = doUpload(r, sub.ID, "скан.pdf", samplePDF)
	wantStatus(t, w, http.StatusCreated)
	f := decode[store.File](t, w)

	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- doJSON(r, "POST", ocrPath(f.ID), nil) }()
	select {
	case w = <-answered:
		wantStatus(t, w, http.StatusAccepted)
	case <-time.After(2 * time.Second):
		t.Fatal("POST /ocr не відповів за 2 с, поки движок зайнятий")
	}

	// Дочекатись, доки воркер справді взяв сторінку і завис на ній.
	deadline := time.Now().Add(5 * time.Second)
	for len(fake.pageCalls()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("воркер не почав розпізнавання за 5 с")
		}
		time.Sleep(10 * time.Millisecond)
	}

	w = doJSON(r, "GET", "/api/subjects", nil)
	wantStatus(t, w, http.StatusOK)
	running := false
	for _, s := range decode[[]store.Subject](t, w) {
		for _, sf := range s.Files {
			if sf.ID == f.ID && sf.OCRStatus != nil && *sf.OCRStatus == store.OCRRunning {
				running = true
			}
		}
	}
	if !running {
		t.Errorf("очікували ocrStatus running: %s", w.Body.String())
	}
	wantStatus(t, doUpload(r, sub.ID, "інший.pdf", samplePDF), http.StatusCreated)

	close(gate)
	waitOCRStatus(t, r, f.ID, store.OCRDone)
}

// OCR-04: помилка движка стає короткою узагальненою фразою; повторний запуск доводить справу до кінця без дублів.
func TestOCRFailureMessage(t *testing.T) {
	fake := &fakeEngine{info: ocr.Info{HasText: false, PageCount: 3}, failPages: map[int]int{2: 1}}
	r, st, _ := setupOCR(t, fake)

	f := uploadScan(t, r)
	wantStatus(t, doJSON(r, "POST", ocrPath(f.ID), nil), http.StatusAccepted)

	failed := waitOCRStatus(t, r, f.ID, store.OCRFailed)
	if failed.OCRError == nil || *failed.OCRError != "не вдалося розпізнати сторінку 2" {
		t.Fatalf("ocrError: %v", failed.OCRError)
	}
	w := doJSON(r, "GET", "/api/subjects", nil)
	if strings.Contains(w.Body.String(), "secret") {
		t.Errorf("у відповіді витік внутрішній текст помилки: %s", w.Body.String())
	}

	pages, err := st.ListOCRPages(context.Background(), f.ID)
	if err != nil || len(pages) != 1 || pages[0].Page != 1 {
		t.Fatalf("після збою має бути лише сторінка 1 (D-08): %+v, %v", pages, err)
	}

	wantStatus(t, doJSON(r, "POST", ocrPath(f.ID), nil), http.StatusAccepted)
	waitOCRStatus(t, r, f.ID, store.OCRDone)
	pages, err = st.ListOCRPages(context.Background(), f.ID)
	if err != nil || len(pages) != 3 {
		t.Fatalf("очікували 3 сторінки без дублів: %+v, %v", pages, err)
	}
	for i, p := range pages {
		if p.Page != i+1 {
			t.Errorf("сторінка #%d має номер %d", i+1, p.Page)
		}
	}
}
