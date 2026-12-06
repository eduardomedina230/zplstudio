package render

import (
	"image"
	"math"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

func drawBox(dst *image.Paletted, el model.Element) {
	w, h, t := el.Width, el.Height, el.Thickness
	if t < 1 {
		t = 1
	}
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	switch {
	case w == 0 && h == 0:
		w, h = t, t
	case w == 0:
		w = t
	case h == 0:
		h = t
	}
	radius := cornerRadius(el.Rounding, w, h)
	filled := t >= w || t >= h
	innerW := w - 2*t
	innerH := h - 2*t
	innerR := max(radius-t, 0)
	if innerW <= 0 || innerH <= 0 {
		filled = true
	}
	ink := inkIndex(el.Black)
	if radius == 0 {
		// Square corners: the box is at most four bands, filled a row at a
		// time instead of testing every dot.
		ox, oy := el.X, el.Y
		if el.Typeset {
			oy -= h - 1
		}
		if filled {
			fillRect(dst, ox, oy, ox+w, oy+h, ink, el.Reverse)
			return
		}
		fillRect(dst, ox, oy, ox+w, oy+t, ink, el.Reverse)
		fillRect(dst, ox, oy+t+innerH, ox+w, oy+h, ink, el.Reverse)
		fillRect(dst, ox, oy+t, ox+t, oy+t+innerH, ink, el.Reverse)
		fillRect(dst, ox+t+innerW, oy+t, ox+w, oy+t+innerH, ink, el.Reverse)
		return
	}
	fillClipped(dst, el, w, h, func(x, y int) bool {
		if !inRound(x, y, w, h, radius) {
			return false
		}
		return filled || !inRound(x-t, y-t, innerW, innerH, innerR)
	}, ink)
}

func drawCircle(dst *image.Paletted, el model.Element) {
	d := max(el.Width, 1)
	t := max(el.Thickness, 1)
	cx := float64(d) / 2
	outer := cx
	inner := outer - float64(t)
	filled := inner <= 0
	fillClipped(dst, el, d, d, func(x, y int) bool {
		dist := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cx)
		return dist <= outer && (filled || dist >= inner)
	}, inkIndex(el.Black))
}

func drawDiagonal(dst *image.Paletted, el model.Element) {
	w := max(el.Width, 1)
	h := max(el.Height, 1)
	t := max(el.Thickness, 1)
	var x0, y0, x1, y1 float64
	if el.RightLean {
		x0, y0 = 0.5, float64(h)-0.5
		x1, y1 = float64(w)-0.5, 0.5
	} else {
		x0, y0 = 0.5, 0.5
		x1, y1 = float64(w)-0.5, float64(h)-0.5
	}
	half := float64(t) / 2
	fillClipped(dst, el, w, h, func(x, y int) bool {
		return distToSegment(float64(x)+0.5, float64(y)+0.5, x0, y0, x1, y1) <= half
	}, inkIndex(el.Black))
}

// fillClipped paints a w×h shape straight onto dst, placed the way
// placeUnrotated places a sprite. inside reports whether a shape-local pixel
// gets ink. Only pixels that land on the canvas are visited, so the cost and
// memory stay bounded by the label size whatever the shape's declared size.
// fillRect paints the canvas dots in [x0,x1)×[y0,y1) with ink, as paint
// would one at a time. The canvas holds only 0 (white) and 1 (black).
func fillRect(dst *image.Paletted, x0, y0, x1, y1 int, ink byte, reverse bool) {
	r := image.Rect(x0, y0, x1, y1).Intersect(dst.Bounds())
	if r.Empty() || ink == pixSkip || (reverse && ink != pixBlack) {
		return
	}
	var v byte = 1
	if ink == pixWhite {
		v = 0
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		start := dst.PixOffset(r.Min.X, y)
		row := dst.Pix[start : start+r.Dx()]
		if reverse {
			for i := range row {
				row[i] ^= 1
			}
			continue
		}
		for i := range row {
			row[i] = v
		}
	}
}

func fillClipped(dst *image.Paletted, el model.Element, w, h int, inside func(x, y int) bool, ink byte) {
	ox, oy := el.X, el.Y
	if el.Typeset {
		oy -= h - 1
	}
	b := dst.Bounds()
	minX, maxX := max(ox, b.Min.X), min(ox+w, b.Max.X)
	minY, maxY := max(oy, b.Min.Y), min(oy+h, b.Max.Y)
	for y := minY; y < maxY; y++ {
		for x := minX; x < maxX; x++ {
			if inside(x-ox, y-oy) {
				paint(dst, x, y, ink, el.Reverse)
			}
		}
	}
}

func drawGraphic(dst *image.Paletted, el model.Element) []model.Warning {
	if el.RowBytes <= 0 || len(el.Graphic) < el.RowBytes {
		return nil
	}
	w := el.RowBytes * 8
	h := len(el.Graphic) / el.RowBytes
	if oversized(w, h) {
		return []model.Warning{tooLarge(el, w, h)}
	}
	img := newSprite(w, h)
	for i, b := range el.Graphic[:h*el.RowBytes] {
		row := i / el.RowBytes
		col := (i % el.RowBytes) * 8
		for bit := range 8 {
			if b&(0x80>>uint(bit)) != 0 {
				img.SetColorIndex(col+bit, row, pixBlack)
			} else {
				img.SetColorIndex(col+bit, row, pixWhite)
			}
		}
	}
	placeUnrotated(dst, el, img)
	return nil
}

func cornerRadius(rounding, w, h int) int {
	if rounding <= 0 {
		return 0
	}
	limit := min(w, h) / 2
	r := int(math.Round(float64(rounding) / 8 * float64(limit)))
	if r > limit {
		return limit
	}
	return r
}

func inRound(x, y, w, h, rad int) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	px := float64(x) + 0.5
	py := float64(y) + 0.5
	if px < 0 || py < 0 || px >= float64(w) || py >= float64(h) {
		return false
	}
	if rad <= 0 {
		return true
	}
	cx, cy := px, py
	rf := float64(rad)
	if cx < rf {
		cx = rf
	}
	if cy < rf {
		cy = rf
	}
	if cx > float64(w)-rf {
		cx = float64(w) - rf
	}
	if cy > float64(h)-rf {
		cy = float64(h) - rf
	}
	dx, dy := px-cx, py-cy
	return dx*dx+dy*dy <= rf*rf
}

func distToSegment(px, py, x0, y0, x1, y1 float64) float64 {
	dx, dy := x1-x0, y1-y0
	len2 := dx*dx + dy*dy
	if len2 == 0 {
		return math.Hypot(px-x0, py-y0)
	}
	t := ((px-x0)*dx + (py-y0)*dy) / len2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(x0+t*dx), py-(y0+t*dy))
}

func inkIndex(black bool) byte {
	if black {
		return pixBlack
	}
	return pixWhite
}
