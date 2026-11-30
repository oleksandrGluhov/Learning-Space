package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"learnin-space/internal/ai"
	"learnin-space/internal/store"
)

const (
	// Стеля на весь запит до моделі.
	aiTimeout = 3 * time.Minute

	maxQuestionRunes = 2000
	maxHistoryItems  = 20
	maxHistoryRunes  = 8000

	maxContexts     = 5
	maxContextRunes = 1000
)

const systemPrompt = `Ти — помічник для навчання. Відповідай українською, чітко й по суті.
Пиши звичайним текстом без markdown-розмітки: без зірочок, решіток і таблиць; списки роби рядками з тире або цифрами.

Довжина відповіді залежить від запиту:
- Проста дія (переклад, виправлення помилок, скорочення, переформулювання, відповідь «так/ні», коротке визначення): дай лише результат. Без вступу, без пояснень, без варіантів, без приміток і без пропозицій на кшталт «якщо хочеш, можу…».
- Запит на пояснення («поясни», «чому», «як працює», «розбери», «перекажи контекст»): поясни простими словами в 3-6 реченнях суцільним текстом. Без заголовків, без нумерованих розділів, без підсумку, який повторює сказане. Довжина пояснення має бути співмірна з розміром фрагмента: на одне речення відповідай двома-трьома, на абзац не більше короткого абзацу.
- Докладну структуровану відповідь (з розділами, прикладами, кроками) давай, лише коли користувач просить «докладно», «детально», «розбери по пунктах» або тема справді складна й велика.
- Якщо не зрозуміло, який тип запиту, відповідай коротко.
Ніколи не додавай пояснень і прикладів, про які не просили. Пояснюй лише те, що є у фрагменті; власні припущення познач словами «ймовірно» або «зазвичай».`

type chatMessage struct {
	Role     string   `json:"role"`
	Text     string   `json:"text"`
	Contexts []string `json:"contexts"` // фрагменти документа, додані до репліки користувача
}

type chatRequest struct {
	Question string        `json:"question"`
	Contexts []string      `json:"contexts"`
	History  []chatMessage `json:"history"`
	FileID   *int64        `json:"fileId"` // відкритий у переглядачі файл, якщо є
}

// openContext — файл, який користувач зараз читає, і його предмет.
type openContext struct {
	file    store.File
	subject store.Subject
}

// loadOpenContext шукає відкритий файл і його предмет. Якщо файлу немає (застарілий id у браузері)
// або база недоступна, чат працює без цього контексту, тож повертає nil.
func (h *Handler) loadOpenContext(ctx context.Context, fileID *int64) *openContext {
	if h.store == nil || fileID == nil {
		return nil
	}
	f, err := h.store.GetFile(ctx, *fileID)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			log.Printf("чат: не вдалося прочитати файл %d: %v", *fileID, err)
		}
		return nil
	}
	sub, err := h.store.GetSubject(ctx, f.SubjectID)
	if err != nil {
		log.Printf("чат: не вдалося прочитати предмет %d: %v", f.SubjectID, err)
		return nil
	}
	return &openContext{file: f, subject: sub}
}

// systemFor дописує до інструкції, який файл і предмет відкриті.
func systemFor(oc *openContext) string {
	if oc == nil {
		return systemPrompt
	}
	return fmt.Sprintf("%s\n\nКористувач зараз відкрив файл «%s» (id %d) з предмета «%s».",
		systemPrompt, oc.file.Name, oc.file.ID, oc.subject.Name)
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

	oc := h.loadOpenContext(c.Request.Context(), req.FileID)
	aiReq := ai.Request{
		System:  systemFor(oc),
		History: cleanHistory(req.History),
		Prompt:  withContexts(question, req.Contexts),
	}
	// Інструменти працюють з базою; без неї (тести чату) модель відповідає без них.
	created := []store.Note{}
	var tools *chatTools
	if h.store != nil {
		tools = h.newChatTools(oc)
		aiReq.System += toolsPrompt
		aiReq.Tools = tools.defs()
		aiReq.RunTool = tools.run
	}
	answer, ok := h.generate(c, aiReq)
	if !ok {
		return
	}
	if tools != nil && tools.created != nil {
		created = tools.created
	}
	// createdNotes потрібні фронтенду, щоб оновити список нотаток.
	c.JSON(http.StatusOK, gin.H{"answer": answer, "createdNotes": created})
}

// withContexts додає до питання виділені користувачем фрагменти документа.
// Фрагментів не більше maxContexts, кожен обрізається до maxContextRunes.
func withContexts(question string, contexts []string) string {
	var parts []string
	for _, ctx := range contexts {
		ctx = strings.TrimSpace(ctx)
		if ctx == "" {
			continue
		}
		parts = append(parts, "«"+truncateRunes(ctx, maxContextRunes)+"»")
		if len(parts) == maxContexts {
			break
		}
	}
	if len(parts) == 0 {
		return question
	}
	return "Фрагменти з документа:\n" + strings.Join(parts, "\n") + "\n\nПитання: " + question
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
		if m.Role == ai.RoleUser {
			text = withContexts(text, m.Contexts)
		}
		out = append(out, ai.Message{Role: m.Role, Text: truncateRunes(text, maxHistoryRunes)})
	}
	if len(out) > maxHistoryItems {
		out = out[len(out)-maxHistoryItems:]
	}
	return out
}
