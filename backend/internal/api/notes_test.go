package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"learnin-space/internal/ai"
	"learnin-space/internal/store"
)

// toolAI — модель, яка перед відповіддю викликає заданий інструмент (як справжня при function calling).
type toolAI struct {
	tool, args string
	toolOut    string
	toolErr    error
}

func (f *toolAI) Generate(ctx context.Context, req ai.Request) (string, error) {
	f.toolOut, f.toolErr = req.RunTool(ctx, f.tool, json.RawMessage(f.args))
	return "готово", nil
}

func notesPath(subjectID int64) string {
	return "/api/subjects/" + strconv.FormatInt(subjectID, 10) + "/notes"
}

func TestNotesCRUD(t *testing.T) {
	r, _ := setup(t)
	sub := decode[store.Subject](t, doJSON(r, "POST", "/api/subjects", map[string]any{"name": "Хімія"}))

	// Порожній список — це [], а не null.
	w := doJSON(r, "GET", notesPath(sub.ID), nil)
	wantStatus(t, w, http.StatusOK)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("порожній список: %q", w.Body.String())
	}
	wantStatus(t, doJSON(r, "GET", notesPath(9999), nil), http.StatusNotFound)
	wantStatus(t, doJSON(r, "GET", "/api/notes/9999", nil), http.StatusNotFound)
	wantStatus(t, doJSON(r, "DELETE", "/api/notes/9999", nil), http.StatusNotFound)
}

// Нотатки зникають разом із предметом.
func TestNotesDeletedWithSubject(t *testing.T) {
	fake := &toolAI{tool: "create_note", args: `{"title":"a","markdown":"b"}`}
	r := setupChat(t, fake)
	sub, f := newSubjectWithFile(t, r, "Хімія", "lecture.pdf")
	w := doJSON(r, "POST", "/api/chat", map[string]any{"question": "q", "fileId": f.ID})
	wantStatus(t, w, http.StatusOK)
	id := strconv.FormatInt(decode[struct {
		CreatedNotes []store.Note `json:"createdNotes"`
	}](t, w).CreatedNotes[0].ID, 10)

	wantStatus(t, doJSON(r, "DELETE", "/api/subjects/"+strconv.FormatInt(sub.ID, 10), nil), http.StatusNoContent)
	wantStatus(t, doJSON(r, "GET", "/api/notes/"+id, nil), http.StatusNotFound)
}

func TestChatCreateNote(t *testing.T) {
	fake := &toolAI{tool: "create_note", args: `{"title":"  Конспект ","markdown":"# Тема\n\n- пункт"}`}
	r := setupChat(t, fake)
	sub, f := newSubjectWithFile(t, r, "Хімія", "lecture.pdf")

	w := doJSON(r, "POST", "/api/chat", map[string]any{"question": "законспектуй", "fileId": f.ID})
	wantStatus(t, w, http.StatusOK)
	if fake.toolErr != nil {
		t.Fatalf("інструмент: %v", fake.toolErr)
	}
	res := decode[struct {
		Answer       string       `json:"answer"`
		CreatedNotes []store.Note `json:"createdNotes"`
	}](t, w)
	if res.Answer != "готово" || len(res.CreatedNotes) != 1 || res.CreatedNotes[0].Title != "Конспект" || res.CreatedNotes[0].SubjectID != sub.ID {
		t.Fatalf("відповідь чату: %+v", res)
	}

	// Список без тіла, окрема нотатка з тілом.
	list := decode[[]store.Note](t, doJSON(r, "GET", notesPath(sub.ID), nil))
	if len(list) != 1 || list[0].Body != "" {
		t.Errorf("список нотаток: %+v", list)
	}
	id := strconv.FormatInt(res.CreatedNotes[0].ID, 10)
	w = doJSON(r, "GET", "/api/notes/"+id, nil)
	wantStatus(t, w, http.StatusOK)
	if got := decode[store.Note](t, w); got.Body != "# Тема\n\n- пункт" {
		t.Errorf("тіло: %q", got.Body)
	}

	// Видалення, повторне видалення, видалення предмета каскадом.
	wantStatus(t, doJSON(r, "DELETE", "/api/notes/"+id, nil), http.StatusNoContent)
	wantStatus(t, doJSON(r, "DELETE", "/api/notes/"+id, nil), http.StatusNotFound)
	wantStatus(t, doJSON(r, "GET", "/api/notes/"+id, nil), http.StatusNotFound)
}

func TestChatCreateNoteErrors(t *testing.T) {
	// Без відкритого файлу нотатку створити нікуди.
	fake := &toolAI{tool: "create_note", args: `{"title":"a","markdown":"b"}`}
	r := setupChat(t, fake)
	wantStatus(t, doJSON(r, "POST", "/api/chat", map[string]any{"question": "q"}), http.StatusOK)
	if fake.toolErr == nil {
		t.Error("без відкритого файлу інструмент має повертати помилку")
	}

	// Порожній заголовок.
	_, f := newSubjectWithFile(t, r, "Хімія", "lecture.pdf")
	fake.args = `{"title":"  ","markdown":"b"}`
	wantStatus(t, doJSON(r, "POST", "/api/chat", map[string]any{"question": "q", "fileId": f.ID}), http.StatusOK)
	if fake.toolErr == nil {
		t.Error("порожній заголовок має бути помилкою")
	}

	// Тіло задовге.
	fake.args = `{"title":"a","markdown":"` + strings.Repeat("я", maxNoteBodyRunes+1) + `"}`
	wantStatus(t, doJSON(r, "POST", "/api/chat", map[string]any{"question": "q", "fileId": f.ID}), http.StatusOK)
	if fake.toolErr == nil {
		t.Error("задовге тіло має бути помилкою")
	}

	// Невідомий інструмент.
	fake.tool = "rm_rf"
	wantStatus(t, doJSON(r, "POST", "/api/chat", map[string]any{"question": "q", "fileId": f.ID}), http.StatusOK)
	if fake.toolErr == nil {
		t.Error("невідомий інструмент має бути помилкою")
	}
}

func TestCleanNote(t *testing.T) {
	if _, _, err := cleanNote(strings.Repeat("я", maxNoteTitleRunes+1), "b"); err == nil {
		t.Error("задовгий заголовок")
	}
	if _, _, err := cleanNote("a", "   "); err == nil {
		t.Error("порожнє тіло")
	}
	title, body, err := cleanNote(" a ", " b ")
	if err != nil || title != "a" || body != "b" {
		t.Errorf("%q %q %v", title, body, err)
	}
}
