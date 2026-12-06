package render

import (
	"bytes"
	"context"
	"image"
	"strings"
	"testing"

	"github.com/eduardomedina230/zplstudio/internal/model"
	"github.com/eduardomedina230/zplstudio/internal/parser"
)

func TestBoxBorderAndFill(t *testing.T) {
	img := mustOne(t, "^XA^PW40^LL30^FO0,0^GB20,10,1,B,0^FS^XZ")
	if !blackAt(img, 0, 0) || !blackAt(img, 19, 0) || blackAt(img, 10, 5) {
		t.Fatal("expected a hollow rectangle")
	}
	filled := mustOne(t, "^XA^PW40^LL30^FO0,0^GB20,10,10,B,0^FS^XZ")
	if !blackAt(filled, 10, 5) || !blackAt(filled, 0, 0) {
		t.Fatal("expected a filled rectangle")
	}
}

func TestReversePrintXORs(t *testing.T) {
	img := mustOne(t, "^XA^PW30^LL30^FO0,0^GB20,20,20^FS^FO2,2^FR^GB8,8,8^FS^XZ")
	if blackAt(img, 3, 3) {
		t.Fatal("reversed field should punch white out of the black box")
	}
	if !blackAt(img, 15, 15) {
		t.Fatal("area outside the reversed field should stay black")
	}
}

func TestReverseBarcodeLeavesSpacesAlone(t *testing.T) {
	normal := mustOne(t, "^XA^PW300^LL60^BY2^FO0,0^BCN,50,N^FD12345678^FS^XZ")
	reversed := mustOne(t, "^XA^PW300^LL60^BY2^FO0,0^FR^BCN,50,N^FD12345678^FS^XZ")
	if countBlack(normal) == 0 || countBlack(normal) != countBlack(reversed) {
		t.Fatalf("a reversed barcode on white should print the same bars: %d vs %d dots",
			countBlack(normal), countBlack(reversed))
	}
	// Start B begins with a 2-module bar and a 1-module space: dots 0–3 are
	// ink and dots 4–5 are not.
	if !blackAt(reversed, 0, 1) || blackAt(reversed, 4, 1) {
		t.Fatal("the reversed barcode should start at the origin and keep its spaces white")
	}
}

func TestLinearBarcodeStartsAtOriginWithoutQuietZone(t *testing.T) {
	// A printer puts the first bar on ^FO and draws no quiet zone; the spaces
	// print nothing, so a box under the symbol shows through them.
	img := mustOne(t, "^XA^PW400^LL80^BY2^FO20,0^BCN,50,N^FD12345678^FS^XZ")
	x0, _, _, _ := inkBounds(img)
	if x0 != 20 {
		t.Fatalf("first bar at x=%d, want 20", x0)
	}
	inverted := mustOne(t, "^XA^PW400^LL80^BY2^FO20,0^BCI,50,N^FD12345678^FS^XZ")
	x0, _, _, _ = inkBounds(inverted)
	if x0 != 20 {
		t.Fatalf("inverted symbol starts at x=%d, want 20", x0)
	}
	onBlack := mustOne(t, "^XA^PW400^LL80^FO0,0^GB400,80,80^FS^BY2^FO20,0^BCN,50,N^FD12345678^FS^XZ")
	if !blackAt(onBlack, 24, 10) {
		t.Fatal("a bar space must not paint white over the box underneath")
	}
}

// The usual banner idiom: draw text, then ^LRY and a filled box over it, so
// the text comes out white on black. Only fields after ^LR are reversed.
func TestLabelReverseMakesWhiteOnBlackBanner(t *testing.T) {
	img := mustOne(t, "^XA^PW40^LL20^FO0,0^GB10,10,10^FS^LRY^FO0,0^GB30,10,10^FS^XZ")
	if blackAt(img, 5, 5) {
		t.Fatal("ink under the reversed box should turn white")
	}
	if !blackAt(img, 20, 5) {
		t.Fatal("the reversed box should be black where the label was white")
	}
	if blackAt(img, 5, 15) || blackAt(img, 39, 19) {
		t.Fatal("^LR must not invert the rest of the label")
	}
}

func TestTextAndSpanishMatch(t *testing.T) {
	literal := mustPNG(t, "^XA^PW200^LL80^CI28^FO0,0^A0N,40,40^FDJosé^FS^XZ")
	hexed := mustPNG(t, "^XA^PW200^LL80^CI28^FO0,0^A0N,40,40^FH^FDJos_C3_A9^FS^XZ")
	if !bytes.Equal(literal, hexed) {
		t.Fatal("UTF-8 text and ^FH escapes should render the same pixels")
	}
	if !bytes.Contains(literal, []byte("PNG")) && literal[0] != 0x89 {
		t.Fatal("expected a png")
	}
	img := mustOne(t, "^XA^PW200^LL80^FO0,0^A0N,40,40^FDHi^FS^XZ")
	if countBlack(img) < 10 {
		t.Fatal("text did not draw")
	}
}

func TestFieldBlockWraps(t *testing.T) {
	lines := Wrap("alpha beta gamma delta", 3, func(int) int { return 12 }, func(s string) int {
		return len(s)
	})
	if len(lines) < 2 {
		t.Fatalf("lines: %#v", lines)
	}
	if strings.Contains(lines[0], "gamma") && strings.Contains(lines[0], "alpha beta gamma delta") {
		t.Fatalf("did not wrap: %#v", lines)
	}
	img := mustOne(t, "^XA^PW300^LL200^FO0,0^FB80,3,2,L,0^A0N,20,20^FDuno dos tres cuatro cinco^FS^XZ")
	if countBlack(img) < 20 {
		t.Fatal("wrapped text did not draw")
	}
}

func TestLineBreaks(t *testing.T) {
	got := Wrap(`one\&two`, 4, func(int) int { return 100 }, func(s string) int { return len(s) })
	if len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Fatalf("lines: %#v", got)
	}
}

func TestGraphicBitmap(t *testing.T) {
	img := mustOne(t, "^XA^PW16^LL8^FO0,0^GFA,8,8,1,FFFFFFFFFFFFFFFF^FS^XZ")
	if countBlack(img) != 64 {
		t.Fatalf("black pixels: %d", countBlack(img))
	}
}

func TestBarcodesDraw(t *testing.T) {
	code := mustOne(t, "^XA^PW400^LL200^FO0,0^BY2,3,40^BCN,60,Y,N,N^FD123456^FS^XZ")
	if countBlack(code) < 30 {
		t.Fatal("code 128 did not draw")
	}
	qrImg := mustOne(t, "^XA^PW300^LL300^FO0,0^BQN,2,4^FDQA,hola^FS^XZ")
	if countBlack(qrImg) < 30 {
		t.Fatal("qr did not draw")
	}
	c39 := mustOne(t, "^XA^PW400^LL160^FO0,0^B3N,N,50,Y,N^FDCODE39^FS^XZ")
	if countBlack(c39) < 20 {
		t.Fatal("code 39 did not draw")
	}
	eanImg := mustOne(t, "^XA^PW400^LL160^FO0,0^BEN,60,Y,N^FD1234567890128^FS^XZ")
	if countBlack(eanImg) < 20 {
		t.Fatal("ean-13 did not draw")
	}
}

func TestCircleAndDiagonal(t *testing.T) {
	circle := mustOne(t, "^XA^PW40^LL40^FO0,0^GC30,2,B^FS^XZ")
	if countBlack(circle) < 8 {
		t.Fatal("circle did not draw")
	}
	diag := mustOne(t, "^XA^PW40^LL40^FO0,0^GD30,30,3,B,R^FS^XZ")
	if countBlack(diag) < 8 {
		t.Fatal("diagonal did not draw")
	}
}

func TestDeterministicPNGAndBitDepth(t *testing.T) {
	a := mustPNG(t, "^XA^PW80^LL40^FO2,2^A0N,20,20^FDAb^FS^XZ")
	b := mustPNG(t, "^XA^PW80^LL40^FO2,2^A0N,20,20^FDAb^FS^XZ")
	if !bytes.Equal(a, b) {
		t.Fatal("png output changed between renders")
	}
	if a[0] != 0x89 || string(a[1:4]) != "PNG" {
		t.Fatal("missing png signature")
	}
	if a[24] != 1 || a[25] != 3 {
		t.Fatalf("want 1-bit indexed png, bit depth %d color type %d", a[24], a[25])
	}
}

func TestRequestSizeOverridesZPL(t *testing.T) {
	res := parser.Parse("^XA^PW100^LL50^XZ")
	imgs, _, err := Render(context.Background(), res.Labels, Options{DPMM: 8, WidthInch: 2, HeightInch: 1})
	if err != nil {
		t.Fatal(err)
	}
	if imgs[0].Bounds().Dx() != 2*203 || imgs[0].Bounds().Dy() != 203 {
		t.Fatalf("size: %v", imgs[0].Bounds())
	}
}

func TestBadDPMMAndTimeout(t *testing.T) {
	res := parser.Parse("^XA^XZ")
	if _, _, err := Render(context.Background(), res.Labels, Options{DPMM: 7}); err == nil {
		t.Fatal("expected dpmm error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := Render(ctx, res.Labels, Options{DPMM: 8}); err != ErrTimeout {
		t.Fatalf("timeout: %v", err)
	}
}

func TestPDFPages(t *testing.T) {
	res := parser.Parse("^XA^PW40^LL20^FO0,0^GB10,10,10^FS^XZ^XA^PW40^LL20^FDX^FS^XZ")
	imgs, _, err := Render(context.Background(), res.Labels, Options{DPMM: 8})
	if err != nil {
		t.Fatal(err)
	}
	pages := make([]image.Image, len(imgs))
	for i := range imgs {
		pages[i] = imgs[i]
	}
	pdf, err := EncodePDF(pages, 8)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatal("missing pdf header")
	}
	body := string(pdf)
	pageCount := strings.Count(body, "/Type /Page") - strings.Count(body, "/Type /Pages")
	if pageCount != 2 {
		t.Fatalf("pages: %d", pageCount)
	}
}

func TestRotatedTextStaysOnLabel(t *testing.T) {
	img := mustOne(t, "^XA^PW200^LL200^FO20,20^A0R,30,30^FDRACK^FS^XZ")
	if countBlack(img) < 10 {
		t.Fatal("rotated text did not draw")
	}
	// ^FO is the top-left of the rotated field, so ink should exist at or to the right of x=20
	// and below y=20, not only to the left of the origin.
	if !inkIn(img, 20, 19, 80, 160) {
		t.Fatal("rotated text should extend down from the field origin")
	}
}

func mustOne(t *testing.T, zpl string) *image.Paletted {
	t.Helper()
	res := parser.Parse(zpl)
	if len(res.Labels) != 1 {
		t.Fatalf("labels: %+v warnings %+v", res.Labels, res.Warnings)
	}
	imgs, warns, err := Render(context.Background(), res.Labels, Options{DPMM: 8})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range warns {
		if strings.Contains(strings.ToLower(w.Message), "could not") {
			t.Fatalf("warning: %+v", w)
		}
	}
	return imgs[0]
}

func mustPNG(t *testing.T, zpl string) []byte {
	t.Helper()
	pngBytes, err := EncodePNG(mustOne(t, zpl))
	if err != nil {
		t.Fatal(err)
	}
	return pngBytes
}

func blackAt(img image.Image, x, y int) bool {
	r, g, b, _ := img.At(x, y).RGBA()
	return r+g+b == 0
}

func countBlack(img image.Image) int {
	b := img.Bounds()
	n := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if blackAt(img, x, y) {
				n++
			}
		}
	}
	return n
}

func inkIn(img image.Image, x0, y0, x1, y1 int) bool {
	b := img.Bounds()
	if x0 < b.Min.X {
		x0 = b.Min.X
	}
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if blackAt(img, x, y) {
				return true
			}
		}
	}
	return false
}

// Keep the model import useful if a future assertion needs a constant.
var _ = model.OrientN

// Shapes larger than the label must not allocate their full declared size.
// Each of these used to request gigabytes and kill the process.
func TestHugeShapesAreClippedNotAllocated(t *testing.T) {
	// The corner of a huge circle that lands on the canvas has no ink, so
	// this one only has to finish.
	mustOne(t, "^XA^PW100^LL100^FO0,0^GC32000,16000^FS^XZ")
	for _, zpl := range []string{
		"^XA^PW100^LL100^FO0,0^GB32000,32000,2^FS^XZ",
		"^XA^PW100^LL100^FO0,0^GD32000,32000,3,B,L^FS^XZ",
		"^XA^PW100^LL100^FT0,99^GB32000,32000,32000^FS^XZ",
	} {
		img := mustOne(t, zpl)
		if countBlack(img) == 0 {
			t.Errorf("%s: the visible part of the shape was not drawn", zpl)
		}
	}
}

func TestClippedBoxMatchesSmallBox(t *testing.T) {
	// The on-canvas pixels of a box hanging off the edge are its top-left corner.
	big := mustOne(t, "^XA^PW50^LL50^FO10,10^GB5000,5000,3^FS^XZ")
	if !blackAt(big, 10, 10) || !blackAt(big, 49, 12) || !blackAt(big, 12, 49) || blackAt(big, 30, 30) {
		t.Fatal("clipped hollow box should show only its top and left borders")
	}
}

func TestOversizedFieldsWarnInsteadOfCrashing(t *testing.T) {
	cases := map[string]string{
		"text":    "^XA^PW100^LL100^FO0,0^A0N,32000,32000^FD" + strings.Repeat("W", 50) + "^FS^XZ",
		"stretch": "^XA^PW100^LL100^FO0,0^A0N,100,32000^FDWWWW^FS^XZ",
		"block":   "^XA^PW100^LL100^FO0,0^FB32000,9999,32000^FDa b c d e f g^FS^XZ",
		"code128": "^XA^PW100^LL100^BY10^FO0,0^BCN,32000^FD" + strings.Repeat("1", 70) + "^FS^XZ",
	}
	for name, zpl := range cases {
		t.Run(name, func(t *testing.T) {
			parsed := parser.Parse(zpl)
			_, warns, err := Render(context.Background(), parsed.Labels, Options{DPMM: 8})
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, w := range warns {
				if strings.Contains(w.Message, "render limit") {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected a render-limit warning, got %+v", warns)
			}
		})
	}
}

func TestFont0CapitalsFillTheCellFromTheOrigin(t *testing.T) {
	// A Zebra draws font 0 capitals about 72% of the cell tall, with their
	// tops on the ^FO origin.
	img := mustOne(t, "^XA^PW300^LL300^FO50,50^A0N,100,100^FDHI^FS^XZ")
	x0, y0, _, y1 := inkBounds(img)
	if x0 < 50 || y0 < 48 || y0 > 52 || y1 < 118 || y1 > 124 {
		t.Fatalf("capitals span x>=%d y=%d..%d, want x>=50 y≈50..121", x0, y0, y1)
	}
	// Rotated 90°, the cell's top edge is on the right and ^FO is the
	// top-left of the turned cell, so the capitals end at x≈150.
	rot := mustOne(t, "^XA^PW300^LL300^FO50,50^A0R,100,100^FDHI^FS^XZ")
	x0, y0, x1, _ := inkBounds(rot)
	if y0 < 50 || x1 < 146 || x1 > 152 || x0 < 74 || x0 > 82 {
		t.Fatalf("rotated capitals span x=%d..%d y>=%d, want x≈78..149 y>=50", x0, x1, y0)
	}
}

func inkBounds(img image.Image) (x0, y0, x1, y1 int) {
	b := img.Bounds()
	x0, y0, x1, y1 = b.Max.X, b.Max.Y, -1, -1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if blackAt(img, x, y) {
				x0, y0 = min(x0, x), min(y0, y)
				x1, y1 = max(x1, x), max(y1, y)
			}
		}
	}
	return x0, y0, x1, y1
}

func TestFixedPitchGlyphsAreCentered(t *testing.T) {
	// In font D (18×10 cells) a narrow I sits in the middle of its cell, so
	// "II" leaves an even gap, not one stuck to the right.
	img := mustOne(t, "^XA^PW200^LL60^FO0,0^ADN,36,20^FDI^FS^XZ")
	x0, _, x1, _ := inkBounds(img)
	mid := (x0 + x1) / 2
	if mid < 8 || mid > 11 {
		t.Fatalf("I spans x=%d..%d in a 20-dot cell, want it centered near 10", x0, x1)
	}
}

func TestQRStartsAtOriginWithoutQuietZone(t *testing.T) {
	img := mustOne(t, "^XA^PW300^LL300^FO40,30^BQN,2,4^FDQA,HELLO^FS^XZ")
	x0, y0, x1, y1 := inkBounds(img)
	// Version 1 is 21 modules: a finder pattern sits on each corner but one.
	if x0 != 40 || y0 != 30 || x1 != 40+21*4-1 || y1 != 30+21*4-1 {
		t.Fatalf("QR spans %d,%d..%d,%d, want 40,30..123,113", x0, y0, x1, y1)
	}
}

// TestSquareBoxFastPathMatchesDotByDot checks the row fill for square boxes
// against the dot-by-dot shape test, across sizes, clipping, reverse, and
// typeset origins.
func TestSquareBoxFastPathMatchesDotByDot(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		for _, typeset := range []bool{false, true} {
			for _, black := range []bool{true, false} {
				for _, c := range []struct{ x, y, w, h, t int }{
					{5, 5, 20, 10, 2}, {0, 0, 3, 3, 1}, {-4, -3, 12, 9, 3},
					{30, 20, 15, 15, 7}, {10, 10, 0, 8, 2}, {10, 10, 8, 0, 9},
					{35, 25, 40, 40, 1}, {2, 2, 6, 6, 3}, {1, 1, 0, 0, 0},
				} {
					el := model.Element{
						Kind: model.KindBox, X: c.x, Y: c.y, Width: c.w, Height: c.h,
						Thickness: c.t, Black: black, Reverse: reverse, Typeset: typeset,
					}
					got := newCanvas(40, 30)
					want := newCanvas(40, 30)
					// A pattern underneath shows what reverse and white ink do.
					for i := range got.Pix {
						got.Pix[i] = byte(i % 3 % 2)
						want.Pix[i] = got.Pix[i]
					}
					drawBox(got, el)
					drawBoxDotByDot(want, el)
					if !bytes.Equal(got.Pix, want.Pix) {
						t.Fatalf("box %+v reverse=%v typeset=%v black=%v differs", c, reverse, typeset, black)
					}
				}
			}
		}
	}
}

// drawBoxDotByDot is drawBox for square corners without the fast path.
func drawBoxDotByDot(dst *image.Paletted, el model.Element) {
	w, h, t := el.Width, el.Height, max(el.Thickness, 1)
	switch {
	case w <= 0 && h <= 0:
		w, h = t, t
	case w <= 0:
		w = t
	case h <= 0:
		h = t
	}
	innerW, innerH := w-2*t, h-2*t
	filled := t >= w || t >= h || innerW <= 0 || innerH <= 0
	fillClipped(dst, el, w, h, func(x, y int) bool {
		if !inRound(x, y, w, h, 0) {
			return false
		}
		return filled || !inRound(x-t, y-t, innerW, innerH, 0)
	}, inkIndex(el.Black))
}
