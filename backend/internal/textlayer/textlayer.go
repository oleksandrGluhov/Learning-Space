// Package textlayer відновлює текст виділення з PDF за прямокутниками: слова беруться
// з текстового шару (Poppler pdftotext) або з результатів розпізнавання (ocr_pages).
// У БД виділення зберігають лише геометрію, тож текст щоразу дістається з документа.
package textlayer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"learnin-space/internal/store"
)

// Poppler читає слова зі сторінки PDF з текстовим шаром через pdftotext.
type Poppler struct {
	pdftotext string
}

// NewPoppler створює читача. popplerDir — папка з pdftotext; порожня означає пошук у PATH.
func NewPoppler(popplerDir string) *Poppler {
	p := &Poppler{pdftotext: "pdftotext"}
	if popplerDir != "" {
		p.pdftotext = filepath.Join(popplerDir, "pdftotext")
	}
	return p
}

// Words повертає слова однієї сторінки (з 1) у порядку читання.
// Координати слів — частки ширини й висоти сторінки від лівого верхнього кута.
func (p *Poppler) Words(ctx context.Context, pdfPath string, page int) ([]store.OCRWord, error) {
	if page < 1 {
		return nil, errors.New("некоректна сторінка")
	}
	abs, err := filepath.Abs(pdfPath)
	if err != nil {
		return nil, err
	}
	n := strconv.Itoa(page)
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, p.pdftotext, "-q", "-enc", "UTF-8", "-bbox-layout", "-f", n, "-l", n, abs, "-")
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("pdftotext: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return ParseBBox(out)
}

// Теги, які цікавлять у виводі pdftotext -bbox-layout: розмір сторінки, початок рядка і слово.
var (
	tagRe  = regexp.MustCompile(`<page\b[^>]*>|<line\b[^>]*>|<word\b[^>]*>[^<]*</word>`)
	attrRe = regexp.MustCompile(`(\w+)="([^"]*)"`)
	textRe = regexp.MustCompile(`>([^<]*)</word>$`)
)

// ParseBBox розбирає вивід pdftotext -bbox-layout (одна сторінка). Слова повертаються у порядку читання,
// Line рахує рядки з 0. Якщо розмір сторінки невідомий або слова йдуть до тега page, повертається помилка.
func ParseBBox(raw []byte) ([]store.OCRWord, error) {
	var (
		words         []store.OCRWord
		width, height float64
		line          = -1
	)
	for _, tag := range tagRe.FindAll(raw, -1) {
		s := string(tag)
		switch {
		case strings.HasPrefix(s, "<page"):
			a := attrs(s)
			width, height = a["width"], a["height"]
			line = -1
		case strings.HasPrefix(s, "<line"):
			line++
		default: // <word>
			if width <= 0 || height <= 0 {
				return nil, errors.New("pdftotext: слово до розміру сторінки")
			}
			m := textRe.FindStringSubmatch(s)
			if m == nil {
				continue
			}
			a := attrs(s)
			words = append(words, store.OCRWord{
				Text: html.UnescapeString(m[1]),
				X:    a["xMin"] / width,
				Y:    a["yMin"] / height,
				W:    (a["xMax"] - a["xMin"]) / width,
				H:    (a["yMax"] - a["yMin"]) / height,
				Line: max(line, 0),
			})
		}
	}
	return words, nil
}

// attrs читає числові атрибути тега.
func attrs(tag string) map[string]float64 {
	out := map[string]float64{}
	for _, m := range attrRe.FindAllStringSubmatch(tag, -1) {
		if v, err := strconv.ParseFloat(m[2], 64); err == nil {
			out[m[1]] = v
		}
	}
	return out
}

// TextInRects повертає текст слів, центр яких потрапляє хоча б в один прямокутник.
// Слова йдуть у порядку words; між ними один пробіл.
func TextInRects(words []store.OCRWord, rects []store.Rect) string {
	var parts []string
	for _, w := range words {
		cx, cy := w.X+w.W/2, w.Y+w.H/2
		for _, r := range rects {
			if cx >= r.X && cx <= r.X+r.W && cy >= r.Y && cy <= r.Y+r.H {
				parts = append(parts, w.Text)
				break
			}
		}
	}
	return strings.Join(parts, " ")
}
