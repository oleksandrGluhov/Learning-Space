package ai

import (
	"context"
	"encoding/json"
	"errors"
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
	want := []struct{ role, content string }{
		{"system", "відповідай коротко"},
		{"user", "q1"},
		{"assistant", "a1"},
		{"user", "q2"},
	}
	if len(got.Messages) != len(want) {
		t.Fatalf("розмова: %+v", got.Messages)
	}
	for i, m := range want {
		if got.Messages[i].Role != m.role || got.Messages[i].content() != m.content {
			t.Errorf("повідомлення %d: %+v, очікували %+v", i, got.Messages[i], m)
		}
	}
	if len(got.Tools) != 0 {
		t.Errorf("без інструментів поле tools має бути порожнім: %+v", got.Tools)
	}
}

// toolServer віддає відповіді по черзі й запам'ятовує запити.
func toolServer(t *testing.T, replies []string, got *[]nRequest) *NIM {
	t.Helper()
	i := 0
	return newTestNIM(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req nRequest
		if err := json.Unmarshal(body, &req); err != nil {
			t.Errorf("тіло запиту не JSON: %v", err)
		}
		*got = append(*got, req)
		if i >= len(replies) {
			t.Errorf("зайвий запит №%d", i+1)
			i = len(replies) - 1
		}
		_, _ = w.Write([]byte(replies[i]))
		i++
	})
}

const toolCallReply = `{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"echo","arguments":"{\"x\":1}"}}]},"finish_reason":"tool_calls"}]}`

func TestNIMToolLoop(t *testing.T) {
	var reqs []nRequest
	n := toolServer(t, []string{
		toolCallReply,
		`{"choices":[{"message":{"role":"assistant","content":" готово "}}]}`,
	}, &reqs)

	var gotName string
	var gotArgs string
	out, err := n.Generate(context.Background(), Request{
		Prompt: "q",
		Tools:  []Tool{{Name: "echo", Description: "d", Parameters: json.RawMessage(`{"type":"object"}`)}},
		RunTool: func(ctx context.Context, name string, args json.RawMessage) (string, error) {
			gotName, gotArgs = name, string(args)
			return "результат", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out != "готово" {
		t.Errorf("відповідь %q", out)
	}
	if gotName != "echo" || gotArgs != `{"x":1}` {
		t.Errorf("виклик інструмента: %q %q", gotName, gotArgs)
	}
	if len(reqs) != 2 {
		t.Fatalf("запитів до моделі %d, очікували 2", len(reqs))
	}
	if len(reqs[0].Tools) != 1 || reqs[0].Tools[0].Type != "function" || reqs[0].Tools[0].Function.Name != "echo" {
		t.Errorf("інструменти в запиті: %+v", reqs[0].Tools)
	}

	// Другий запит: user, assistant з tool_calls (content null), tool з результатом.
	msgs := reqs[1].Messages
	if len(msgs) != 3 {
		t.Fatalf("розмова: %+v", msgs)
	}
	if msgs[1].Role != "assistant" || msgs[1].Content != nil || len(msgs[1].ToolCalls) != 1 {
		t.Errorf("assistant: %+v", msgs[1])
	}
	if msgs[2].Role != "tool" || msgs[2].ToolCallID != "call_1" || msgs[2].content() != "результат" {
		t.Errorf("tool: %+v", msgs[2])
	}
}

// Помилка інструмента не валить запит: модель бачить її текст.
func TestNIMToolError(t *testing.T) {
	var reqs []nRequest
	n := toolServer(t, []string{
		toolCallReply,
		`{"choices":[{"message":{"content":"ок"}}]}`,
	}, &reqs)

	out, err := n.Generate(context.Background(), Request{
		Prompt: "q",
		Tools:  []Tool{{Name: "echo"}},
		RunTool: func(context.Context, string, json.RawMessage) (string, error) {
			return "", errors.New("щось не так")
		},
	})
	if err != nil || out != "ок" {
		t.Fatalf("out %q, err %v", out, err)
	}
	if got := reqs[1].Messages[2].content(); got != "помилка: щось не так" {
		t.Errorf("результат для моделі %q", got)
	}
}

// Модель, що не припиняє викликати інструменти, зрештою отримує запит без них.
func TestNIMToolRoundsLimit(t *testing.T) {
	var reqs []nRequest
	replies := make([]string, 0, maxToolRounds+1)
	for i := 0; i < maxToolRounds; i++ {
		replies = append(replies, toolCallReply)
	}
	replies = append(replies, `{"choices":[{"message":{"content":"кінець"}}]}`)
	n := toolServer(t, replies, &reqs)

	calls := 0
	out, err := n.Generate(context.Background(), Request{
		Prompt: "q",
		Tools:  []Tool{{Name: "echo"}},
		RunTool: func(context.Context, string, json.RawMessage) (string, error) {
			calls++
			return "x", nil
		},
	})
	if err != nil || out != "кінець" {
		t.Fatalf("out %q, err %v", out, err)
	}
	if calls != maxToolRounds || len(reqs) != maxToolRounds+1 {
		t.Errorf("викликів інструмента %d, запитів %d", calls, len(reqs))
	}
	if len(reqs[len(reqs)-1].Tools) != 0 {
		t.Error("в останньому запиті не має бути інструментів")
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
