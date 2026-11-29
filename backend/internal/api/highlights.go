package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"learnin-space/internal/store"
)

type createHighlightRequest struct {
	Page  int          `json:"page" binding:"required,min=1"`
	Color string       `json:"color" binding:"required,oneof=red orange green blue pink"`
	Rects []store.Rect `json:"rects" binding:"required,min=1,max=500,dive"`
}

func (h *Handler) listHighlights(c *gin.Context) {
	fileID, ok := idParam(c)
	if !ok {
		return
	}
	if _, err := h.store.GetFile(c.Request.Context(), fileID); err != nil {
		failStore(c, err)
		return
	}
	list, err := h.store.ListHighlights(c.Request.Context(), fileID)
	if err != nil {
		failStore(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *Handler) createHighlight(c *gin.Context) {
	fileID, ok := idParam(c)
	if !ok {
		return
	}
	var req createHighlightRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "потрібні поля page, color і rects")
		return
	}
	created, err := h.store.CreateHighlight(c.Request.Context(), store.Highlight{
		FileID: fileID,
		Page:   req.Page,
		Color:  req.Color,
		Rects:  req.Rects,
	})
	if err != nil {
		failStore(c, err)
		return
	}
	c.JSON(http.StatusCreated, created)
}

func (h *Handler) deleteHighlight(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := h.store.DeleteHighlight(c.Request.Context(), id); err != nil {
		failStore(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
