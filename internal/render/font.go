package render

import (
	_ "embed"
	"fmt"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

//go:embed fonts/zplstudio-condensed.ttf
var condensedTTF []byte

// ZPL Studio Condensed is Barlow Condensed Bold with advance widths taken
// from tools/fontgen/widths.csv. The ZPL height is the whole cell
// (ascent + descent), not the cap height.

var (
	fontOnce sync.Once
	embedded *opentype.Font
	embedErr error
	faceMu   sync.Mutex

	ratioOnce sync.Once
	cellPerEm = 1.0
)

func loadFont() (*opentype.Font, error) {
	fontOnce.Do(func() {
		embedded, embedErr = opentype.Parse(condensedTTF)
	})
	return embedded, embedErr
}

// cellPerEmDots is (ascent+descent) / em at any size. ZPL's height is that cell.
func cellPerEmDots() float64 {
	ratioOnce.Do(func() {
		fnt, err := loadFont()
		if err != nil {
			return
		}
		face, err := opentype.NewFace(fnt, &opentype.FaceOptions{
			Size:    100,
			DPI:     72,
			Hinting: font.HintingNone,
		})
		if err != nil {
			return
		}
		m := face.Metrics()
		cell := float64(m.Ascent.Round() + m.Descent.Round())
		if cell >= 1 {
			cellPerEm = cell / 100
		}
	})
	return cellPerEm
}

func emForCell(cell float64) float64 {
	ratio := cellPerEmDots()
	if ratio <= 0 {
		return cell
	}
	return cell / ratio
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
	cellH  int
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
	return textStyle{em: emForCell(float64(h)), scaleX: float64(w) / float64(h)}, warnings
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
