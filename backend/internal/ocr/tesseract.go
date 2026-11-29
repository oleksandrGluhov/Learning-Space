package ocr

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"learnin-space/internal/store"
)

// Параметри розпізнавання. Обмеження потрібні, щоб один важкий або зловмисний PDF не зайняв машину.
const (
	renderLongSidePx = 3500 // довша сторона картинки сторінки, для A4 це близько 300 DPI
	pageTimeout      = 3 * time.Minute
	inspectTimeout   = 60 * time.Second
	toolTimeout      = 30 * time.Second
)

// Мови, без яких розпізнавання не запускається.
var requiredLangs = []string{"ukr", "eng"}

var _ Engine = (*Tesseract)(nil)

// Tesseract — справжній движок: pdfinfo і pdftotext визначають текстовий шар, pdftoppm малює сторінку,
// tesseract розпізнає її в TSV. Усі інструменти запускаються через os/exec з аргументами-слайсами,
// без оболонки і без cgo; шлях до PDF будує сервер, користувач на аргументи не впливає.
type Tesseract struct {
	tesseract string
	pdftoppm  string
	pdftotext string
	pdfinfo   string
}

// NewTesseract створює движок. popplerDir — папка з pdftoppm, pdftotext і pdfinfo;
// порожня означає, що вони шукаються у PATH. Наявність інструментів перевіряє Check.
func NewTesseract(tesseractPath, popplerDir string) *Tesseract {
	t := &Tesseract{tesseract: tesseractPath, pdftoppm: "pdftoppm", pdftotext: "pdftotext", pdfinfo: "pdfinfo"}
	if popplerDir != "" {
		t.pdftoppm = filepath.Join(popplerDir, "pdftoppm")
		t.pdftotext = filepath.Join(popplerDir, "pdftotext")
		t.pdfinfo = filepath.Join(popplerDir, "pdfinfo")
	}
	return t
}

// Check перевіряє, що всі чотири інструменти існують і що tesseract має мови ukr та eng.
// Викликається на старті: без інструментів бекенд не запускається. Знайдені повні шляхи запам'ятовуються.
func (t *Tesseract) Check(ctx context.Context) error {
	tools := []struct {
		path   *string
		name   string
		envVar string
	}{
		{&t.tesseract, "tesseract", "TESSERACT_PATH"},
		{&t.pdftoppm, "pdftoppm", "POPPLER_PATH"},
		{&t.pdftotext, "pdftotext", "POPPLER_PATH"},
		{&t.pdfinfo, "pdfinfo", "POPPLER_PATH"},
	}
	for _, tool := range tools {
		resolved, err := exec.LookPath(*tool.path)
		if err != nil {
			return fmt.Errorf("не знайдено %s (%s): встановіть його і задайте змінну %s у .env", tool.name, *tool.path, tool.envVar)
		}
		*tool.path = resolved
	}

	ctx, cancel := context.WithTimeout(ctx, toolTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, t.tesseract, "--list-langs").CombinedOutput()
	if err != nil {
		return fmt.Errorf("tesseract --list-langs: %w", err)
	}
	if missing := missingLangs(string(out), requiredLangs...); len(missing) > 0 {
		return fmt.Errorf("у tesseract немає мов: %s; покладіть <мова>.traineddata у папку tessdata або задайте TESSDATA_PREFIX",
			strings.Join(missing, ", "))
	}
	return nil
}

// Inspect рахує сторінки через pdfinfo і шукає текст через pdftotext: щойно з'являється
// перший непробільний символ, pdftotext зупиняється. Документ без жодного такого символу вважається сканом.
func (t *Tesseract) Inspect(ctx context.Context, pdfPath string) (Info, error) {
	absPath, err := filepath.Abs(pdfPath)
	if err != nil {
		return Info{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, inspectTimeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, t.pdfinfo, absPath).Output()
	if err != nil {
		return Info{}, fmt.Errorf("pdfinfo: %w", err)
	}
	pages, err := parsePageCount(string(out))
	if err != nil {
		return Info{}, err
	}

	textCtx, stopText := context.WithCancel(ctx)
	defer stopText()
	cmd := exec.CommandContext(textCtx, t.pdftotext, "-q", "-enc", "UTF-8", absPath, "-")
	stderr := &limitedWriter{}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Info{}, err
	}
	if err := cmd.Start(); err != nil {
		return Info{}, fmt.Errorf("pdftotext: %w", err)
	}
	found, readErr := containsText(stdout)
	if found || readErr != nil {
		stopText() // текст уже знайдено: решту документа читати не треба
		_ = cmd.Wait()
		if readErr != nil {
			return Info{}, fmt.Errorf("pdftotext: %w", readErr)
		}
		return Info{HasText: true, PageCount: pages}, nil
	}
	if err := cmd.Wait(); err != nil {
		return Info{}, fmt.Errorf("pdftotext: %w: %s", err, stderr.String())
	}
	return Info{HasText: false, PageCount: pages}, nil
}

// RecognizePage малює сторінку (з 1) у тимчасову картинку, розпізнає її мовами ukr+eng
// і повертає слова з координатами-частками сторінки. Картинка не переживає виклик.
func (t *Tesseract) RecognizePage(ctx context.Context, pdfPath string, page int) ([]store.OCRWord, error) {
	if page < 1 {
		return nil, errors.New("номер сторінки має бути від 1")
	}
	absPath, err := filepath.Abs(pdfPath)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, pageTimeout)
	defer cancel()

	dir, err := os.MkdirTemp("", "learnin-ocr-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	prefix := filepath.Join(dir, "page")

	render := exec.CommandContext(ctx, t.pdftoppm,
		"-f", strconv.Itoa(page), "-l", strconv.Itoa(page),
		"-singlefile", "-gray", "-png", "-scale-to", strconv.Itoa(renderLongSidePx),
		absPath, prefix)
	renderErr := &limitedWriter{}
	render.Stderr = renderErr
	if err := render.Run(); err != nil {
		return nil, fmt.Errorf("pdftoppm сторінка %d: %w: %s", page, err, renderErr.String())
	}

	recognize := exec.CommandContext(ctx, t.tesseract, prefix+".png", "stdout", "-l", "ukr+eng", "--psm", "3", "tsv")
	recognize.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
	var tsv bytes.Buffer
	recognize.Stdout = &tsv
	recognizeErr := &limitedWriter{}
	recognize.Stderr = recognizeErr
	if err := recognize.Run(); err != nil {
		return nil, fmt.Errorf("tesseract сторінка %d: %w: %s", page, err, recognizeErr.String())
	}
	words, err := parseTSV(&tsv)
	if err != nil {
		return nil, fmt.Errorf("tesseract сторінка %d: %w", page, err)
	}
	return words, nil
}

// limitedWriter зберігає не більше 4 КіБ і мовчки відкидає решту: вивід інструментів може бути величезним.
type limitedWriter struct {
	buf bytes.Buffer
}

const limitedWriterMax = 4 << 10

func (w *limitedWriter) Write(p []byte) (int, error) {
	if room := limitedWriterMax - w.buf.Len(); room > 0 {
		if len(p) < room {
			room = len(p)
		}
		w.buf.Write(p[:room])
	}
	return len(p), nil
}

func (w *limitedWriter) String() string { return strings.TrimSpace(w.buf.String()) }

// parseTSV розбирає TSV від tesseract. Рядок рівня 1 дає розмір сторінки в пікселях, рядки рівня 5 — слова.
// Слова без видимого тексту відкидаються; Line — порядковий номер рядка (блок, абзац, рядок) з 0.
func parseTSV(r io.Reader) ([]store.OCRWord, error) {
	type rawWord struct {
		text                     string
		left, top, width, height float64
		line                     int
	}
	var (
		pageW, pageH float64
		raws         []rawWord
		lines        = map[[3]int]int{}
	)

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		text := sc.Text()
		if strings.HasPrefix(text, "level") {
			continue
		}
		f := strings.SplitN(text, "\t", 12)
		if len(f) < 12 {
			continue
		}
		level, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		switch level {
		case 1:
			w, errW := strconv.ParseFloat(f[8], 64)
			h, errH := strconv.ParseFloat(f[9], 64)
			if errW == nil && errH == nil {
				pageW, pageH = w, h
			}
		case 5:
			word := strings.TrimSpace(f[11])
			if word == "" {
				continue
			}
			var nums [8]float64
			ok := true
			for i := range nums {
				v, err := strconv.ParseFloat(f[i+2], 64)
				if err != nil {
					ok = false
					break
				}
				nums[i] = v
			}
			if !ok {
				continue
			}
			key := [3]int{int(nums[0]), int(nums[1]), int(nums[2])}
			idx, seen := lines[key]
			if !seen {
				idx = len(lines)
				lines[key] = idx
			}
			raws = append(raws, rawWord{text: word, left: nums[4], top: nums[5], width: nums[6], height: nums[7], line: idx})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if pageW <= 0 || pageH <= 0 {
		return nil, errors.New("у відповіді tesseract немає розміру сторінки")
	}

	words := make([]store.OCRWord, 0, len(raws))
	for _, w := range raws {
		words = append(words, store.OCRWord{
			Text: w.text,
			X:    clamp01(w.left / pageW),
			Y:    clamp01(w.top / pageH),
			W:    clamp01(w.width / pageW),
			H:    clamp01(w.height / pageH),
			Line: w.line,
		})
	}
	return words, nil
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// parsePageCount дістає кількість сторінок з виводу pdfinfo (рядок «Pages:»).
func parsePageCount(out string) (int, error) {
	for _, line := range strings.Split(out, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "Pages:")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(rest))
		if err != nil || n < 1 {
			return 0, errors.New("pdfinfo: некоректна кількість сторінок")
		}
		return n, nil
	}
	return 0, errors.New("pdfinfo: немає рядка Pages")
}

// missingLangs повертає ті з want, яких немає у списку мов з виводу tesseract --list-langs.
func missingLangs(out string, want ...string) []string {
	have := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		have[strings.TrimSpace(line)] = true
	}
	var missing []string
	for _, lang := range want {
		if !have[lang] {
			missing = append(missing, lang)
		}
	}
	return missing
}

// containsText читає руни і повертає true на першій, що не є пробільною (розрив сторінки теж пробільний).
func containsText(r io.Reader) (bool, error) {
	br := bufio.NewReader(r)
	for {
		ch, _, err := br.ReadRune()
		if err == io.EOF {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !unicode.IsSpace(ch) {
			return true, nil
		}
	}
}
