package api

import (
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"learnin-space/internal/store"
)

const (
	pdfMagic       = "%PDF-"
	maxNameRunes   = 200
	multipartSlack = 1 << 20 // запас на службові частини multipart-запиту
)

type renameFileRequest struct {
	Name string `json:"name" binding:"required,max=200"`
}

// filePath — шлях до файлу на диску: <UploadDir>/<subject_id>/<stored_name>.
func (h *Handler) filePath(f store.File) string {
	return filepath.Join(h.cfg.UploadDir, strconv.FormatInt(f.SubjectID, 10), f.StoredName)
}

func (h *Handler) uploadFile(c *gin.Context) {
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

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.cfg.MaxUploadBytes+multipartSlack)
	header, err := c.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			fail(c, http.StatusRequestEntityTooLarge, "файл завеликий")
			return
		}
		fail(c, http.StatusBadRequest, "потрібне поле file з PDF-файлом")
		return
	}
	if header.Size > h.cfg.MaxUploadBytes {
		fail(c, http.StatusRequestEntityTooLarge, "файл завеликий")
		return
	}

	src, err := header.Open()
	if err != nil {
		failStore(c, err)
		return
	}
	defer src.Close()

	// Довіряємо вмісту, а не розширенню: PDF починається з "%PDF-".
	head := make([]byte, len(pdfMagic))
	if _, err := io.ReadFull(src, head); err != nil || string(head) != pdfMagic {
		fail(c, http.StatusBadRequest, "підтримуються лише PDF-файли")
		return
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		failStore(c, err)
		return
	}

	dir := filepath.Join(h.cfg.UploadDir, strconv.FormatInt(subjectID, 10))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		failStore(c, err)
		return
	}
	storedName := uuid.NewString() + ".pdf"
	finalPath := filepath.Join(dir, storedName)

	if err := saveAtomically(src, dir, finalPath); err != nil {
		failStore(c, err)
		return
	}

	// Перевірка тексту не повинна валити завантаження: якщо вона не вдалась,
	// файл лишається без ознаки (hasText = null) і розпізнавання для нього не пропонується.
	var hasText *bool
	var pageCount *int
	if h.ocr != nil {
		info, err := h.ocr.Inspect(c.Request.Context(), finalPath)
		if err != nil {
			log.Printf("не вдалося перевірити текст у %s: %v", storedName, err)
		} else {
			hasText, pageCount = &info.HasText, &info.PageCount
		}
	}

	// Ім'я файлу приходить від клієнта: Postgres не приймає невалідний UTF-8.
	original := filepath.Base(strings.ToValidUTF8(header.Filename, "�"))
	created, err := h.store.CreateFile(c.Request.Context(), store.File{
		SubjectID:    subjectID,
		Name:         displayName(original),
		OriginalName: truncateRunes(original, maxNameRunes),
		StoredName:   storedName,
		MimeType:     "application/pdf",
		SizeBytes:    header.Size,
		HasText:      hasText,
		PageCount:    pageCount,
	})
	if err != nil {
		// Запис у БД не створився, тож файл на диску нікому не потрібен.
		if rmErr := os.Remove(finalPath); rmErr != nil {
			log.Printf("не вдалося прибрати %s: %v", finalPath, rmErr)
		}
		failStore(c, err)
		return
	}
	c.JSON(http.StatusCreated, created)
}

// saveAtomically пише у тимчасовий файл і перейменовує його,
// щоб на диску ніколи не лишався недописаний файл під справжнім іменем.
func saveAtomically(src io.Reader, dir, finalPath string) error {
	tmp, err := os.CreateTemp(dir, "upload-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()

	if _, err := io.Copy(tmp, src); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, finalPath); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

func (h *Handler) renameFile(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req renameFileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "потрібне поле name (до 200 символів)")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		fail(c, http.StatusBadRequest, "назва не може бути порожньою")
		return
	}

	f, err := h.store.RenameFile(c.Request.Context(), id, name)
	if err != nil {
		failStore(c, err)
		return
	}
	c.JSON(http.StatusOK, f)
}

func (h *Handler) deleteFile(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	f, err := h.store.DeleteFile(c.Request.Context(), id)
	if err != nil {
		failStore(c, err)
		return
	}
	// Рядок уже видалено (разом із розпізнаним шаром, каскадом). Зупиняємо розпізнавання, якщо воно йде,
	// і лише тоді прибираємо PDF: на Windows файл, відкритий pdftoppm, не видалити.
	if h.ocr != nil {
		h.ocr.Cancel(f.ID)
	}
	if err := os.Remove(h.filePath(f)); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("не вдалося видалити %s: %v", h.filePath(f), err)
	}
	c.Status(http.StatusNoContent)
}

// fileContent віддає PDF. http.ServeContent вміє Range-запити,
// тож PDF-в'ювер може підвантажувати сторінки частинами.
func (h *Handler) fileContent(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	f, err := h.store.GetFile(c.Request.Context(), id)
	if err != nil {
		failStore(c, err)
		return
	}

	file, err := os.Open(h.filePath(f))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fail(c, http.StatusNotFound, "файл відсутній на диску")
			return
		}
		failStore(c, err)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		failStore(c, err)
		return
	}

	c.Header("Content-Type", f.MimeType)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": f.OriginalName}))
	http.ServeContent(c.Writer, c.Request, "", info.ModTime(), file)
}

// displayName робить з "Лекція 1.pdf" назву для меню: "Лекція 1".
func displayName(original string) string {
	name := strings.TrimSpace(strings.TrimSuffix(original, filepath.Ext(original)))
	if name == "" {
		name = original
	}
	return truncateRunes(name, maxNameRunes)
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}
