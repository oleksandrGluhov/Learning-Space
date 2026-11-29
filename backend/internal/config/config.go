// Package config читає налаштування бекенду зі змінних оточення.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL    string
	Port           string
	UploadDir      string
	MaxUploadBytes int64

	// ШІ (NVIDIA NIM або інший OpenAI-сумісний сервіс). Порожній AIAPIKey — чат вимкнений,
	// решта застосунку працює.
	AIAPIKey  string
	AIModel   string
	AIBaseURL string

	// Розпізнавання тексту: tesseract з мовами ukr і eng та Poppler (pdftoppm, pdftotext, pdfinfo) обов'язкові,
	// без них бекенд не запускається. PopplerPath — папка з трьома програмами Poppler, порожня означає PATH.
	TesseractPath string
	PopplerPath   string
}

// Load читає .env (з backend/ або з кореня репозиторію, якщо він є)
// і змінні оточення. Вже задані змінні оточення мають пріоритет над .env.
func Load() (Config, error) {
	_ = godotenv.Load(".env")
	_ = godotenv.Load("../.env")

	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Port:        getenv("PORT", "8081"),
		UploadDir:   getenv("UPLOAD_DIR", "./uploads"),
		AIAPIKey:    os.Getenv("AI_API_KEY"),
		AIModel:     getenv("AI_MODEL", "meta/llama-3.3-70b-instruct"),
		AIBaseURL:   getenv("AI_BASE_URL", "https://integrate.api.nvidia.com/v1"),

		TesseractPath: getenv("TESSERACT_PATH", "tesseract"),
		PopplerPath:   os.Getenv("POPPLER_PATH"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL не задано (скопіюй .env.example у .env)")
	}

	maxMB, err := strconv.ParseInt(getenv("MAX_UPLOAD_MB", "50"), 10, 64)
	if err != nil || maxMB <= 0 {
		return Config{}, fmt.Errorf("MAX_UPLOAD_MB має бути додатним числом")
	}
	cfg.MaxUploadBytes = maxMB << 20

	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
