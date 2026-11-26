// Package ai — тонкий шар над мовною моделлю. Решта коду залежить лише від інтерфейсу Client,
// тож NVIDIA NIM можна замінити на іншу модель (Groq, Ollama, Gemini) без переписування обробників.
package ai

import "context"

// Ролі повідомлень у розмові.
const (
	RoleUser  = "user"
	RoleModel = "model"
)

// Message — одне повідомлення попередньої розмови.
type Message struct {
	Role string // RoleUser або RoleModel
	Text string
}

// Request — один запит до моделі.
type Request struct {
	System  string    // інструкція для моделі
	History []Message // попередні репліки (від старих до нових)
	Prompt  string    // поточне питання користувача
}

// Client — те, що потрібно решті застосунку від моделі.
type Client interface {
	Generate(ctx context.Context, req Request) (string, error)
}
