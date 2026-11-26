package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestNIM(t *testing.T, handler http.HandlerFunc) *NIM {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return NewNIM("test-key", "test-model", srv.URL)
}

func TestNIMGenerate(t *testing.T) {
	var gotPath, gotAuth, gotQuery string
	var got nRequest
	n := newTestNIM(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotQuery = r.URL.RawQuery
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("тіло запиту не JSON: %v", err)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"  Відповідь моделі \n"},"finish_reason":"stop"}]}`))
	})

	out, err := n.Generate(context.Background(), Request{
		System:  "відповідай коротко",
		History: []Message{{Role: RoleModel, Text: "привіт"}, {Role: RoleUser, Text: "q1"}, {Role: RoleModel, Text: "a1"}},
		Prompt:  "q2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out != "Відповідь моделі" {
		t.Errorf("відповідь %q", out)
	}
	if gotPath != "/chat/completions" || gotAuth != "Bearer test-key" || gotQuery != "" {
		t.Errorf("шлях %q, авторизація %q, query %q (ключ не має бути в URL)", gotPath, gotAuth, gotQuery)
	}
	if got.Model != "test-model" || got.Stream || got.MaxTokens <= 0 {
		t.Errorf("параметри запиту: %+v", got)
	}

	// system, потім user q1, assistant a1, user q2 (початкова репліка моделі відкидається).
	want := []nMessage{
		{"system", "відповідай коротко"},
		{"user", "q1"},
		{"assistant", "a1"},
		{"user", "q2"},
	}
	if len(got.Messages) != len(want) {
		t.Fatalf("розмова: %+v", got.Messages)
	}
	for i, m := range want {
		if got.Messages[i] != m {
			t.Errorf("повідомлення %d: %+v, очікували %+v", i, got.Messages[i], m)
		}
	}
}

func TestNIMBaseURLTrailingSlash(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	t.Cleanup(srv.Close)

	if _, err := NewNIM("k", "m", srv.URL+"/v1/").Generate(context.Background(), Request{Prompt: "q"}); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/chat/completions" {
		t.Errorf("шлях %q", gotPath)
	}
	if NewNIM("k", "m", "").baseURL != NIMBaseURL {
		t.Error("порожній baseURL має означати NVIDIA NIM")
	}
}

// Якщо сервіс відповів не 200, у помилці є і статус, і тіло як є.
func TestNIMErrorPassedAsIs(t *testing.T) {
	n := newTestNIM(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"title":"Too Many Requests"}`))
	})
	_, err := n.Generate(context.Background(), Request{Prompt: "q"})
	if err == nil || !strings.Contains(err.Error(), "429") || !strings.Contains(err.Error(), "Too Many Requests") {
		t.Errorf("помилка %v", err)
	}
}
