package api

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"learnin-space/internal/ai"
)

const (
	// Стеля на весь запит до моделі.
	aiTimeout = 3 * time.Minute

	maxQuestionRunes = 2000
	maxHistoryItems  = 20
	maxHistoryRunes  = 8000
)

const systemPrompt = `Ти — помічник для навчання. Відповідай українською, чітко й по суті.
Пиши звичайним текстом без markdown-розмітки: без зірочок, решіток і таблиць; списки роби рядками з тире або цифрами.`

type chatMessage struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type chatRequest struct {
	Question string        `json:"question"`
	History  []chatMessage `json:"history"`
}

func (h *Handler) chat(c *gin.Context) {
	if h.ai == nil {
		fail(c, http.StatusServiceUnavailable, "ШІ не налаштовано: задай AI_API_KEY у .env")
		return
	}

	var req chatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "потрібне поле question")
		return
	}
	question := strings.TrimSpace(req.Question)
	if question == "" || len([]rune(question)) > maxQuestionRunes {
		fail(c, http.StatusBadRequest, "питання має бути непорожнім і не довшим за 2000 символів")
		return
	}

	answer, ok := h.generate(c, ai.Request{
		System:  systemPrompt,
		History: cleanHistory(req.History),
		Prompt:  question,
	})
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"answer": answer})
}

// generate викликає модель. Якщо вона повернула помилку, віддаємо її як є.
func (h *Handler) generate(c *gin.Context, req ai.Request) (string, bool) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), aiTimeout)
	defer cancel()

	text, err := h.ai.Generate(ctx, req)
	if err != nil {
		log.Printf("ШІ: %v", err)
		fail(c, http.StatusBadGateway, err.Error())
		return "", false
	}
	return text, true
}

// cleanHistory прибирає з історії від клієнта все зайве: невідомі ролі, порожні репліки,
// надто довгі тексти, і лишає тільки останні maxHistoryItems.
func cleanHistory(in []chatMessage) []ai.Message {
	out := make([]ai.Message, 0, len(in))
	for _, m := range in {
		text := strings.TrimSpace(m.Text)
		if text == "" || (m.Role != ai.RoleUser && m.Role != ai.RoleModel) {
			continue
		}
		out = append(out, ai.Message{Role: m.Role, Text: truncateRunes(text, maxHistoryRunes)})
	}
	if len(out) > maxHistoryItems {
		out = out[len(out)-maxHistoryItems:]
	}
	return out
}
