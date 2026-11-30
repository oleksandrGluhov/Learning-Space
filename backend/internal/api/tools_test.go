package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"learnin-space/internal/config"
	"learnin-space/internal/store"
)

// fakePDF підміняє Poppler: слова сторінок задані заздалегідь.
type fakePDF struct {
	pages map[int][]store.OCRWord
	err   error
	calls int
}

func (f *fakePDF) Words(_ context.Context, _ string, page int) ([]store.OCRWord, error) {
	f.calls++
	return f.pages[page], f.err
}

func fullPage(text string, x, y float64) []store.OCRWord {
	var out []store.OCRWord
	for i, w := range strings.Fields(text) {
		out = append(out, store.OCRWord{Text: w, X: x + float64(i)*0.1, Y: y, W: 0.08, H: 0.03})
	}
	return out
}

func TestHighlightViews(t *testing.T) {
	hls := []store.Highlight{
		{ID: 1, Page: 1, Color: "red", Rects: []store.Rect{{X: 0, Y: 0.05, W: 1, H: 0.1}}},
		{ID: 2, Page: 2, Color: "blue", Rects: []store.Rect{{X: 0, Y: 0, W: 1, H: 1}}},
	}
	words := func(_ context.Context, page int) ([]store.OCRWord, error) {
		if page == 2 {
			return nil, errors.New("збій")
		}
		return fullPage("один два три", 0.1, 0.1), nil
	}

	views, err := highlightViews(context.Background(), hls, words)
	if err == nil {
		t.Error("помилка сторінки має повертатися")
	}
	if len(views) != 2 || views[0].Text != "один два три" || views[0].Color != "red" || views[1].Text != "" {
		t.Errorf("виділення: %+v", views)
	}

	// Без джерела слів текст порожній, але виділення є.
	views, err = highlightViews(context.Background(), hls, nil)
	if err != nil || len(views) != 2 || views[0].Text != "" {
		t.Errorf("без слів: %+v, %v", views, err)
	}
}

// toolTestEnv — обробник із базою і підміненим Poppler.
func toolTestEnv(t *testing.T, pdf pdfWords) (*Handler, store.Subject) {
	t.Helper()
	st := testStore(t)
	h := &Handler{store: st, cfg: config.Config{UploadDir: t.TempDir()}, pdf: pdf}
	sub, err := st.CreateSubject(context.Background(), "Фізика", nil)
	if err != nil {
		t.Fatal(err)
	}
	return h, sub
}

func addFile(t *testing.T, h *Handler, sub store.Subject, name string, hasText bool) store.File {
	t.Helper()
	f, err := h.store.CreateFile(context.Background(), store.File{
		SubjectID: sub.ID, Name: name, OriginalName: name, StoredName: name + ".stored",
		MimeType: "application/pdf", SizeBytes: 10, HasText: &hasText,
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func addHighlight(t *testing.T, h *Handler, f store.File, page int, color string, rect store.Rect) {
	t.Helper()
	if _, err := h.store.CreateHighlight(context.Background(), store.Highlight{
		FileID: f.ID, Page: page, Color: color, Rects: []store.Rect{rect},
	}); err != nil {
		t.Fatal(err)
	}
}

func runList(t *testing.T, tl *chatTools, args string) (highlightsResult, error) {
	t.Helper()
	out, err := tl.run(context.Background(), "list_highlights", json.RawMessage(args))
	if err != nil {
		return highlightsResult{}, err
	}
	var res highlightsResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("відповідь інструмента не JSON: %q: %v", out, err)
	}
	return res, nil
}

func TestListHighlightsTool(t *testing.T) {
	pdf := &fakePDF{pages: map[int][]store.OCRWord{1: fullPage("перше друге третє", 0.1, 0.1)}}
	h, sub := toolTestEnv(t, pdf)
	f := addFile(t, h, sub, "Лекція 1", true)
	addHighlight(t, h, f, 1, "red", store.Rect{X: 0, Y: 0.05, W: 0.2, H: 0.1})      // «перше»
	addHighlight(t, h, f, 1, "green", store.Rect{X: 0.2, Y: 0.05, W: 0.35, H: 0.1}) // «друге третє»

	// Відкритий файл береться без аргументів.
	tl := h.newChatTools(&openContext{file: f, subject: sub})
	res, err := runList(t, tl, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if res.File != "Лекція 1" || len(res.Highlights) != 2 {
		t.Fatalf("результат: %+v", res)
	}
	if res.Highlights[0].Color != "red" || res.Highlights[0].Text != "перше" ||
		res.Highlights[1].Color != "green" || res.Highlights[1].Text != "друге третє" {
		t.Errorf("виділення: %+v", res.Highlights)
	}
	if pdf.calls != 1 {
		t.Errorf("сторінку мали прочитати один раз, а не %d", pdf.calls)
	}

	// Фільтр за кольором.
	res, err = runList(t, tl, `{"color":"green"}`)
	if err != nil || len(res.Highlights) != 1 || res.Highlights[0].Text != "друге третє" {
		t.Errorf("фільтр: %+v, %v", res, err)
	}

	// Файл за частиною назви, без відкритого файлу.
	res, err = runList(t, h.newChatTools(nil), `{"file_name":"лекція"}`)
	if err != nil || res.FileID != f.ID || len(res.Highlights) != 2 {
		t.Errorf("пошук за назвою: %+v, %v", res, err)
	}

	// Помилки, які бачить модель.
	if _, err := runList(t, h.newChatTools(nil), `{}`); err == nil {
		t.Error("без файлу має бути помилка")
	}
	if _, err := runList(t, tl, `{"color":"gold"}`); err == nil {
		t.Error("невідомий колір має бути помилкою")
	}
	if _, err := runList(t, tl, `{"file_name":"немає такого"}`); err == nil {
		t.Error("файл без збігів має бути помилкою")
	}
	if _, err := runList(t, tl, `{"file_id":9999}`); err == nil {
		t.Error("неіснуючий id має бути помилкою")
	}
}

func TestListHighlightsAmbiguousName(t *testing.T) {
	h, sub := toolTestEnv(t, &fakePDF{})
	addFile(t, h, sub, "Лекція 1", true)
	addFile(t, h, sub, "Лекція 2", true)

	_, err := runList(t, h.newChatTools(nil), `{"file_name":"лекція"}`)
	if err == nil || !strings.Contains(err.Error(), "file_id") {
		t.Errorf("неоднозначна назва має просити file_id: %v", err)
	}
}

// У скані текст береться з розпізнаних сторінок.
func TestListHighlightsScan(t *testing.T) {
	h, sub := toolTestEnv(t, &fakePDF{err: errors.New("Poppler не мав викликатися")})
	f := addFile(t, h, sub, "Скан", false)
	addHighlight(t, h, f, 1, "blue", store.Rect{X: 0, Y: 0, W: 1, H: 1})
	if err := h.store.SaveOCRPage(context.Background(), f.ID, 1, fullPage("розпізнаний текст", 0.1, 0.1)); err != nil {
		t.Fatal(err)
	}

	res, err := runList(t, h.newChatTools(&openContext{file: f, subject: sub}), `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Highlights) != 1 || res.Highlights[0].Text != "розпізнаний текст" {
		t.Errorf("виділення: %+v", res.Highlights)
	}
	if res.Note == "" {
		t.Error("для скана без завершеного розпізнавання має бути примітка")
	}
}

// Файл без визначеного типу (завантажений до появи розпізнавання, has_text = NULL) читається як текстовий.
func TestListHighlightsUnknownType(t *testing.T) {
	pdf := &fakePDF{pages: map[int][]store.OCRWord{1: fullPage("старий файл", 0.1, 0.1)}}
	h, sub := toolTestEnv(t, pdf)
	f, err := h.store.CreateFile(context.Background(), store.File{
		SubjectID: sub.ID, Name: "Старий", OriginalName: "Старий", StoredName: "old.stored",
		MimeType: "application/pdf", SizeBytes: 10, // HasText не задано
	})
	if err != nil {
		t.Fatal(err)
	}
	addHighlight(t, h, f, 1, "red", store.Rect{X: 0, Y: 0, W: 1, H: 1})

	res, err := runList(t, h.newChatTools(&openContext{file: f, subject: sub}), `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Highlights) != 1 || res.Highlights[0].Text != "старий файл" {
		t.Errorf("виділення: %+v", res.Highlights)
	}
}
