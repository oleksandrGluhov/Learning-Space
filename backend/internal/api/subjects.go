package api

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"learnin-space/internal/store"
)

type createSubjectRequest struct {
	Name  string  `json:"name" binding:"required,max=100"`
	Color *string `json:"color" binding:"omitempty,max=20"`
}

type updateSubjectRequest struct {
	Name     *string `json:"name" binding:"omitempty,max=100"`
	Color    *string `json:"color" binding:"omitempty,max=20"`
	Position *int    `json:"position" binding:"omitempty,min=0"`
}

func (h *Handler) listSubjects(c *gin.Context) {
	subjects, err := h.store.ListSubjects(c.Request.Context())
	if err != nil {
		failStore(c, err)
		return
	}
	if subjects == nil {
		subjects = []store.Subject{}
	}
	c.JSON(http.StatusOK, subjects)
}

func (h *Handler) createSubject(c *gin.Context) {
	var req createSubjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "потрібне поле name (до 100 символів)")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		fail(c, http.StatusBadRequest, "назва не може бути порожньою")
		return
	}

	sub, err := h.store.CreateSubject(c.Request.Context(), name, req.Color)
	if err != nil {
		failStore(c, err)
		return
	}
	c.JSON(http.StatusCreated, sub)
}

func (h *Handler) updateSubject(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req updateSubjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "некоректне тіло запиту")
		return
	}
	patch := store.SubjectPatch{Color: req.Color, Position: req.Position}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			fail(c, http.StatusBadRequest, "назва не може бути порожньою")
			return
		}
		patch.Name = &name
	}

	sub, err := h.store.UpdateSubject(c.Request.Context(), id, patch)
	if err != nil {
		failStore(c, err)
		return
	}
	c.JSON(http.StatusOK, sub)
}

func (h *Handler) deleteSubject(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	// Id файлів беремо до видалення: після каскаду їх уже не дізнатись.
	var fileIDs []int64
	if h.ocr != nil {
		var err error
		fileIDs, err = h.store.SubjectFileIDs(c.Request.Context(), id)
		if err != nil {
			failStore(c, err)
			return
		}
	}
	if err := h.store.DeleteSubject(c.Request.Context(), id); err != nil {
		failStore(c, err)
		return
	}

	// Рядки в БД уже видалені (файли і розпізнаний шар — каскадом). Зупиняємо розпізнавання файлів предмета,
	// щоб дочірні процеси відпустили PDF, і лише тоді прибираємо папку на диску.
	// Воркер робить одне завдання за раз, тож чекає щонайбільше один із цих викликів.
	if h.ocr != nil {
		for _, fileID := range fileIDs {
			h.ocr.Cancel(fileID)
		}
	}
	dir := filepath.Join(h.cfg.UploadDir, strconv.FormatInt(id, 10))
	if err := os.RemoveAll(dir); err != nil {
		log.Printf("не вдалося видалити %s: %v", dir, err)
	}
	c.Status(http.StatusNoContent)
}
