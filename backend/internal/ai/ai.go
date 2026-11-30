// Package ai — тонкий шар над мовною моделлю. Решта коду залежить лише від інтерфейсу Client,
// тож NVIDIA NIM можна замінити на іншу модель (Groq, Ollama, Gemini) без переписування обробників.
package ai

import (
	"context"
	"encoding/json"
)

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

// Tool — інструмент, який модель може викликати під час відповіді.
type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage // JSON Schema об'єкта з аргументами
}

// ToolRunner виконує виклик інструмента й повертає текст для моделі.
// Помилка не обриває розмову: модель отримує її текст і може виправитися.
type ToolRunner func(ctx context.Context, name string, args json.RawMessage) (string, error)

// Request — один запит до моделі.
type Request struct {
	System  string    // інструкція для моделі
	History []Message // попередні репліки (від старих до нових)
	Prompt  string    // поточне питання користувача

	// Tools і RunTool задають інструменти. Клієнт сам викликає RunTool
	// стільки разів, скільки попросить модель (в межах ліміту), і повертає лише фінальний текст.
	Tools   []Tool
	RunTool ToolRunner
}

// Client — те, що потрібно решті застосунку від моделі.
type Client interface {
	Generate(ctx context.Context, req Request) (string, error)
}
