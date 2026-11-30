package api

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

const (
	maxNoteTitleRunes = 200
	maxNoteBodyRunes  = 50000
)

// cleanNote обрізає пробіли й перевіряє довжину. Повертає повідомлення про помилку українською.
func cleanNote(title, body string) (string, string, error) {
	title, body = strings.TrimSpace(title), strings.TrimSpace(body)
	if title == "" {
		return "", "", errors.New("заголовок нотатки не може бути порожнім")
	}
	if utf8.RuneCountInString(title) > maxNoteTitleRunes {
		return "", "", errors.New("заголовок нотатки не може бути довшим за 200 символів")
	}
	if body == "" {
		return "", "", errors.New("нотатка не може бути порожньою")
	}
	if utf8.RuneCountInString(body) > maxNoteBodyRunes {
		return "", "", errors.New("нотатка не може бути довшою за 50000 символів")
	}
	return title, body, nil
}

func (h *Handler) listNotes(c *gin.Context) {
	subjectID, ok := idParam(c)
	if !ok {
		return
	}
	exists, err := h.store.SubjectExists(c.Request.Context(), subjectID)
	if err != nil {
		failStore(c, err)
		return
	}
	if !exists {
		fail(c, http.StatusNotFound, "предмет не знайдено")
		return
	}
	notes, err := h.store.ListNotes(c.Request.Context(), subjectID)
	if err != nil {
		failStore(c, err)
		return
	}
	c.JSON(http.StatusOK, notes)
}

func (h *Handler) getNote(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	n, err := h.store.GetNote(c.Request.Context(), id)
	if err != nil {
		failStore(c, err)
		return
	}
	c.JSON(http.StatusOK, n)
}

func (h *Handler) deleteNote(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := h.store.DeleteNote(c.Request.Context(), id); err != nil {
		failStore(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
