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
	placeUnrotated(dst, el, roundedBox(w, h, t, cornerRadius(el.Rounding, w, h), el.Black))
}

func drawCircle(dst *image.Paletted, el model.Element) {
	d := el.Width
	t := el.Thickness
	if d < 1 {
		d = 1
	}
	if t < 1 {
		t = 1
	}
	img := newSprite(d, d)
	ink := inkIndex(el.Black)
	cx := float64(d) / 2
	outer := cx
	inner := outer - float64(t)
	filled := inner <= 0
	for y := 0; y < d; y++ {
		for x := 0; x < d; x++ {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cx
			dist := math.Hypot(dx, dy)
			if dist <= outer && (filled || dist >= inner) {
				img.SetColorIndex(x, y, ink)
			}
		}
	}
	placeUnrotated(dst, el, img)
}

func drawDiagonal(dst *image.Paletted, el model.Element) {
	w, h, t := el.Width, el.Height, el.Thickness
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if t < 1 {
		t = 1
	}
	img := newSprite(w, h)
	ink := inkIndex(el.Black)
	var x0, y0, x1, y1 float64
	if el.RightLean {
		x0, y0 = 0.5, float64(h)-0.5
		x1, y1 = float64(w)-0.5, 0.5
	} else {
		x0, y0 = 0.5, 0.5
		x1, y1 = float64(w)-0.5, float64(h)-0.5
	}
	half := float64(t) / 2
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if distToSegment(float64(x)+0.5, float64(y)+0.5, x0, y0, x1, y1) <= half {
				img.SetColorIndex(x, y, ink)
			}
		}
	}
	placeUnrotated(dst, el, img)
}

func drawGraphic(dst *image.Paletted, el model.Element) {
	if el.RowBytes <= 0 || len(el.Graphic) < el.RowBytes {
		return
	}
	w := el.RowBytes * 8
	h := len(el.Graphic) / el.RowBytes
	if oversized(w, h) {
		return
	}
	img := newSprite(w, h)
	for i, b := range el.Graphic[:h*el.RowBytes] {
		row := i / el.RowBytes
		col := (i % el.RowBytes) * 8
		for bit := 0; bit < 8; bit++ {
			if b&(0x80>>uint(bit)) != 0 {
				img.SetColorIndex(col+bit, row, pixBlack)
			} else {
				img.SetColorIndex(col+bit, row, pixWhite)
			}
		}
	}
	placeUnrotated(dst, el, img)
}

func roundedBox(w, h, thickness, radius int, black bool) *image.Paletted {
	img := newSprite(w, h)
	ink := inkIndex(black)
	filled := thickness >= w || thickness >= h
	innerW := w - 2*thickness
	innerH := h - 2*thickness
	innerR := radius - thickness
	if innerR < 0 {
		innerR = 0
	}
	if innerW <= 0 || innerH <= 0 {
		filled = true
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !inRound(x, y, w, h, radius) {
				continue
			}
			if filled || !inRound(x-thickness, y-thickness, innerW, innerH, innerR) {
				img.SetColorIndex(x, y, ink)
			}
		}
	}
	return img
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
