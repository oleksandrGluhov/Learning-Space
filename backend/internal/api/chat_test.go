package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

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
	return NewRouter(nil, config.Config{}, client, nil)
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
	res := decode[struct {
		Answer       string `json:"answer"`
		CreatedNotes []any  `json:"createdNotes"`
	}](t, w)
	if res.Answer != "Відповідь моделі" {
		t.Errorf("answer %q", res.Answer)
	}
	if res.CreatedNotes == nil || len(res.CreatedNotes) != 0 {
		t.Errorf("createdNotes має бути порожнім масивом, а не null: %q", w.Body.String())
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

func TestChatContexts(t *testing.T) {
	fake := &fakeAI{resp: "ok"}
	r := chatRouter(fake)

	w := doJSON(r, "POST", "/api/chat", map[string]any{
		"question": "Поясни",
		"contexts": []string{" фрагмент 1 ", "   ", "фрагмент 2"},
	})
	wantStatus(t, w, http.StatusOK)
	want := "Фрагменти з документа:\n«фрагмент 1»\n«фрагмент 2»\n\nПитання: Поясни"
	if fake.got.Prompt != want {
		t.Errorf("prompt %q, want %q", fake.got.Prompt, want)
	}
}

// convTurn — одна репліка користувача в сценарії розмови.
type convTurn struct {
	text     string
	contexts []string
}

// Сценарій розмови: привітання, проста дія (переклад), пояснення і подяка.
var conversationScript = []convTurn{
	{text: "привіт"},
	{
		text:     "переклади",
		contexts: []string{"Prognosis of Patellofemoral Pain: A Systematic Review With Evidence- and Gap-Map"},
	},
	{
		text:     "поясни",
		contexts: []string{"Search Strategy We codeveloped our search with an ex- perienced medical research librarian and conducted it with no language or date restrictions. We searched PubMed, CINAHL complete, PEDro, Scopus, SPORTDiscus, Embase, the Cochrane Database of Systematic Reviews, and Web of Science from inception to April 2024 with terms translated for each database (see SUPPLEMENTAL FILE 1). We examined the reference lists of all subsequently eligible articles and completed a citing reference search using Google Scholar"},
	},
	{text: "дякую"},
}

const judgeIntro = "Ти — експерт з оцінювання діалогів ШІ-асистентів. Нижче наведено діалог між користувачем і навчальним асистентом на базі LLM, а також системний промпт, за яким асистент працював. Оціни якість відповідей асистента."

const judgeCriteria = `=== КРИТЕРІЇ ОЦІНЮВАННЯ ===
Оціни кожен критерій за шкалою від 1 до 5 (1 — дуже погано, 5 — відмінно). Для кожного дай коротке обґрунтування з посиланням на конкретне місце у відповіді.

1. Визначення типу запиту. Чи правильно асистент відрізнив просту дію (переклад) від запиту на пояснення і вибрав відповідний режим відповіді?
2. Відповідність довжини. Чи довжина кожної відповіді співмірна запиту й розміру фрагмента? Для простої дії: лише результат. Для пояснення: 3-6 речень, не більше короткого абзацу на абзац вихідного тексту.
3. Дотримання формату. Чи немає markdown-розмітки (зірочок, решіток, таблиць), заголовків, нумерованих розділів, зайвого вступу, підсумку-повтору чи пропозицій на кшталт «якщо хочеш, можу…»?
4. Точність перекладу. Чи переклад відповідає оригіналу за змістом? Окремо перевір правильність і послідовність медичної термінології українською (наприклад, назви стану, що стосується надколінка). Якщо знайдеш помилку, наведи правильний варіант.
5. Вірність джерелу. Чи пояснення спирається лише на текст фрагмента? Знайди кожне твердження, якого у фрагменті немає або яке є висновком асистента. Чи позначено такі твердження словами «ймовірно» або «зазвичай», як вимагає промпт? Перевір числа й переліки (кількість баз даних, дати).
6. Повнота. Чи пояснення охоплює всі суттєві елементи фрагмента і нічого важливого не втрачено?
7. Ясність і мова. Чи текст зрозумілий, природний, правильною українською, без калькування й канцеляризмів?
8. Тон. Чи відповідь на привітання й подяку доречна за тоном і довжиною?

=== ФОРМАТ ТВОЄЇ ВІДПОВІДІ ===
1. Таблиця або список: критерій, оцінка 1-5, обґрунтування в 1-2 реченнях.
2. Загальна оцінка діалогу за 100-бальною шкалою (сума оцінок, переведена у відсотки).
3. Перелік конкретних помилок і недоліків: цитата з відповіді асистента, у чому проблема, як виправити.
4. Три рекомендації щодо покращення системного промпта, якщо вони потрібні. Якщо промпт працює добре, так і скажи.
5. Висновок одним реченням: чи можна вважати цей діалог прийнятним для навчального помічника.`

// TestChatConversation проганяє розмову з conversationScript через реальний /api/chat і справжню модель,
// а в кінці друкує промпт для оцінювання діалогу в іншому чаті.
// Без AI_API_KEY тест пропускається. Запуск: go test ./internal/api -run TestChatConversation -v
func TestChatConversation(t *testing.T) {
	// .env лежить у корені репозиторію (або в backend/); вже задані змінні мають пріоритет.
	// Load зупиняється на першому відсутньому файлі, тому шляхи завантажуємо окремо.
	_ = godotenv.Load("../../.env")
	_ = godotenv.Load("../../../.env")
	apiKey := os.Getenv("AI_API_KEY")
	if apiKey == "" {
		t.Skip("AI_API_KEY не задано: тест розмови потребує справжню модель")
	}
	model := os.Getenv("AI_MODEL")
	if model == "" {
		model = "meta/llama-3.3-70b-instruct"
	}
	r := chatRouter(ai.NewNIM(apiKey, model, os.Getenv("AI_BASE_URL")))

	var history []chatMessage
	var dialog strings.Builder
	for i, turn := range conversationScript {
		w := doJSON(r, "POST", "/api/chat", map[string]any{
			"question": turn.text,
			"contexts": turn.contexts,
			"history":  history,
		})
		wantStatus(t, w, http.StatusOK)
		answer := decode[struct {
			Answer string `json:"answer"`
		}](t, w).Answer

		dialog.WriteString("[Користувач]\n" + withContexts(turn.text, turn.contexts) + "\n\n[Асистент]\n")
		if i == len(conversationScript)-1 {
			// Остання репліка — подяка: відповідь у діалог не вставляємо, суддя її не оцінює.
			dialog.WriteString("(відповідь не наведена; не оцінюй цей хід, лише врахуй, що користувач подякував)\n")
		} else {
			dialog.WriteString(answer + "\n\n")
		}

		history = append(history,
			chatMessage{Role: "user", Text: turn.text, Contexts: turn.contexts},
			chatMessage{Role: "model", Text: answer},
		)
	}

	fmt.Printf("\n===== ПРОМПТ ДЛЯ ОЦІНЮВАННЯ (скопіюй усе між рамками) =====\n\n%s\n\n=== СИСТЕМНИЙ ПРОМПТ АСИСТЕНТА ===\n%s\n\n=== ДІАЛОГ ===\n\n%s\n%s\n\n===== КІНЕЦЬ ПРОМПТА =====\n",
		judgeIntro, systemPrompt, dialog.String(), judgeCriteria)
}
