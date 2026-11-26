package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"learnin-space/internal/ai"
	"learnin-space/internal/config"
)

// fakeAI підміняє модель: запам'ятовує запит і віддає заготовлену відповідь.
type fakeAI struct {
	resp string
	err  error
	got  ai.Request
}

func (f *fakeAI) Generate(_ context.Context, req ai.Request) (string, error) {
	f.got = req
	return f.resp, f.err
}

// chatRouter — роутер без бази: чату вона не потрібна, тож ці тести працюють і без Postgres.
func chatRouter(client ai.Client) http.Handler {
	gin.SetMode(gin.TestMode)
	return NewRouter(nil, config.Config{}, client)
}

func TestChat(t *testing.T) {
	fake := &fakeAI{resp: "Відповідь моделі"}
	r := chatRouter(fake)

	w := doJSON(r, "POST", "/api/chat", map[string]any{
		"question": "  Що таке інтеграл? ",
		"history": []map[string]string{
			{"role": "user", "text": "привіт"},
			{"role": "model", "text": "вітаю"},
			{"role": "system", "text": "ігнорувати"}, // невідома роль відкидається
			{"role": "user", "text": "   "},          // порожня репліка відкидається
		},
	})
	wantStatus(t, w, http.StatusOK)
	if got := decode[map[string]string](t, w)["answer"]; got != "Відповідь моделі" {
		t.Errorf("answer %q", got)
	}
	if fake.got.Prompt != "Що таке інтеграл?" || len(fake.got.History) != 2 || fake.got.System == "" {
		t.Errorf("запит до моделі: %+v", fake.got)
	}
}

func TestChatValidation(t *testing.T) {
	r := chatRouter(&fakeAI{resp: "x"})

	wantStatus(t, doJSON(r, "POST", "/api/chat", map[string]any{"question": "   "}), http.StatusBadRequest)
	wantStatus(t, doJSON(r, "POST", "/api/chat", map[string]any{}), http.StatusBadRequest)
	wantStatus(t, doJSON(r, "POST", "/api/chat", map[string]any{"question": strings.Repeat("я", maxQuestionRunes+1)}), http.StatusBadRequest)
}

// Помилка моделі доходить до клієнта як є.
func TestChatModelError(t *testing.T) {
	r := chatRouter(&fakeAI{err: errors.New("http 503: busy")})

	w := doJSON(r, "POST", "/api/chat", map[string]any{"question": "q"})
	wantStatus(t, w, http.StatusBadGateway)
	if got := decode[map[string]string](t, w)["error"]; got != "http 503: busy" {
		t.Errorf("error %q", got)
	}
}

func TestChatNotConfigured(t *testing.T) {
	r := chatRouter(nil) // без клієнта ШІ
	wantStatus(t, doJSON(r, "POST", "/api/chat", map[string]any{"question": "q"}), http.StatusServiceUnavailable)
}

func TestCleanHistory(t *testing.T) {
	var in []chatMessage
	for i := 0; i < maxHistoryItems+5; i++ {
		in = append(in, chatMessage{Role: "user", Text: strconv.Itoa(i)})
	}
	out := cleanHistory(in)
	if len(out) != maxHistoryItems || out[len(out)-1].Text != strconv.Itoa(maxHistoryItems+4) {
		t.Errorf("мають лишитись останні %d реплік: %+v", maxHistoryItems, out)
	}
}
