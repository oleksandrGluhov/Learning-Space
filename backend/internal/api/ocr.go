package api

import (
	"fmt"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"learnin-space/internal/ocr"
	"learnin-space/internal/store"
)

// startOCR запускає розпізнавання файлу без текстового шару. Відповідає одразу (202),
// саме розпізнавання йде у фоні.
func (h *Handler) startOCR(c *gin.Context) {
	if h.ocr == nil {
		fail(c, http.StatusServiceUnavailable, "розпізнавання не налаштоване")
		return
	}
	id, ok := idParam(c)
	if !ok {
		return
	}

	f, started, err := h.store.StartOCR(c.Request.Context(), id, ocr.MaxPages)
	if err != nil {
		failStore(c, err)
		return
	}
	if !started {
		switch {
		case f.HasText == nil:
			fail(c, http.StatusBadRequest, "файл завантажено до появи розпізнавання: завантажте його ще раз")
		case *f.HasText:
			fail(c, http.StatusBadRequest, "документ уже має текст, розпізнавання не потрібне")
		case f.PageCount == nil || *f.PageCount < 1 || *f.PageCount > ocr.MaxPages:
			fail(c, http.StatusBadRequest, fmt.Sprintf("розпізнавання недоступне: у документі понад %d сторінок", ocr.MaxPages))
		case f.OCRStatus != nil && *f.OCRStatus == store.OCRRunning:
			fail(c, http.StatusConflict, "файл уже розпізнається")
		case f.OCRStatus != nil && *f.OCRStatus == store.OCRDone:
			fail(c, http.StatusConflict, "файл уже розпізнано")
		default:
			fail(c, http.StatusConflict, "розпізнавання зараз недоступне")
		}
		return
	}

	err = h.ocr.Enqueue(ocr.Job{FileID: f.ID, Path: h.filePath(f), PageCount: *f.PageCount})
	if err != nil {
		if failErr := h.store.FailOCR(c.Request.Context(), f.ID, ocr.MsgQueueFull); failErr != nil {
			log.Printf("не вдалося записати помилку розпізнавання файлу %d: %v", f.ID, failErr)
		}
		fail(c, http.StatusServiceUnavailable, ocr.MsgQueueFull)
		return
	}
	c.JSON(http.StatusAccepted, f)
}
