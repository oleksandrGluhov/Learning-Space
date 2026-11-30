package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"learnin-space/internal/ai"
	"learnin-space/internal/store"
	"learnin-space/internal/textlayer"
)

const (
	// Скільки виділень інструмент віддає моделі за один виклик.
	maxToolHighlights = 100

	toolsPrompt = `

У тебе є інструменти для роботи з документами користувача. Викликай їх, коли питання стосується його виділень або нотаток. Не вигадуй вміст виділень: якщо він потрібен, спершу виклич інструмент. Правило «без markdown» стосується лише відповідей у чаті; тіло нотатки пиши в markdown.`
)

var highlightColors = []string{"red", "orange", "green", "blue", "pink"}

// pdfWords читає слова сторінки PDF з текстовим шаром.
type pdfWords interface {
	Words(ctx context.Context, pdfPath string, page int) ([]store.OCRWord, error)
}

// wordsFunc віддає слова сторінки (з 1) з кешем на час одного виклику інструмента.
type wordsFunc func(ctx context.Context, page int) ([]store.OCRWord, error)

// chatTools — інструменти моделі для одного запиту до чату.
type chatTools struct {
	h       *Handler
	oc      *openContext // відкритий файл і предмет; може бути nil
	created []store.Note // нотатки, створені моделлю за цей запит (без тіла)
}

func (h *Handler) newChatTools(oc *openContext) *chatTools {
	return &chatTools{h: h, oc: oc}
}

func (t *chatTools) defs() []ai.Tool {
	return []ai.Tool{
		{
			Name: "list_highlights",
			Description: "Повертає виділення користувача у PDF-файлі: сторінка, колір і виділений текст. " +
				"Без аргументів бере файл, який зараз відкритий. Файл можна задати за id або за назвою (її частиною). " +
				"Кольори: red, orange, green, blue, pink.",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"file_id":   {"type": "integer", "description": "id файлу"},
					"file_name": {"type": "string",  "description": "назва файлу або її частина"},
					"color":     {"type": "string",  "enum": ["red", "orange", "green", "blue", "pink"], "description": "показати лише виділення цього кольору"}
				}
			}`),
		},
		{
			Name: "create_note",
			Description: "Створює нотатку в markdown у предметі відкритого файлу. Користувач побачить її в меню предмета. " +
				"Використовуй, коли просять записати, законспектувати або зберегти щось. Заголовок короткий, " +
				"у тілі можна заголовки, списки й виділення markdown.",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"title":    {"type": "string", "description": "короткий заголовок нотатки"},
					"markdown": {"type": "string", "description": "текст нотатки в markdown"}
				},
				"required": ["title", "markdown"]
			}`),
		},
	}
}

func (t *chatTools) run(ctx context.Context, name string, args json.RawMessage) (string, error) {
	switch name {
	case "list_highlights":
		return t.listHighlights(ctx, args)
	case "create_note":
		return t.createNote(ctx, args)
	default:
		return "", fmt.Errorf("невідомий інструмент %q", name)
	}
}

type createNoteArgs struct {
	Title    string `json:"title"`
	Markdown string `json:"markdown"`
}

func (t *chatTools) createNote(ctx context.Context, raw json.RawMessage) (string, error) {
	var a createNoteArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", fmt.Errorf("некоректні аргументи: %w", err)
	}
	if t.oc == nil {
		return "", errors.New("жоден файл не відкрито, тож невідомо, до якого предмета додати нотатку")
	}
	title, body, err := cleanNote(a.Title, a.Markdown)
	if err != nil {
		return "", err
	}
	n, err := t.h.store.CreateNote(ctx, store.Note{SubjectID: t.oc.subject.ID, Title: title, Body: body})
	if err != nil {
		return "", t.internal("не вдалося зберегти нотатку", err)
	}
	n.Body = "" // у відповідь клієнту тіло не потрібне
	t.created = append(t.created, n)
	return fmt.Sprintf("Нотатку «%s» створено в предметі «%s».", n.Title, t.oc.subject.Name), nil
}

type listHighlightsArgs struct {
	FileID   *int64 `json:"file_id"`
	FileName string `json:"file_name"`
	Color    string `json:"color"`
}

type highlightView struct {
	ID    int64  `json:"id"`
	Page  int    `json:"page"`
	Color string `json:"color"`
	Text  string `json:"text"`
}

type highlightsResult struct {
	File       string          `json:"file"`
	FileID     int64           `json:"file_id"`
	Highlights []highlightView `json:"highlights"`
	Truncated  bool            `json:"truncated,omitempty"`
	Note       string          `json:"note,omitempty"`
}

func (t *chatTools) listHighlights(ctx context.Context, raw json.RawMessage) (string, error) {
	var a listHighlightsArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return "", fmt.Errorf("некоректні аргументи: %w", err)
	}
	a.Color = strings.TrimSpace(a.Color)
	if a.Color != "" && !slices.Contains(highlightColors, a.Color) {
		return "", fmt.Errorf("невідомий колір %q, доступні: %s", a.Color, strings.Join(highlightColors, ", "))
	}

	f, err := t.resolveFile(ctx, a.FileID, a.FileName)
	if err != nil {
		return "", err
	}

	hls, err := t.h.store.ListHighlights(ctx, f.ID)
	if err != nil {
		return "", t.internal("не вдалося прочитати виділення", err)
	}
	if a.Color != "" {
		kept := hls[:0]
		for _, hl := range hls {
			if hl.Color == a.Color {
				kept = append(kept, hl)
			}
		}
		hls = kept
	}

	res := highlightsResult{File: f.Name, FileID: f.ID, Highlights: []highlightView{}}
	if len(hls) > maxToolHighlights {
		hls, res.Truncated = hls[:maxToolHighlights], true
	}

	words, note, err := t.wordSource(ctx, f)
	if err != nil {
		return "", t.internal("не вдалося прочитати текст документа", err)
	}
	res.Note = note
	views, readErr := highlightViews(ctx, hls, words)
	res.Highlights = views
	if readErr != nil {
		log.Printf("чат: текст виділень файлу %d: %v", f.ID, readErr)
		res.Note = strings.TrimSpace(res.Note + " Для частини виділень не вдалося прочитати текст.")
	}

	out, err := json.Marshal(res)
	return string(out), err
}

// highlightViews додає до виділень їхній текст. words може бути nil: тоді текст порожній.
// Помилка читання сторінки не зупиняє решту: повертається перша з них разом з усім, що вдалося зібрати.
func highlightViews(ctx context.Context, hls []store.Highlight, words wordsFunc) ([]highlightView, error) {
	views := make([]highlightView, 0, len(hls))
	var firstErr error
	for _, hl := range hls {
		v := highlightView{ID: hl.ID, Page: hl.Page, Color: hl.Color}
		if words != nil {
			w, err := words(ctx, hl.Page)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
			} else {
				v.Text = truncateRunes(textlayer.TextInRects(w, hl.Rects), maxContextRunes)
			}
		}
		views = append(views, v)
	}
	return views, firstErr
}

// wordSource вибирає, звідки брати слова файлу: з текстового шару PDF або з розпізнаних сторінок.
// Другим значенням іде пояснення для моделі, якщо текст недоступний або може бути неповним.
func (t *chatTools) wordSource(ctx context.Context, f store.File) (wordsFunc, string, error) {
	cache := map[int][]store.OCRWord{}
	// has_text порожній у файлів, завантажених до появи розпізнавання: пробуємо текстовий шар,
	// порожні слова сторінки будуть означати, що тексту там немає.
	if f.HasText == nil || *f.HasText {
		return func(ctx context.Context, page int) ([]store.OCRWord, error) {
			if w, ok := cache[page]; ok {
				return w, nil
			}
			w, err := t.h.pdf.Words(ctx, t.h.filePath(f), page)
			if err != nil {
				return nil, err
			}
			cache[page] = w
			return w, nil
		}, "", nil
	}

	// Скан: текст є лише після розпізнавання.
	pages, err := t.h.store.ListOCRPages(ctx, f.ID)
	if err != nil {
		return nil, "", err
	}
	for _, p := range pages {
		cache[p.Page] = p.Words
	}
	note := ""
	if f.OCRStatus == nil || *f.OCRStatus != store.OCRDone {
		note = "Документ без текстового шару, розпізнавання не завершене: текст виділень може бути порожнім або неповним."
	}
	return func(_ context.Context, page int) ([]store.OCRWord, error) { return cache[page], nil }, note, nil
}

// resolveFile визначає файл за id, назвою або відкритим файлом (у такому порядку).
func (t *chatTools) resolveFile(ctx context.Context, id *int64, name string) (store.File, error) {
	if id != nil {
		f, err := t.h.store.GetFile(ctx, *id)
		if errors.Is(err, store.ErrNotFound) {
			return store.File{}, fmt.Errorf("файлу з id %d немає", *id)
		}
		if err != nil {
			return store.File{}, t.internal("не вдалося прочитати файл", err)
		}
		return f, nil
	}

	name = strings.TrimSpace(name)
	if name == "" {
		if t.oc == nil {
			return store.File{}, errors.New("жоден файл не відкрито: вкажи file_id або file_name")
		}
		return t.oc.file, nil
	}

	subjects, err := t.h.store.ListSubjects(ctx)
	if err != nil {
		return store.File{}, t.internal("не вдалося прочитати список файлів", err)
	}
	var exact, partial []store.File
	needle := strings.ToLower(name)
	for _, s := range subjects {
		for _, f := range s.Files {
			low := strings.ToLower(f.Name)
			switch {
			case low == needle:
				exact = append(exact, f)
			case strings.Contains(low, needle):
				partial = append(partial, f)
			}
		}
	}
	found := exact
	if len(found) == 0 {
		found = partial
	}
	switch len(found) {
	case 0:
		return store.File{}, fmt.Errorf("файлу з назвою %q не знайдено", name)
	case 1:
		return found[0], nil
	}
	var names []string
	for _, f := range found {
		names = append(names, fmt.Sprintf("«%s» (id %d)", f.Name, f.ID))
	}
	return store.File{}, fmt.Errorf("назві %q відповідає кілька файлів: %s. Вкажи file_id", name, strings.Join(names, ", "))
}

// internal логує збій сервера і повертає моделі загальне повідомлення без деталей БД.
func (t *chatTools) internal(msg string, err error) error {
	log.Printf("чат: %s: %v", msg, err)
	return errors.New(msg)
}
