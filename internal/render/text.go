package render

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

// withFace runs fn with a face of px dots per em. A face is not safe for
// concurrent use, but the font under it is, so concurrent renders each take
// their own face. Faces are pooled by size: building one costs more than
// drawing a short line with it, and a label uses only a few sizes.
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
	pool := facePool(px)
	if pool != nil {
		if face, ok := pool.Get().(font.Face); ok {
			defer pool.Put(face)
			return fn(face)
		}
	}
	face, err := opentype.NewFace(fnt, &opentype.FaceOptions{
		Size:    px,
		DPI:     72,
		Hinting: font.HintingNone,
	})
	if err != nil {
		return err
	}
	if pool != nil {
		defer pool.Put(face)
	} else {
		defer closeFace(face)
	}
	return fn(face)
}

// maxFaceSizes caps how many face sizes are pooled, so input with thousands
// of distinct font heights cannot grow the cache without bound. Sizes past
// the cap get a face of their own on each call.
const maxFaceSizes = 256

var (
	facePools     sync.Map // math.Float64bits(px) -> *sync.Pool
	facePoolCount atomic.Int32
)

func facePool(px float64) *sync.Pool {
	key := math.Float64bits(px)
	if p, ok := facePools.Load(key); ok {
		return p.(*sync.Pool)
	}
	if facePoolCount.Load() >= maxFaceSizes {
		return nil
	}
	p, loaded := facePools.LoadOrStore(key, new(sync.Pool))
	if !loaded {
		facePoolCount.Add(1)
	}
	return p.(*sync.Pool)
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
	st, warnings := newStyle(el)
	measure := st.measure
	lines := wrapElement(el, measure)
	sprites := make([]*image.Paletted, len(lines))
	baselines := make([]int, len(lines))
	for i, line := range lines {
		img, base, err := st.raster(line)
		if err != nil {
			warnings = append(warnings, model.Warning{
				Command: el.Command, Position: el.Position, Message: "text face could not be loaded",
			})
			return warnings
		}
		sprites[i] = img
		baselines[i] = base
	}
	block, cell := composeLines(el, lines, sprites, baselines, st)
	if el.Typeset {
		placeField(dst, el, block, 0, cell.baseline)
		return warnings
	}
	placeCell(dst, el, block, cell)
	return warnings
}

// textCell is where the ZPL cell sits inside a composed text block. The block
// can be taller than the cell: accents rise above it and descenders hang below.
type textCell struct {
	top      int // block row of the cell's top edge
	height   int // cell height of every line together
	width    int
	baseline int // block row of the first line's baseline
}

// placeCell puts a ^FO text block on the label. ^FO names the top-left corner
// of the rotated cell, so ink outside the cell (an accent, a parenthesis)
// spills past the origin the way it does on a printer.
func placeCell(dst *image.Paletted, el model.Element, block *image.Paletted, cell textCell) {
	right := max(cell.width, 1) - 1
	bottom := cell.top + max(cell.height, 1) - 1
	ax, ay := 0, cell.top
	switch el.Orient {
	case model.OrientR:
		ax, ay = 0, bottom
	case model.OrientI:
		ax, ay = right, bottom
	case model.OrientB:
		ax, ay = right, cell.top
	}
	blitPivot(dst, block, el.X, el.Y, ax, ay, el.Orient, el.Reverse)
}

const defaultFontPx = 15

func wrapElement(el model.Element, measure func(string) int) []string {
	if el.Block == nil {
		return wrapPlain(el.Text)
	}
	indent := max(el.Block.HangingIndent, 0)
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
	for part := range strings.SplitSeq(text, "\n") {
		if len(out) >= maxLines {
			break
		}
		if part == "" {
			out = append(out, "")
			continue
		}
		rest := part
		for rest != "" && len(out) < maxLines {
			budget := max(width(len(out)), 1)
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

func composeLines(el model.Element, texts []string, sprites []*image.Paletted, baselines []int, st textStyle) (*image.Paletted, textCell) {
	cellH := max(st.cellH, 1)
	if len(sprites) == 0 {
		return newSprite(1, cellH), textCell{height: cellH, width: 1, baseline: cellBaseline(cellH)}
	}
	lineH := sprites[0].Bounds().Dy()
	ascent := baselines[0]
	pitch := cellH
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
		pitch = max(cellH+el.Block.LineSpacing, 1)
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
			avail = max(blockW-indent, 1)
		}
		last := i == n-1
		if justify == model.JustifyJustified && !last && el.Block != nil {
			if drawJustified(img, texts[i], x0, y, avail, st) {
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
	// Each line sprite is the face's full ascent and descent. Its baseline
	// sits ascent rows down, and cellBaseline rows below the cell top.
	top := ascent - cellBaseline(cellH)
	return img, textCell{
		top:      top,
		height:   (n-1)*pitch + cellH,
		width:    blockW,
		baseline: ascent,
	}
}

func drawJustified(dst *image.Paletted, text string, x0, y, avail int, st textStyle) bool {
	words := strings.Fields(text)
	if len(words) < 2 {
		return false
	}
	wordW := make([]int, len(words))
	sum := 0
	for i, w := range words {
		wordW[i] = st.measure(w)
		sum += wordW[i]
	}
	gaps := len(words) - 1
	spaceW := st.measure(" ")
	extra := max(avail-(sum+gaps*spaceW), 0)
	base := extra / gaps
	rem := extra % gaps
	x := x0
	for i, w := range words {
		img, _, err := st.raster(w)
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

func (st textStyle) raster(text string) (*image.Paletted, int, error) {
	if st.mono {
		return rasterMono(st.cellH, st.cellW, text)
	}
	return rasterLine(st.em, st.scaleX, text)
}

func rasterMono(cellH, cellW int, text string) (*image.Paletted, int, error) {
	if cellW < 1 {
		cellW = 1
	}
	if cellH < 1 {
		cellH = 1
	}
	rs := []rune(text)
	if len(rs) == 0 {
		return newSprite(1, cellH), 0, nil
	}
	var img *image.Paletted
	var baseline int
	err := withFace(emForCell(float64(cellH)), func(face font.Face) error {
		metrics := face.Metrics()
		ascent := metrics.Ascent.Round()
		descent := metrics.Descent.Round()
		if ascent < 1 {
			ascent = 1
		}
		if descent < 0 {
			descent = 0
		}
		height := ascent + descent
		img = newSprite(cellW*len(rs), height)
		baseline = ascent
		for i, r := range rs {
			glyph, _ := rasterFace(face, 1, string(r))
			if glyph.Bounds().Dx() > cellW {
				glyph = scaleSprite(glyph, cellW, glyph.Bounds().Dy())
			}
			// Fixed-pitch printer fonts center each glyph in its cell, so a
			// narrow I does not leave a gap after it.
			left, right := inkSpan(glyph)
			blitSprite(img, glyph, i*cellW+(cellW-(right-left))/2-left, 0)
		}
		return nil
	})
	return img, baseline, err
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

func rasterProportional(cellPx, scaleX float64, text string) (*image.Paletted, int, error) {
	return rasterLine(emForCell(cellPx), scaleX, text)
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
	width := max(advance+1, 1)
	height := ascent + descent
	if oversized(width, height) {
		panic(spriteTooLarge{width, height})
	}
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
		newW := max(int(math.Round(float64(mask.Bounds().Dx())*scaleX)), 1)
		mask = scaleSprite(mask, newW, mask.Bounds().Dy())
	}
	return mask, ascent
}

// inkSpan is the first inked column and one past the last. A sprite with
// no ink (a space) spans nothing.
func inkSpan(img *image.Paletted) (left, right int) {
	b := img.Bounds()
	left, right = b.Dx(), 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.ColorIndexAt(x, y) == pixBlack {
				left = min(left, x-b.Min.X)
				right = max(right, x-b.Min.X+1)
			}
		}
	}
	if right == 0 {
		return 0, 0
	}
	return left, right
}

func threshold(src *image.Gray) *image.Paletted {
	b := src.Bounds()
	dst := newSprite(b.Dx(), b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if src.GrayAt(x, y).Y < 128 {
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
