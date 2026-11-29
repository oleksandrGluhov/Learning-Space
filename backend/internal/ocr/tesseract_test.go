package ocr

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joho/godotenv"
)

// tsvRow збирає рядок TSV tesseract: level, page, block, par, line, word, left, top, width, height, conf, text.
func tsvRow(level, block, par, line, word int, left, top, width, height int, text string) string {
	return fmt.Sprintf("%d\t1\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t-1\t%s", level, block, par, line, word, left, top, width, height, text)
}

const tsvHeader = "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext"

func TestParseTSV(t *testing.T) {
	tsv := strings.Join([]string{
		tsvHeader,
		tsvRow(1, 0, 0, 0, 0, 0, 0, 1000, 2000, ""),
		tsvRow(4, 1, 1, 1, 0, 100, 100, 400, 50, ""),
		tsvRow(5, 1, 1, 1, 1, 100, 100, 200, 50, "Привіт"),
		tsvRow(5, 1, 1, 1, 2, 320, 100, 180, 50, "world"),
		tsvRow(4, 1, 1, 2, 0, 100, 200, 400, 50, ""),
		tsvRow(5, 1, 1, 2, 1, 100, 200, 300, 50, "next"),
		tsvRow(5, 1, 1, 3, 1, 100, 300, 50, 50, "   "),
	}, "\r\n") + "\r\n"

	words, err := parseTSV(strings.NewReader(tsv))
	if err != nil {
		t.Fatal(err)
	}
	if len(words) != 3 {
		t.Fatalf("слів %d, чекали 3: %+v", len(words), words)
	}
	if words[0].Text != "Привіт" || words[0].X != 0.1 || words[0].Y != 0.05 {
		t.Fatalf("перше слово: %+v", words[0])
	}
	if words[0].W != 0.2 || words[0].H != 0.025 {
		t.Fatalf("розмір першого слова: %+v", words[0])
	}
	for i, wantLine := range []int{0, 0, 1} {
		if words[i].Line != wantLine {
			t.Fatalf("слово %d: Line %d, чекали %d", i, words[i].Line, wantLine)
		}
	}
}

func TestParseTSVNoPageRow(t *testing.T) {
	tsv := tsvHeader + "\n" + tsvRow(5, 1, 1, 1, 1, 10, 10, 10, 10, "word") + "\n"
	if _, err := parseTSV(strings.NewReader(tsv)); err == nil {
		t.Fatal("чекали помилку без рядка рівня 1")
	}
}

func TestParseTSVNoWords(t *testing.T) {
	tsv := tsvHeader + "\n" + tsvRow(1, 0, 0, 0, 0, 0, 0, 100, 100, "") + "\n"
	words, err := parseTSV(strings.NewReader(tsv))
	if err != nil {
		t.Fatal(err)
	}
	if words == nil || len(words) != 0 {
		t.Fatalf("чекали порожній не-nil зріз, є %#v", words)
	}
}

func TestParsePageCount(t *testing.T) {
	n, err := parsePageCount("Title:          x\r\nPages:          12\r\nEncrypted:      no\r\n")
	if err != nil || n != 12 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if _, err := parsePageCount("Title: x\nEncrypted: no\n"); err == nil {
		t.Fatal("чекали помилку без рядка Pages")
	}
}

func TestMissingLangs(t *testing.T) {
	out := "List of available languages in \"C:/Program Files/Tesseract-OCR/tessdata/\" (3):\r\neng\r\nosd\r\nukr\r\n"
	if m := missingLangs(out, "ukr", "eng"); len(m) != 0 {
		t.Fatalf("відсутні мови: %v", m)
	}
	out = "List of available languages (2):\r\neng\r\nosd\r\n"
	m := missingLangs(out, "ukr", "eng")
	if len(m) != 1 || m[0] != "ukr" {
		t.Fatalf("відсутні мови: %v", m)
	}
}

func TestContainsText(t *testing.T) {
	if ok, err := containsText(strings.NewReader("\f\n \n\f")); err != nil || ok {
		t.Fatalf("лише пробіли: ok=%v err=%v", ok, err)
	}
	if ok, err := containsText(strings.NewReader("\f\n \nщ\f")); err != nil || !ok {
		t.Fatalf("з літерою: ok=%v err=%v", ok, err)
	}
}

// Інтеграційний тест справжнього движка. Єдиний тест, що викликає Check: тести api працюють із фейком.
func integrationEngine(t *testing.T) *Tesseract {
	t.Helper()
	// Load зупиняється на першому відсутньому файлі, тому шляхи завантажуємо окремо.
	_ = godotenv.Load("../../.env")
	_ = godotenv.Load("../../../.env")
	path := os.Getenv("TESSERACT_PATH")
	if path == "" {
		path = "tesseract"
	}
	e := NewTesseract(path, os.Getenv("POPPLER_PATH"))
	if err := e.Check(context.Background()); err != nil {
		t.Skipf("Tesseract/Poppler недоступні: %v", err)
	}
	return e
}

func TestTesseractIntegration(t *testing.T) {
	e := integrationEngine(t)
	dir := t.TempDir()

	textPDF := filepath.Join(dir, "text.pdf")
	writeTextPDF(t, textPDF)
	imagePDF := filepath.Join(dir, "scan.pdf")
	jpegBytes, w, h := renderToJPEG(t, e, textPDF, dir)
	writeImagePDF(t, imagePDF, jpegBytes, w, h)

	ctx := context.Background()
	info, err := e.Inspect(ctx, textPDF)
	if err != nil || info != (Info{HasText: true, PageCount: 1}) {
		t.Fatalf("текстовий PDF: %+v err=%v", info, err)
	}
	info, err = e.Inspect(ctx, imagePDF)
	if err != nil || info != (Info{HasText: false, PageCount: 1}) {
		t.Fatalf("PDF-картинка: %+v err=%v", info, err)
	}

	words, err := e.RecognizePage(ctx, imagePDF, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(words) < 2 {
		t.Fatalf("слів %d, чекали щонайменше 2: %+v", len(words), words)
	}
	quickX, yearX := -1.0, -1.0
	for _, word := range words {
		for _, v := range []float64{word.X, word.Y, word.W, word.H} {
			if v < 0 || v > 1 {
				t.Fatalf("координата поза 0..1: %+v", word)
			}
		}
		if word.W <= 0 || word.H <= 0 {
			t.Fatalf("порожній розмір слова: %+v", word)
		}
		folded := foldLookalikes(strings.ToLower(word.Text))
		if strings.Contains(folded, "quick") && quickX < 0 {
			quickX = word.X
		}
		if strings.Contains(word.Text, "2026") && yearX < 0 {
			yearX = word.X
		}
	}
	if quickX < 0 || yearX < 0 {
		t.Fatalf("не знайшли quick/2026 серед слів: %+v", words)
	}
	if quickX >= yearX {
		t.Fatalf("quick (x=%v) має бути лівіше за 2026 (x=%v)", quickX, yearX)
	}
}

// foldLookalikes замінює кириличні літери, схожі на латинські, щоб порівняння не залежало від мови, яку обрав движок.
func foldLookalikes(s string) string {
	return strings.NewReplacer("а", "a", "е", "e", "о", "o", "р", "p", "с", "c", "у", "y", "х", "x", "і", "i", "к", "k").Replace(s)
}

// buildPDF збирає PDF 1.4 з тіл об'єктів (1..n) і правильною таблицею xref.
func buildPDF(objects [][]byte) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, body := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n", i+1)
		b.Write(body)
		b.WriteString("\nendobj\n")
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return b.Bytes()
}

func streamObject(dict string, data []byte) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "<< %s /Length %d >>\nstream\n", dict, len(data))
	b.Write(data)
	b.WriteString("\nendstream")
	return b.Bytes()
}

// writeTextPDF пише PDF на одну сторінку з текстовим шаром.
func writeTextPDF(t *testing.T, path string) {
	t.Helper()
	content := []byte("BT /F1 40 Tf 40 720 Td (quick brown fox 2026) Tj ET")
	pdf := buildPDF([][]byte{
		[]byte("<< /Type /Catalog /Pages 2 0 R >>"),
		[]byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		[]byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>"),
		streamObject("", content),
		[]byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"),
	})
	if err := os.WriteFile(path, pdf, 0o644); err != nil {
		t.Fatal(err)
	}
}

// renderToJPEG малює першу сторінку pdfPath власним pdftoppm движка і повертає її як сірий JPEG.
func renderToJPEG(t *testing.T, e *Tesseract, pdfPath, dir string) ([]byte, int, int) {
	t.Helper()
	prefix := filepath.Join(dir, "render")
	cmd := exec.Command(e.pdftoppm, "-r", "150", "-gray", "-png", "-singlefile", pdfPath, prefix)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("pdftoppm: %v: %s", err, out)
	}
	f, err := os.Open(prefix + ".png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	gray := image.NewGray(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			gray.Set(x, y, img.At(x, y))
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, gray, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), b.Dx(), b.Dy()
}

// writeImagePDF пише PDF на одну сторінку, єдиний вміст якої — JPEG на всю сторінку (скан без тексту).
func writeImagePDF(t *testing.T, path string, jpegBytes []byte, w, h int) {
	t.Helper()
	dict := fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /DCTDecode", w, h)
	pdf := buildPDF([][]byte{
		[]byte("<< /Type /Catalog /Pages 2 0 R >>"),
		[]byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>"),
		[]byte("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /XObject << /Im0 5 0 R >> >> >>"),
		streamObject("", []byte("q 612 0 0 792 0 0 cm /Im0 Do Q")),
		streamObject(dict, jpegBytes),
	})
	if err := os.WriteFile(path, pdf, 0o644); err != nil {
		t.Fatal(err)
	}
}
