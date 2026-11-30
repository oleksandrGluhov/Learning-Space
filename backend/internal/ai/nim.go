package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	// NIMBaseURL — адреса хмарного API NVIDIA NIM (build.nvidia.com). Формат запитів сумісний з OpenAI,
	// тож через AI_BASE_URL сюди можна підставити й інший такий сервіс (Groq, локальний Ollama).
	NIMBaseURL      = "https://integrate.api.nvidia.com/v1"
	maxResponseBody = 8 << 20
	maxTokens       = 2048
	maxToolRounds   = 5 // скільки разів поспіль модель може просити інструменти за одне питання
)

// NIM — клієнт OpenAI-сумісного chat completions API (NVIDIA NIM).
type NIM struct {
	apiKey  string
	model   string
	baseURL string // у тестах підміняється на httptest-сервер
	http    *http.Client
}

// NewNIM створює клієнт. Порожній baseURL означає NIMBaseURL.
func NewNIM(apiKey, model, baseURL string) *NIM {
	if baseURL == "" {
		baseURL = NIMBaseURL
	}
	return &NIM{
		apiKey:  apiKey,
		model:   model,
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{},
	}
}

// nMessage — повідомлення в форматі API. Content — вказівник, бо в assistant-повідомленні
// з викликами інструментів поле має бути null, а не порожнім рядком.
type nMessage struct {
	Role       string      `json:"role"` // system, user, assistant або tool
	Content    *string     `json:"content"`
	ToolCalls  []nToolCall `json:"tool_calls,omitempty"`
	ToolCallID string      `json:"tool_call_id,omitempty"`
}

type nToolCall struct {
	ID       string        `json:"id"`
	Type     string        `json:"type"`
	Function nToolFunction `json:"function"`
}

type nToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // JSON-рядок
}

type nTool struct {
	Type     string      `json:"type"`
	Function nToolSchema `json:"function"`
}

type nToolSchema struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type nRequest struct {
	Model     string     `json:"model"`
	Messages  []nMessage `json:"messages"`
	MaxTokens int        `json:"max_tokens"`
	Stream    bool       `json:"stream"`
	Tools     []nTool    `json:"tools,omitempty"`
}

type nResponse struct {
	Choices []struct {
		Message nMessage `json:"message"`
	} `json:"choices"`
}

func text(s string) *string { return &s }

// content повертає текст повідомлення (null дає порожній рядок).
func (m nMessage) content() string {
	if m.Content == nil {
		return ""
	}
	return *m.Content
}

// Generate надсилає розмову моделі та повертає текст відповіді.
// Без інструментів це один запит без повторних спроб. З інструментами клієнт виконує
// виклики моделі через req.RunTool і повторює запит, але не більше maxToolRounds разів.
// Якщо щось пішло не так, помилка містить те, що повернув сервіс (статус і тіло відповіді), без перетворень.
func (n *NIM) Generate(ctx context.Context, req Request) (string, error) {
	r := n.buildRequest(req)

	for round := 0; ; round++ {
		// Після ліміту раундів інструменти не передаємо: модель мусить відповісти текстом.
		if round >= maxToolRounds {
			r.Tools = nil
		}

		msg, err := n.complete(ctx, r)
		if err != nil {
			return "", err
		}
		if len(msg.ToolCalls) == 0 || len(r.Tools) == 0 {
			return strings.TrimSpace(msg.content()), nil
		}

		r.Messages = append(r.Messages, msg)
		for _, call := range msg.ToolCalls {
			r.Messages = append(r.Messages, nMessage{
				Role:       "tool",
				ToolCallID: call.ID,
				Content:    text(runTool(ctx, req.RunTool, call.Function)),
			})
		}
	}
}

// runTool виконує один виклик. Помилка (і відсутність виконавця) стає текстом для моделі.
func runTool(ctx context.Context, run ToolRunner, f nToolFunction) string {
	if run == nil {
		return "помилка: інструменти недоступні"
	}
	args := json.RawMessage(f.Arguments)
	if len(strings.TrimSpace(f.Arguments)) == 0 {
		args = json.RawMessage("{}")
	}
	out, err := run(ctx, f.Name, args)
	if err != nil {
		return "помилка: " + err.Error()
	}
	return out
}

// complete робить один запит до /chat/completions і повертає повідомлення моделі.
func (n *NIM) complete(ctx context.Context, r nRequest) (nMessage, error) {
	body, err := json.Marshal(r)
	if err != nil {
		return nMessage{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, n.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nMessage{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+n.apiKey) // ключ лише в заголовку: в URL і в логи він не потрапляє

	resp, err := n.http.Do(httpReq)
	if err != nil {
		return nMessage{}, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return nMessage{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return nMessage{}, fmt.Errorf("http %d: %s", resp.StatusCode, raw)
	}

	var parsed nResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nMessage{}, fmt.Errorf("відповідь не JSON: %w: %s", err, raw)
	}
	if len(parsed.Choices) == 0 {
		return nMessage{}, fmt.Errorf("у відповіді немає choices: %s", raw)
	}
	return parsed.Choices[0].Message, nil
}

// buildRequest збирає розмову: інструкція, історія і поточне питання.
func (n *NIM) buildRequest(req Request) nRequest {
	msgs := make([]nMessage, 0, len(req.History)+2)
	if req.System != "" {
		msgs = append(msgs, nMessage{Role: "system", Content: text(req.System)})
	}

	started := false
	for _, m := range req.History {
		// Розмова має починатися з репліки користувача.
		if !started && m.Role != RoleUser {
			continue
		}
		started = true
		role := "user"
		if m.Role == RoleModel {
			role = "assistant"
		}
		msgs = append(msgs, nMessage{Role: role, Content: text(m.Text)})
	}
	msgs = append(msgs, nMessage{Role: "user", Content: text(req.Prompt)})

	r := nRequest{Model: n.model, Messages: msgs, MaxTokens: maxTokens}
	for _, t := range req.Tools {
		r.Tools = append(r.Tools, nTool{Type: "function", Function: nToolSchema{
			Name: t.Name, Description: t.Description, Parameters: t.Parameters,
		}})
	}
	return r
}
