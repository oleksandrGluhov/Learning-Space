package textlayer

import (
	"math"
	"testing"

	"learnin-space/internal/store"
)

// Зразок виводу pdftotext -bbox-layout: сторінка 200x100 pt, два рядки, екрановані символи.
const sample = `<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title></title></head>
<body>
<doc>
  <page width="200.000000" height="100.000000">
    <flow>
      <block xMin="20.0" yMin="10.0" xMax="120.0" yMax="50.0">
        <line xMin="20.0" yMin="10.0" xMax="120.0" yMax="20.0">
          <word xMin="20.000000" yMin="10.000000" xMax="60.000000" yMax="20.000000">Привіт</word>
          <word xMin="70.000000" yMin="10.000000" xMax="120.000000" yMax="20.000000">R&amp;D</word>
        </line>
        <line xMin="20.0" yMin="30.0" xMax="80.0" yMax="40.0">
          <word xMin="20.000000" yMin="30.000000" xMax="80.000000" yMax="40.000000">світ</word>
        </line>
      </block>
    </flow>
  </page>
</doc>
</body>
</html>`

func TestParseBBox(t *testing.T) {
	words, err := ParseBBox([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if len(words) != 3 {
		t.Fatalf("слів %d: %+v", len(words), words)
	}
	if words[1].Text != "R&D" {
		t.Errorf("сутності мають розкриватися: %q", words[1].Text)
	}
	if words[0].Line != 0 || words[1].Line != 0 || words[2].Line != 1 {
		t.Errorf("рядки: %d %d %d", words[0].Line, words[1].Line, words[2].Line)
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	w := words[0]
	if !near(w.X, 0.1) || !near(w.Y, 0.1) || !near(w.W, 0.2) || !near(w.H, 0.1) {
		t.Errorf("координати мають бути частками сторінки: %+v", w)
	}
}

func TestParseBBoxWordBeforePage(t *testing.T) {
	if _, err := ParseBBox([]byte(`<word xMin="1" yMin="1" xMax="2" yMax="2">a</word>`)); err == nil {
		t.Error("слово без розміру сторінки має давати помилку")
	}
}

func TestParseBBoxEmpty(t *testing.T) {
	words, err := ParseBBox([]byte(`<doc><page width="10" height="10"></page></doc>`))
	if err != nil || len(words) != 0 {
		t.Errorf("слів %d, помилка %v", len(words), err)
	}
}

func TestTextInRects(t *testing.T) {
	words := []store.OCRWord{
		{Text: "раз", X: 0.1, Y: 0.1, W: 0.2, H: 0.05, Line: 0},
		{Text: "два", X: 0.4, Y: 0.1, W: 0.2, H: 0.05, Line: 0},
		{Text: "три", X: 0.1, Y: 0.3, W: 0.2, H: 0.05, Line: 1},
		{Text: "чотири", X: 0.1, Y: 0.6, W: 0.2, H: 0.05, Line: 2},
	}

	// Один прямокутник на перші два рядки: слова з рядків 0 і 1, але не 2.
	got := TextInRects(words, []store.Rect{{X: 0, Y: 0.05, W: 1, H: 0.4}})
	if got != "раз два три" {
		t.Errorf("текст %q", got)
	}

	// Два окремі прямокутники: порядок слів лишається як у words.
	got = TextInRects(words, []store.Rect{{X: 0, Y: 0.55, W: 1, H: 0.2}, {X: 0.35, Y: 0, W: 0.3, H: 0.2}})
	if got != "два чотири" {
		t.Errorf("текст %q", got)
	}

	// Слово, центр якого лежить поза прямокутником, не береться, навіть якщо частково перекривається.
	got = TextInRects(words, []store.Rect{{X: 0.25, Y: 0, W: 0.1, H: 0.2}})
	if got != "" {
		t.Errorf("текст %q", got)
	}
}
