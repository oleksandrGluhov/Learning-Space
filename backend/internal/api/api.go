// Package api містить HTTP-роутер (Gin) і обробники запитів.
package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"learnin-space/internal/ai"
	"learnin-space/internal/config"
	"learnin-space/internal/ocr"
	"learnin-space/internal/store"
	"learnin-space/internal/textlayer"
)

type Handler struct {
	store *store.Store
	cfg   config.Config
	ai    ai.Client   // nil, якщо AI_API_KEY не задано
	ocr   *ocr.Worker // nil вимикає розпізнавання
	pdf   pdfWords    // текст зі сторінок PDF для інструментів ШІ
}

// NewRouter збирає всі маршрути. aiClient і ocrWorker можуть бути nil: без aiClient ендпоінти ШІ
// відповідають 503; без ocrWorker завантажені файли не перевіряються на текст,
// а POST /api/files/:id/ocr відповідає 503.
func NewRouter(s *store.Store, cfg config.Config, aiClient ai.Client, ocrWorker *ocr.Worker) *gin.Engine {
	h := &Handler{store: s, cfg: cfg, ai: aiClient, ocr: ocrWorker, pdf: textlayer.NewPoppler(cfg.PopplerPath)}
	return h.routes()
}

// routes — єдине місце, де реєструються маршрути.
func (h *Handler) routes() *gin.Engine {
	r := gin.Default() // з коробки: логування запитів і recover від паніки
	r.MaxMultipartMemory = 8 << 20

	api := r.Group("/api")
	{
		api.GET("/health", h.health)

		api.GET("/subjects", h.listSubjects)
		api.POST("/subjects", h.createSubject)
		api.PATCH("/subjects/:id", h.updateSubject)
		api.DELETE("/subjects/:id", h.deleteSubject)
		api.POST("/subjects/:id/files", h.uploadFile)

		api.PATCH("/files/:id", h.renameFile)
		api.DELETE("/files/:id", h.deleteFile)
		api.GET("/files/:id/content", h.fileContent)
		api.GET("/files/:id/highlights", h.listHighlights)
		api.POST("/files/:id/highlights", h.createHighlight)
		api.POST("/files/:id/ocr", h.startOCR)

		api.DELETE("/highlights/:id", h.deleteHighlight)

		api.GET("/subjects/:id/notes", h.listNotes)
		api.GET("/notes/:id", h.getNote)
		api.DELETE("/notes/:id", h.deleteNote)

		api.POST("/chat", h.chat)
	}
	return r
}

func (h *Handler) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	if err := h.store.Ping(ctx); err != nil {
		log.Printf("health: база недоступна: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "degraded", "db": "down"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "db": "up"})
}

// fail відповідає помилкою в єдиному форматі {"error": "..."}.
func fail(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}

// failStore перетворює помилки store на HTTP-статуси.
func failStore(c *gin.Context, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		fail(c, http.StatusNotFound, "не знайдено")
	case errors.Is(err, store.ErrConflict):
		fail(c, http.StatusConflict, "запис із такою назвою вже існує")
	default:
		log.Printf("%s %s: %v", c.Request.Method, c.Request.URL.Path, err)
		fail(c, http.StatusInternalServerError, "внутрішня помилка сервера")
	}
}

// idParam читає :id зі шляху; при помилці вже відповідає 400.
func idParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, http.StatusBadRequest, "некоректний id")
		return 0, false
	}
	return id, true
}
