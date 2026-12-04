package render

import (
	"encoding/csv"
	"math"
	"os"
	"strconv"
	"testing"
	"unicode/utf8"
)

func TestFont0(t *testing.T) {
	widths := loadWidths(t)
	for _, sample := range []string{"M", "HI", "Width", "José"} {
		assertAdvance(t, "0", 100, 100, sample, sumWidths(t, widths, sample))
	}
	// A shorter cell keeps the same aspect, so the advance scales with the height.
	assertAdvance(t, "0", 50, 50, "M", sumWidths(t, widths, "M")*0.5)
	assertAdvance(t, "0", 100, 50, "M", sumWidths(t, widths, "M")*0.5)
}

func TestFontAt(t *testing.T) {
	widths := loadWidths(t)
	assertAdvance(t, "@", 100, 100, "M", sumWidths(t, widths, "M"))
	assertAdvance(t, "@", 80, 80, "¿Ñ?", sumWidths(t, widths, "¿Ñ?")*0.8)
}

func TestFontA(t *testing.T) {
	assertAdvance(t, "A", 9, 5, "HI", 10)
	assertAdvance(t, "A", 18, 10, "HELLO", 50)
	// 20 and 12 snap to the nearest multiple of 9×5, which is 18×10.
	assertAdvance(t, "A", 20, 12, "HI", 20)
}

func TestFontB(t *testing.T) {
	assertAdvance(t, "B", 11, 7, "HI", 14)
	assertAdvance(t, "B", 22, 14, "ZPL", 42)
}

func TestFontC(t *testing.T) {
	assertAdvance(t, "C", 18, 10, "HI", 20)
	assertAdvance(t, "C", 36, 20, "OK", 40)
}

func TestFontD(t *testing.T) {
	assertAdvance(t, "D", 18, 10, "HI", 20)
	assertAdvance(t, "D", 36, 20, "OK", 40)
}

func TestFontE(t *testing.T) {
	assertAdvance(t, "E", 28, 15, "HI", 30)
	assertAdvance(t, "E", 56, 30, "AB", 60)
}

func TestFontF(t *testing.T) {
	assertAdvance(t, "F", 26, 13, "HI", 26)
	assertAdvance(t, "F", 52, 26, "AB", 52)
}

func TestFontG(t *testing.T) {
	assertAdvance(t, "G", 60, 40, "HI", 80)
	assertAdvance(t, "G", 120, 80, "Z", 80)
}

func TestFontH(t *testing.T) {
	assertAdvance(t, "H", 21, 13, "HI", 26)
	assertAdvance(t, "H", 42, 26, "AB", 52)
}

func assertAdvance(t *testing.T, id string, h, w int, text string, want float64) {
	t.Helper()
	got, err := TextWidth(id, h, w, text)
	if err != nil {
		t.Fatal(err)
	}
	if want <= 0 {
		t.Fatalf("want must be positive, got target %v", want)
	}
	if math.Abs(float64(got)-want)/want > 0.02 {
		t.Fatalf("font %s %q at %dx%d: advance %d, want %.2f (±2%%)", id, text, h, w, got, want)
	}
}

func sumWidths(t *testing.T, widths map[rune]float64, text string) float64 {
	t.Helper()
	var sum float64
	for _, r := range text {
		w, ok := widths[r]
		if !ok {
			t.Fatalf("widths.csv has no entry for %q", r)
		}
		sum += w
	}
	return sum
}

func loadWidths(t *testing.T) map[rune]float64 {
	t.Helper()
	f, err := os.Open("../../tools/fontgen/widths.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comment = '#'
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[rune]float64, len(rows))
	for _, row := range rows {
		if len(row) < 2 || row[0] == "character" {
			continue
		}
		if utf8.RuneCountInString(row[0]) != 1 {
			t.Fatalf("width row %q is not one character", row[0])
		}
		ch, _ := utf8.DecodeRuneInString(row[0])
		n, err := strconv.ParseFloat(row[1], 64)
		if err != nil {
			t.Fatal(err)
		}
		out[ch] = n
	}
	return out
}
