package render

import (
	_ "embed"
	"fmt"
	"math"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

//go:embed fonts/zplstudio-condensed.ttf
var condensedTTF []byte

// ZPL Studio Condensed is Barlow Condensed Bold with advance widths taken
// from tools/fontgen/widths.csv.
//
// A ZPL font height is the character cell. On a Zebra, font 0 capitals fill
// about 72% of it and their tops sit on the field origin, so the face is
// scaled by cap height and the baseline sits capPerCell of the way down the
// cell. Accents and parentheses may print a little above the origin.
const capPerCell = 0.72

var (
	fontOnce sync.Once
	embedded *opentype.Font
	embedErr error
	faceMu   sync.Mutex

	ratioOnce sync.Once
	capPerEm  = 0.7
)

func loadFont() (*opentype.Font, error) {
	fontOnce.Do(func() {
		embedded, embedErr = opentype.Parse(condensedTTF)
	})
	return embedded, embedErr
}

// capHeightPerEm is the face's cap height as a share of its em.
func capHeightPerEm() float64 {
	ratioOnce.Do(func() {
		fnt, err := loadFont()
		if err != nil {
			return
		}
		face, err := opentype.NewFace(fnt, &opentype.FaceOptions{
			Size:    1000,
			DPI:     72,
			Hinting: font.HintingNone,
		})
		if err != nil {
			return
		}
		defer closeFace(face)
		if c := float64(face.Metrics().CapHeight) / 64 / 1000; c > 0 {
			capPerEm = c
		}
	})
	return capPerEm
}

// emForCell is the em size, in dots, that fills a ZPL cell of that height.
func emForCell(cell float64) float64 {
	return cell * capPerCell / capHeightPerEm()
}

// cellBaseline is the distance from the top of a ZPL cell to its baseline.
func cellBaseline(cell int) int {
	return int(math.Round(float64(cell) * capPerCell))
}

// bitmap cell sizes from the ZPL programming guide, height × width in dots.
// Font C uses the same 18×10 matrix as font D.
var bitmapFonts = map[string]struct{ h, w int }{
	"A": {9, 5},
	"B": {11, 7},
	"C": {18, 10},
	"D": {18, 10},
	"E": {28, 15},
	"F": {26, 13},
	"G": {60, 40},
	"H": {21, 13},
}

func snapMultiple(requested, base int) int {
	if base < 1 {
		base = 1
	}
	if requested < 1 {
		requested = base
	}
	mag := int(float64(requested)/float64(base) + 0.5)
	if mag < 1 {
		mag = 1
	}
	return mag * base
}

type textStyle struct {
	em     float64
	scaleX float64
	mono   bool
	cellW  int
	// cellH is the ZPL cell height in dots, for every font.
	cellH int
}

func newStyle(el model.Element) (textStyle, []model.Warning) {
	var warnings []model.Warning
	h := el.FontHeight
	if h < 1 {
		h = defaultFontPx
	}
	if h > 2000 {
		warnings = append(warnings, model.Warning{
			Command:  el.Command,
			Position: el.Position,
			Message:  "font height was capped at 2000 dots",
		})
		h = 2000
	}
	w := el.FontWidth
	if w < 1 {
		w = h
	}
	id := el.FontID
	if id == "" {
		id = "0"
	}
	if base, ok := bitmapFonts[id]; ok {
		return textStyle{
			mono:  true,
			cellH: snapMultiple(h, base.h),
			cellW: snapMultiple(w, base.w),
		}, warnings
	}
	if id != "0" && id != "@" {
		warnings = append(warnings, model.Warning{
			Command:  el.Command,
			Position: el.Position,
			Message:  fmt.Sprintf("font %s uses font 0 metrics", id),
		})
	}
	return textStyle{em: emForCell(float64(h)), scaleX: float64(w) / float64(h), cellH: h}, warnings
}

func (st textStyle) measure(text string) int {
	if text == "" {
		return 0
	}
	if st.mono {
		return len([]rune(text)) * st.cellW
	}
	n, err := measureString(st.em, st.scaleX, text)
	if err != nil {
		return len([]rune(text))
	}
	return n
}

// TextWidth is the advance, in dots, of text in the given ZPL font.
// height and width are the ^A / ^CF cell size. Bitmap fonts snap to an
// integer multiple of their base cell; font 0 and ^A@ stay proportional.
func TextWidth(fontID string, height, width int, text string) (int, error) {
	st, _ := newStyle(model.Element{FontID: fontID, FontHeight: height, FontWidth: width})
	if st.mono {
		return st.measure(text), nil
	}
	return measureString(st.em, st.scaleX, text)
}
