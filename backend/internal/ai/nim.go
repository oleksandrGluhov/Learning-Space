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

type nMessage struct {
	Role    string `json:"role"` // system, user або assistant
	Content string `json:"content"`
}

type nRequest struct {
	Model     string     `json:"model"`
	Messages  []nMessage `json:"messages"`
	MaxTokens int        `json:"max_tokens"`
	Stream    bool       `json:"stream"`
}

type nResponse struct {
	Choices []struct {
		Message nMessage `json:"message"`
	} `json:"choices"`
}

// Generate надсилає розмову моделі та повертає текст відповіді.
// Один запит, без повторних спроб. Якщо щось пішло не так, помилка містить
// те, що повернув сервіс (статус і тіло відповіді), без перетворень.
func (n *NIM) Generate(ctx context.Context, req Request) (string, error) {
	body, err := json.Marshal(n.buildRequest(req))
	if err != nil {
		return "", err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, n.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+n.apiKey) // ключ лише в заголовку: в URL і в логи він не потрапляє

	resp, err := n.http.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("http %d: %s", resp.StatusCode, raw)
	}

	var parsed nResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("відповідь не JSON: %w: %s", err, raw)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("у відповіді немає choices: %s", raw)
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

// buildRequest збирає розмову: інструкція, історія і поточне питання.
func (n *NIM) buildRequest(req Request) nRequest {
	msgs := make([]nMessage, 0, len(req.History)+2)
	if req.System != "" {
		msgs = append(msgs, nMessage{Role: "system", Content: req.System})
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
		msgs = append(msgs, nMessage{Role: role, Content: m.Text})
	}
	msgs = append(msgs, nMessage{Role: "user", Content: req.Prompt})

	return nRequest{Model: n.model, Messages: msgs, MaxTokens: maxTokens}
}
