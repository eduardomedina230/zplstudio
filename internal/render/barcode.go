package render

import (
	"image"
	"image/color"
	"unicode"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/qr"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

func drawBarcode(dst *image.Paletted, el model.Element) []model.Warning {
	if el.Text == "" {
		return []model.Warning{{Command: el.Command, Position: el.Position, Message: "barcode field has no data"}}
	}
	module := el.ModuleWidth
	if module < 1 {
		module = 2
	}
	bc, human, warns := encodeBarcode(el)
	if bc == nil {
		return warns
	}
	var sprite *image.Paletted
	switch el.Symbology {
	case model.SymQR:
		sprite = scaleQR(bc, module, el.Magnification)
	case model.SymCode128, model.SymCode39, model.SymEAN13:
		sprite = scaleLinear(bc, module, el.BarHeight)
		if el.Interpret {
			sprite = addInterpretation(sprite, human, module, el.InterpretAbove, el)
		}
	default:
		return append(warns, model.Warning{
			Command: el.Command, Position: el.Position, Message: "barcode symbology is not drawable",
		})
	}
	if sprite == nil {
		return warns
	}
	anchorY := 0
	if el.Typeset {
		anchorY = sprite.Bounds().Dy() - 1
	}
	placeField(dst, el, sprite, 0, anchorY)
	return warns
}

func encodeBarcode(el model.Element) (image.Image, string, []model.Warning) {
	fail := func(err error) (image.Image, string, []model.Warning) {
		return nil, "", []model.Warning{{Command: el.Command, Position: el.Position, Message: err.Error()}}
	}
	if el.Symbology == model.SymCode128 {
		values, human, err := encodeCode128(el.Text, el.Code128Mode)
		if err != nil {
			return fail(err)
		}
		var warns []model.Warning
		if el.CheckDigit {
			warns = append(warns, model.Warning{
				Command: el.Command, Position: el.Position,
				Message: "Code 128 UCC check digit is parsed and not applied",
			})
		}
		if el.Code128Mode == 'U' {
			warns = append(warns, model.Warning{
				Command: el.Command, Position: el.Position,
				Message: "Code 128 mode U is drawn as mode A, without the UCC case rules",
			})
		}
		return code128Image(values), human, warns
	}
	var bc barcode.Barcode
	var err error
	switch el.Symbology {
	case model.SymCode39:
		bc, err = code39.Encode(el.Text, el.CheckDigit, needsFullASCII(el.Text))
	case model.SymEAN13:
		bc, err = ean.Encode(el.Text)
	case model.SymQR:
		bc, err = qr.Encode(el.Text, qrLevel(el.ErrorCorrection), qr.Unicode)
	default:
		err = errUnknownSym
	}
	if err == nil && bc == nil {
		err = errString("barcode data could not be encoded")
	}
	if err != nil {
		return fail(err)
	}
	human := bc.Content()
	if human == "" {
		human = el.Text
	}
	return bc, human, nil
}

var errUnknownSym = errString("barcode symbology is not drawable")

type errString string

func (e errString) Error() string { return string(e) }

func scaleLinear(src image.Image, module, height int) *image.Paletted {
	if height < 1 {
		height = 10
	}
	if module < 1 {
		module = 1
	}
	modules := max(src.Bounds().Dx(), 1)
	// A printer starts the first bar at the field origin and prints nothing
	// for the spaces, so there is no quiet zone and no white fill: the label
	// designer leaves that room.
	body := scaleOpaque(src, modules*module, height)
	clearWhite(body)
	return body
}

// clearWhite makes white dots transparent, the way spaces print no ink.
func clearWhite(img *image.Paletted) {
	for i, pix := range img.Pix {
		if pix == pixWhite {
			img.Pix[i] = pixSkip
		}
	}
}

func scaleQR(src image.Image, module, mag int) *image.Paletted {
	if mag < 1 {
		mag = module
	}
	if mag < 1 {
		mag = 1
	}
	// As with linear symbols, the printer puts the first module on the field
	// origin and draws no quiet zone; light modules print nothing.
	modules := max(src.Bounds().Dx(), 1)
	body := scaleOpaque(src, modules*mag, modules*mag)
	clearWhite(body)
	return body
}

func addInterpretation(bar *image.Paletted, text string, module int, above bool, el model.Element) *image.Paletted {
	px := float64(module * 4)
	if px < 10 {
		px = 10
	}
	if px > 28 {
		px = 28
	}
	line, _, err := rasterProportional(px, 1, text)
	if err != nil || line == nil {
		return bar
	}
	gap := max(module, 2)
	bw, bh := bar.Bounds().Dx(), bar.Bounds().Dy()
	lw, lh := line.Bounds().Dx(), line.Bounds().Dy()
	w := max(lw, bw)
	img := newSprite(w, bh+gap+lh)
	bx := (w - bw) / 2
	tx := (w - lw) / 2
	if above {
		blitSprite(img, line, tx, 0)
		blitSprite(img, bar, bx, lh+gap)
	} else {
		blitSprite(img, bar, bx, 0)
		blitSprite(img, line, tx, bh+gap)
	}
	_ = el
	return img
}

func scaleOpaque(src image.Image, w, h int) *image.Paletted {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	dst := newSprite(w, h)
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw < 1 || sh < 1 {
		fillWhite(dst)
		return dst
	}
	for y := 0; y < h; y++ {
		sy := b.Min.Y + (y*sh)/h
		for x := 0; x < w; x++ {
			sx := b.Min.X + (x*sw)/w
			if dark(src.At(sx, sy)) {
				dst.SetColorIndex(x, y, pixBlack)
			} else {
				dst.SetColorIndex(x, y, pixWhite)
			}
		}
	}
	return dst
}

func fillWhite(img *image.Paletted) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			img.SetColorIndex(x, y, pixWhite)
		}
	}
}

func dark(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r+g+b < 0x18000
}

func qrLevel(c byte) qr.ErrorCorrectionLevel {
	switch c {
	case 'L', 'l':
		return qr.L
	case 'Q', 'q':
		return qr.Q
	case 'H', 'h':
		return qr.H
	case 'M', 'm':
		return qr.M
	default:
		return qr.M
	}
}

func needsFullASCII(s string) bool {
	for _, r := range s {
		if !code39Char(r) {
			return true
		}
	}
	return false
}

func code39Char(r rune) bool {
	if unicode.IsDigit(r) || (r >= 'A' && r <= 'Z') {
		return true
	}
	switch r {
	case ' ', '-', '.', '$', '/', '+', '%':
		return true
	default:
		return false
	}
}
