// Package render draws labels onto 1-bit images and PDF pages.
package render

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

const (
	maxSide   = 12000
	maxPixels = 40_000_000

	pixSkip  byte = 0
	pixBlack byte = 1
	pixWhite byte = 2
)

var (
	// ErrDPMM is returned when the density is not 6, 8, 12 or 24.
	ErrDPMM = errors.New("unsupported dpmm")
	// ErrSize is returned when a label is empty, negative, or larger than the safety cap.
	ErrSize = errors.New("label size is out of range")
	// ErrTimeout is returned when the context is canceled while drawing.
	ErrTimeout = errors.New("render timed out")
)

// Options selects the output grid. Zero WidthInch or HeightInch means
// "use ^PW/^LL, otherwise 4×6 inches".
type Options struct {
	DPMM       int
	WidthInch  float64
	HeightInch float64
	// MaxTotalPixels caps the summed canvas area of every label in one call,
	// which bounds memory for a batch. Zero means no cap beyond the per-label one.
	MaxTotalPixels int
}

// DPI returns the nominal dots-per-inch for a ZPL dpmm value.
func DPI(dpmm int) (int, bool) {
	switch dpmm {
	case 6:
		return 152, true
	case 8:
		return 203, true
	case 12:
		return 300, true
	case 24:
		return 600, true
	default:
		return 0, false
	}
}

// Render draws each label. The same input and options produce the same pixels.
func Render(ctx context.Context, labels []model.Label, opt Options) ([]*image.Paletted, []model.Warning, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, ErrTimeout
	}
	if opt.DPMM == 0 {
		opt.DPMM = 8
	}
	if opt.MaxTotalPixels > 0 {
		total := 0
		for _, label := range labels {
			w, h, err := labelPixels(label, opt)
			if err != nil {
				return nil, nil, err
			}
			total += w * h
			if total > opt.MaxTotalPixels {
				return nil, nil, fmt.Errorf("%w: the labels add up to more than %d dots", ErrSize, opt.MaxTotalPixels)
			}
		}
	}
	var warnings []model.Warning
	out := make([]*image.Paletted, 0, len(labels))
	for _, label := range labels {
		if err := ctx.Err(); err != nil {
			return nil, warnings, ErrTimeout
		}
		img, warns, err := renderLabel(ctx, label, opt)
		warnings = append(warnings, warns...)
		if err != nil {
			return nil, warnings, err
		}
		out = append(out, img)
	}
	return out, warnings, nil
}

func renderLabel(ctx context.Context, label model.Label, opt Options) (*image.Paletted, []model.Warning, error) {
	w, h, err := labelPixels(label, opt)
	if err != nil {
		return nil, nil, err
	}
	canvas := newCanvas(w, h)
	var warnings []model.Warning
	for _, el := range label.Elements {
		if err := ctx.Err(); err != nil {
			return nil, warnings, ErrTimeout
		}
		warnings = append(warnings, drawElement(canvas, el)...)
	}
	return canvas, warnings, nil
}

// drawElement draws one element. A sprite that would exceed the size cap
// aborts only this element, which is reported as a warning.
func drawElement(canvas *image.Paletted, el model.Element) (warnings []model.Warning) {
	defer func() {
		if rec := recover(); rec != nil {
			big, ok := rec.(spriteTooLarge)
			if !ok {
				panic(rec)
			}
			warnings = append(warnings, tooLarge(el, big.w, big.h))
		}
	}()
	switch el.Kind {
	case model.KindText:
		return drawText(canvas, el)
	case model.KindBox:
		drawBox(canvas, el)
	case model.KindCircle:
		drawCircle(canvas, el)
	case model.KindDiagonal:
		drawDiagonal(canvas, el)
	case model.KindBarcode:
		return drawBarcode(canvas, el)
	case model.KindGraphic:
		return drawGraphic(canvas, el)
	default:
		return []model.Warning{{
			Command:  el.Command,
			Position: el.Position,
			Message:  "element kind is not drawable",
		}}
	}
	return nil
}

// spriteTooLarge is the panic value newSprite uses to refuse an allocation
// past the size cap. drawElement recovers it; nothing else should.
type spriteTooLarge struct{ w, h int }

func tooLarge(el model.Element, w, h int) model.Warning {
	return model.Warning{
		Command:  el.Command,
		Position: el.Position,
		Message:  fmt.Sprintf("field is %dx%d dots, larger than the render limit, and was skipped", w, h),
	}
}

func labelPixels(label model.Label, opt Options) (int, int, error) {
	if opt.WidthInch < 0 || opt.HeightInch < 0 || math.IsNaN(opt.WidthInch) || math.IsNaN(opt.HeightInch) {
		return 0, 0, fmt.Errorf("%w: width and height must be positive", ErrSize)
	}
	dpi, ok := DPI(opt.DPMM)
	if !ok {
		return 0, 0, fmt.Errorf("%w: %d", ErrDPMM, opt.DPMM)
	}
	w := dots(opt.WidthInch, dpi, label.PrintWidth, 4)
	h := dots(opt.HeightInch, dpi, label.LabelLength, 6)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w > maxSide || h > maxSide || w*h > maxPixels {
		return 0, 0, fmt.Errorf("%w: %dx%d dots", ErrSize, w, h)
	}
	return w, h, nil
}

func dots(inches float64, dpi, fromZPL, defaultInches int) int {
	if inches > 0 {
		return int(math.Round(inches * float64(dpi)))
	}
	if fromZPL > 0 {
		return fromZPL
	}
	return defaultInches * dpi
}

var monoPalette = color.Palette{color.White, color.Black}

var spritePalette = color.Palette{
	color.NRGBA{A: 0},
	color.Black,
	color.White,
}

func newCanvas(w, h int) *image.Paletted {
	return image.NewPaletted(image.Rect(0, 0, w, h), monoPalette)
}

// newSprite allocates a w×h scratch image. It panics with spriteTooLarge
// when the size is past the cap, so it must run under drawElement.
func newSprite(w, h int) *image.Paletted {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if oversized(w, h) {
		panic(spriteTooLarge{w, h})
	}
	return image.NewPaletted(image.Rect(0, 0, w, h), spritePalette)
}

func blitToCanvas(dst, src *image.Paletted, ox, oy int, reverse bool) {
	b := src.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			paint(dst, ox+x-b.Min.X, oy+y-b.Min.Y, src.ColorIndexAt(x, y), reverse)
		}
	}
}

func blitSprite(dst, src *image.Paletted, ox, oy int) {
	db := dst.Bounds()
	sb := src.Bounds()
	for y := sb.Min.Y; y < sb.Max.Y; y++ {
		for x := sb.Min.X; x < sb.Max.X; x++ {
			pix := src.ColorIndexAt(x, y)
			if pix == pixSkip {
				continue
			}
			dx := ox + x - sb.Min.X
			dy := oy + y - sb.Min.Y
			if dx < db.Min.X || dy < db.Min.Y || dx >= db.Max.X || dy >= db.Max.Y {
				continue
			}
			dst.SetColorIndex(dx, dy, pix)
		}
	}
}

func paint(dst *image.Paletted, x, y int, pix byte, reverse bool) {
	if pix == pixSkip {
		return
	}
	b := dst.Bounds()
	if x < b.Min.X || y < b.Min.Y || x >= b.Max.X || y >= b.Max.Y {
		return
	}
	if reverse {
		// Reverse print flips only the dots the field prints. Its white
		// pixels (bar spaces, quiet zones, 0 bits of ^GF) print nothing,
		// so they leave the label as it is.
		if pix != pixBlack {
			return
		}
		if dst.ColorIndexAt(x, y) == 0 {
			dst.SetColorIndex(x, y, 1)
		} else {
			dst.SetColorIndex(x, y, 0)
		}
		return
	}
	if pix == pixWhite {
		dst.SetColorIndex(x, y, 0)
		return
	}
	dst.SetColorIndex(x, y, 1)
}

func placeUnrotated(dst *image.Paletted, el model.Element, src *image.Paletted) {
	x, y := el.X, el.Y
	h := src.Bounds().Dy()
	if el.Typeset && h > 0 {
		y -= h - 1
	}
	blitToCanvas(dst, src, x, y, el.Reverse)
}

func placeField(dst *image.Paletted, el model.Element, src *image.Paletted, anchorX, anchorY int) {
	if el.Typeset {
		blitPivot(dst, src, el.X, el.Y, anchorX, anchorY, el.Orient, el.Reverse)
		return
	}
	turned := rotateSprite(src, el.Orient)
	blitToCanvas(dst, turned, el.X, el.Y, el.Reverse)
}

func blitPivot(dst, src *image.Paletted, ox, oy, ax, ay int, orient model.Orientation, reverse bool) {
	b := src.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			rx, ry := rotatePoint(x-ax, y-ay, orient)
			paint(dst, ox+rx, oy+ry, src.ColorIndexAt(x, y), reverse)
		}
	}
}

func rotatePoint(dx, dy int, o model.Orientation) (int, int) {
	switch o {
	case model.OrientN:
		return dx, dy
	case model.OrientR:
		return -dy, dx
	case model.OrientI:
		return -dx, -dy
	case model.OrientB:
		return dy, -dx
	default:
		return dx, dy
	}
}

func rotateSprite(src *image.Paletted, o model.Orientation) *image.Paletted {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	switch o {
	case model.OrientN:
		return src
	case model.OrientI:
		dst := newSprite(w, h)
		for y := range h {
			for x := range w {
				dst.SetColorIndex(w-1-x, h-1-y, src.ColorIndexAt(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case model.OrientR:
		dst := newSprite(h, w)
		for y := range h {
			for x := range w {
				dst.SetColorIndex(h-1-y, x, src.ColorIndexAt(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case model.OrientB:
		dst := newSprite(h, w)
		for y := range h {
			for x := range w {
				dst.SetColorIndex(y, w-1-x, src.ColorIndexAt(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	default:
		return src
	}
}

func oversized(w, h int) bool {
	if w > maxSide || h > maxSide {
		return true
	}
	return w > 0 && h > 0 && w*h > maxPixels
}

// pngBuffers reuses the encoder's scratch buffers across labels and requests.
var pngBuffers = &pngBufferPool{}

type pngBufferPool struct{ p sync.Pool }

func (b *pngBufferPool) Get() *png.EncoderBuffer {
	if e, ok := b.p.Get().(*png.EncoderBuffer); ok {
		return e
	}
	return nil
}

func (b *pngBufferPool) Put(e *png.EncoderBuffer) { b.p.Put(e) }

// EncodePNG writes a deterministic PNG. Two-color palettes are stored as 1-bit.
func EncodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{BufferPool: pngBuffers}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
