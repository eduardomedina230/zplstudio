package render

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

var (
	fontOnce sync.Once
	embedded *opentype.Font
	embedErr error
	faceMu   sync.Mutex
)

func loadFont() (*opentype.Font, error) {
	fontOnce.Do(func() {
		embedded, embedErr = opentype.Parse(goregular.TTF)
	})
	return embedded, embedErr
}

func withFace(px float64, fn func(font.Face) error) error {
	fnt, err := loadFont()
	if err != nil {
		return err
	}
	if px < 1 {
		px = 1
	}
	if px > 2000 {
		px = 2000
	}
	faceMu.Lock()
	defer faceMu.Unlock()
	face, err := opentype.NewFace(fnt, &opentype.FaceOptions{
		Size:    px,
		DPI:     72,
		Hinting: font.HintingNone,
	})
	if err != nil {
		return err
	}
	defer closeFace(face)
	return fn(face)
}

func closeFace(face font.Face) {
	if c, ok := face.(interface{ Close() error }); ok {
		_ = c.Close()
	}
}

func drawText(dst *image.Paletted, el model.Element) []model.Warning {
	if el.Text == "" {
		return nil
	}
	px := float64(el.FontHeight)
	if px < 1 {
		px = float64(defaultFontPx)
	}
	scaleX := 1.0
	if el.FontWidth > 0 && el.FontHeight > 0 {
		scaleX = float64(el.FontWidth) / float64(el.FontHeight)
	}
	var warnings []model.Warning
	if el.FontHeight > 2000 {
		warnings = append(warnings, model.Warning{
			Command:  el.Command,
			Position: el.Position,
			Message:  "font height was capped at 2000 dots",
		})
	}
	measure := func(s string) int {
		n, err := measureString(px, scaleX, s)
		if err != nil {
			return len([]rune(s)) * int(px)
		}
		return n
	}
	lines := wrapElement(el, measure)
	sprites := make([]*image.Paletted, len(lines))
	baselines := make([]int, len(lines))
	for i, line := range lines {
		img, base, err := rasterLine(px, scaleX, line)
		if err != nil {
			warnings = append(warnings, model.Warning{
				Command: el.Command, Position: el.Position, Message: "text face could not be loaded",
			})
			return warnings
		}
		sprites[i] = img
		baselines[i] = base
	}
	block, anchorY := composeLines(el, lines, sprites, baselines, measure)
	placeField(dst, el, block, 0, anchorY)
	return warnings
}

const defaultFontPx = 15

func wrapElement(el model.Element, measure func(string) int) []string {
	if el.Block == nil {
		return wrapPlain(el.Text)
	}
	indent := el.Block.HangingIndent
	if indent < 0 {
		indent = 0
	}
	width := el.Block.Width
	return Wrap(el.Text, el.Block.MaxLines, func(i int) int {
		if i == 0 {
			return width
		}
		w := width - indent
		if w < 1 {
			return 1
		}
		return w
	}, measure)
}

func wrapPlain(text string) []string {
	text = normalizeBreaks(text)
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// Wrap breaks text into at most maxLines rows. width reports the dot budget
// of each row, which lets a hanging indent narrow every row after the first.
func Wrap(text string, maxLines int, width func(line int) int, measure func(string) int) []string {
	if maxLines < 1 {
		maxLines = 1
	}
	if measure == nil {
		measure = func(s string) int { return len([]rune(s)) }
	}
	if width == nil {
		width = func(int) int { return 1 << 20 }
	}
	text = normalizeBreaks(text)
	var out []string
	for _, part := range strings.Split(text, "\n") {
		if len(out) >= maxLines {
			break
		}
		if part == "" {
			out = append(out, "")
			continue
		}
		rest := part
		for rest != "" && len(out) < maxLines {
			budget := width(len(out))
			if budget < 1 {
				budget = 1
			}
			if measure(rest) <= budget {
				out = append(out, rest)
				rest = ""
				break
			}
			prefix := fitPrefix(rest, budget, measure)
			if prefix == "" {
				rs := []rune(rest)
				prefix = string(rs[:1])
			}
			out = append(out, strings.TrimRight(prefix, " "))
			rest = rest[len(prefix):]
			rest = strings.TrimLeft(rest, " ")
		}
	}
	return out
}

func normalizeBreaks(text string) string {
	text = strings.ReplaceAll(text, `\&`, "\n")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return text
}

func fitPrefix(s string, maxWidth int, measure func(string) int) string {
	rs := []rune(s)
	if len(rs) == 0 {
		return ""
	}
	best := 1
	lo, hi := 1, len(rs)
	for lo <= hi {
		mid := (lo + hi) / 2
		if measure(string(rs[:mid])) <= maxWidth {
			best = mid
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	if best < len(rs) {
		if sp := lastSpace(rs[:best]); sp > 0 {
			return string(rs[:sp])
		}
	}
	return string(rs[:best])
}

func lastSpace(rs []rune) int {
	for i := len(rs) - 1; i > 0; i-- {
		if rs[i] == ' ' {
			return i
		}
	}
	return -1
}

type lineLayout struct {
	text     string
	img      *image.Paletted
	baseline int
}

func composeLines(el model.Element, texts []string, sprites []*image.Paletted, baselines []int, measure func(string) int) (*image.Paletted, int) {
	if len(sprites) == 0 {
		return newSprite(1, 1), 0
	}
	lineH := sprites[0].Bounds().Dy()
	pitch := lineH
	blockW := 0
	for _, s := range sprites {
		if s.Bounds().Dx() > blockW {
			blockW = s.Bounds().Dx()
		}
	}
	indent := 0
	justify := model.JustifyLeft
	if el.Block != nil {
		blockW = el.Block.Width
		indent = el.Block.HangingIndent
		justify = el.Block.Justify
		pitch = el.FontHeight + el.Block.LineSpacing
		if pitch < 1 {
			pitch = 1
		}
	}
	if blockW < 1 {
		blockW = 1
	}
	n := len(sprites)
	blockH := lineH
	if n > 1 {
		blockH = (n-1)*pitch + lineH
	}
	if blockH < 1 {
		blockH = 1
	}
	img := newSprite(blockW, blockH)
	for i := range sprites {
		y := i * pitch
		x0 := 0
		avail := blockW
		if el.Block != nil && i > 0 {
			x0 = indent
			avail = blockW - indent
			if avail < 1 {
				avail = 1
			}
		}
		last := i == n-1
		if justify == model.JustifyJustified && !last && el.Block != nil {
			if drawJustified(img, texts[i], x0, y, avail, float64(el.FontHeight), scaleOf(el), measure) {
				continue
			}
		}
		lw := sprites[i].Bounds().Dx()
		x := x0
		switch justify {
		case model.JustifyCenter:
			x = x0 + (avail-lw)/2
		case model.JustifyRight:
			x = x0 + avail - lw
		case model.JustifyLeft, model.JustifyJustified:
			x = x0
		default:
			x = x0
		}
		blitSprite(img, sprites[i], x, y)
	}
	anchor := 0
	if len(baselines) > 0 {
		anchor = baselines[0]
	}
	return img, anchor
}

func scaleOf(el model.Element) float64 {
	if el.FontWidth > 0 && el.FontHeight > 0 {
		return float64(el.FontWidth) / float64(el.FontHeight)
	}
	return 1
}

func drawJustified(dst *image.Paletted, text string, x0, y, avail int, px, scaleX float64, measure func(string) int) bool {
	words := strings.Fields(text)
	if len(words) < 2 {
		return false
	}
	wordW := make([]int, len(words))
	sum := 0
	for i, w := range words {
		wordW[i] = measure(w)
		sum += wordW[i]
	}
	gaps := len(words) - 1
	spaceW := measure(" ")
	extra := avail - (sum + gaps*spaceW)
	if extra < 0 {
		extra = 0
	}
	base := extra / gaps
	rem := extra % gaps
	x := x0
	for i, w := range words {
		img, _, err := rasterLine(px, scaleX, w)
		if err != nil {
			return false
		}
		blitSprite(dst, img, x, y)
		if i < gaps {
			gap := spaceW + base
			if i < rem {
				gap++
			}
			x += wordW[i] + gap
		}
	}
	return true
}

func measureString(px, scaleX float64, text string) (int, error) {
	if text == "" {
		return 0, nil
	}
	var width int
	err := withFace(px, func(face font.Face) error {
		d := font.Drawer{Face: face}
		width = int(math.Round(float64(d.MeasureString(text).Round()) * scaleX))
		return nil
	})
	return width, err
}

func rasterLine(px, scaleX float64, text string) (*image.Paletted, int, error) {
	var img *image.Paletted
	var baseline int
	err := withFace(px, func(face font.Face) error {
		img, baseline = rasterFace(face, scaleX, text)
		return nil
	})
	return img, baseline, err
}

func rasterFace(face font.Face, scaleX float64, text string) (*image.Paletted, int) {
	metrics := face.Metrics()
	ascent := metrics.Ascent.Round()
	descent := metrics.Descent.Round()
	if ascent < 1 {
		ascent = 1
	}
	if descent < 0 {
		descent = 0
	}
	if text == "" {
		return newSprite(1, ascent+descent), ascent
	}
	advance := (&font.Drawer{Face: face}).MeasureString(text).Round()
	width := advance + 1
	if width < 1 {
		width = 1
	}
	height := ascent + descent
	gray := image.NewGray(image.Rect(0, 0, width, height))
	draw.Draw(gray, gray.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	d := &font.Drawer{
		Dst:  gray,
		Src:  image.NewUniform(color.Black),
		Face: face,
		Dot:  fixed.P(0, ascent),
	}
	d.DrawString(text)
	mask := threshold(gray)
	if scaleX != 1 {
		newW := int(math.Round(float64(mask.Bounds().Dx()) * scaleX))
		if newW < 1 {
			newW = 1
		}
		mask = scaleSprite(mask, newW, mask.Bounds().Dy())
	}
	return mask, ascent
}

func threshold(src *image.Gray) *image.Paletted {
	b := src.Bounds()
	dst := newSprite(b.Dx(), b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if src.GrayAt(x, y).Y < 200 {
				dst.SetColorIndex(x-b.Min.X, y-b.Min.Y, pixBlack)
			}
		}
	}
	return dst
}

func scaleSprite(src *image.Paletted, w, h int) *image.Paletted {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw == w && sh == h {
		return src
	}
	dst := newSprite(w, h)
	for y := 0; y < h; y++ {
		sy := b.Min.Y + y*sh/h
		if sy >= b.Max.Y {
			sy = b.Max.Y - 1
		}
		for x := 0; x < w; x++ {
			sx := b.Min.X + x*sw/w
			if sx >= b.Max.X {
				sx = b.Max.X - 1
			}
			dst.SetColorIndex(x, y, src.ColorIndexAt(sx, sy))
		}
	}
	return dst
}
