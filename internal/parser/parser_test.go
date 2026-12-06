package parser

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

func TestLexerSplitsOnWhitespaceAndNewlines(t *testing.T) {
	tokens, warns := Lex("  ^XA\n^FO10,20\r\n^FDHi^FS\n^XZ  ")
	if len(warns) != 0 {
		t.Fatalf("warnings: %+v", warns)
	}
	got := codes(tokens)
	want := []string{"XA", "FO", "FD", "FS", "XZ"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("codes: got %v", got)
	}
	if tokens[2].args != "Hi" {
		t.Fatalf("field data: %q", tokens[2].args)
	}
}

func TestPrefixChange(t *testing.T) {
	res := Parse("^XA^CC##FO10,20#A0N,18,18#FDHi#FS#XZ")
	if len(res.Labels) != 1 || len(res.Labels[0].Elements) != 1 {
		t.Fatalf("labels: %+v warnings %+v", res.Labels, res.Warnings)
	}
	el := res.Labels[0].Elements[0]
	if el.Text != "Hi" || el.X != 10 || el.Y != 20 {
		t.Fatalf("element: %+v", el)
	}
	found := false
	for _, c := range res.Commands {
		if c.Name == "^CC" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected ^CC in the command list")
	}
}

func TestTildeChangesCaret(t *testing.T) {
	res := Parse("~CC##XA#FO1,2#FDZ#FS#XZ")
	if len(res.Labels) != 1 || res.Labels[0].Elements[0].Text != "Z" {
		t.Fatalf("result: %+v warnings %+v", res.Labels, res.Warnings)
	}
}

func TestMultipleLabelsKeepPrinterState(t *testing.T) {
	res := Parse("^XA^PW100^LL50^CF0,20,10^FO1,2^FDOne^FS^XZ^XA^FO3,4^FDA^FS^XZ")
	if len(res.Labels) != 2 {
		t.Fatalf("labels: %d", len(res.Labels))
	}
	if res.Labels[1].PrintWidth != 100 || res.Labels[1].LabelLength != 50 {
		t.Fatalf("second label size: %+v", res.Labels[1])
	}
	if res.Labels[1].Elements[0].FontHeight != 20 || res.Labels[1].Elements[0].FontWidth != 10 {
		t.Fatalf("font did not persist: %+v", res.Labels[1].Elements[0])
	}
}

func TestUnclosedLabel(t *testing.T) {
	res := Parse("^XA^FDHi^FS")
	if len(res.Labels) != 1 || res.Labels[0].Elements[0].Text != "Hi" {
		t.Fatalf("labels: %+v", res.Labels)
	}
	if !hasWarning(res, "missing ^XZ") {
		t.Fatalf("warnings: %+v", res.Warnings)
	}
}

func TestUnknownCommandContinues(t *testing.T) {
	res := Parse("^XA^QQ1^FO5,6^FDKeep^FS^XZ")
	if len(res.Labels) != 1 || res.Labels[0].Elements[0].Text != "Keep" {
		t.Fatalf("element lost: %+v", res.Labels)
	}
	if !hasWarning(res, "unsupported command") {
		t.Fatalf("warnings: %+v", res.Warnings)
	}
}

func TestCommentIsIgnored(t *testing.T) {
	res := Parse("^XA^FX this is a comment^FO0,0^FDHi^FS^XZ")
	if len(res.Warnings) != 0 {
		t.Fatalf("warnings: %+v", res.Warnings)
	}
	if res.Labels[0].Elements[0].Text != "Hi" {
		t.Fatalf("text: %+v", res.Labels[0].Elements[0])
	}
}

func TestFieldOriginAndTypeset(t *testing.T) {
	res := Parse("^XA^FO10,20^FDTop^FS^FT30,40^FDBase^FS^XZ")
	els := res.Labels[0].Elements
	if els[0].X != 10 || els[0].Y != 20 || els[0].Typeset {
		t.Fatalf("FO: %+v", els[0])
	}
	if els[1].X != 30 || els[1].Y != 40 || !els[1].Typeset {
		t.Fatalf("FT: %+v", els[1])
	}
}

func TestLabelHomeShiftsFields(t *testing.T) {
	res := Parse("^XA^LH5,6^FO10,20^FDHi^FS^XZ")
	el := res.Labels[0].Elements[0]
	if el.X != 15 || el.Y != 26 {
		t.Fatalf("home: %+v", el)
	}
	if res.Labels[0].HomeX != 5 || res.Labels[0].HomeY != 6 {
		t.Fatalf("label home: %+v", res.Labels[0])
	}
}

func TestPrintWidthAndLength(t *testing.T) {
	res := Parse("^XA^PW812^LL1218^XZ")
	if res.Labels[0].PrintWidth != 812 || res.Labels[0].LabelLength != 1218 {
		t.Fatalf("size: %+v", res.Labels[0])
	}
	bad := Parse("^XA^PW0^LL-1^XZ")
	if bad.Labels[0].PrintWidth != 0 || !hasWarning(bad, "print width") {
		t.Fatalf("bad size: %+v %+v", bad.Labels[0], bad.Warnings)
	}
}

func TestLabelReverseAppliesToLaterFields(t *testing.T) {
	res := Parse("^XA^FO0,0^GB5,5^FS^LRY^FO0,0^GB5,5^FS^LR^FO0,0^GB5,5^FS^LRN^FO0,0^GB5,5^FS^XZ" +
		"^XA^LRY^XZ^XA^FO0,0^GB5,5^FS^XZ")
	got := []bool{}
	for _, label := range res.Labels {
		for _, el := range label.Elements {
			got = append(got, el.Reverse)
		}
	}
	want := []bool{false, true, true, false, true}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("reverse per field: got %v, want %v", got, want)
	}
}

func TestFieldMultipleOriginUsesFirstPair(t *testing.T) {
	res := Parse("^XA^FO1,1^FM18,215^BCN,50^FD123^FS^FM40,50,e,e^GB5,5^FS^XZ")
	els := res.Labels[0].Elements
	if len(els) != 2 || els[0].X != 18 || els[0].Y != 215 || els[1].X != 40 || els[1].Y != 50 {
		t.Fatalf("elements: %+v", els)
	}
	if hasWarning(res, "unsupported") {
		t.Fatalf("^FM should be supported: %+v", res.Warnings)
	}
	if !hasWarning(res, "only the first ^FM origin") {
		t.Fatalf("expected a warning for the extra ^FM pairs: %+v", res.Warnings)
	}
}

func TestDefaultFontAndExplicitFont(t *testing.T) {
	res := Parse("^XA^CF0,30,12^A0N,40,18^FDSized^FS^A0N^FDDefault^FS^XZ")
	els := res.Labels[0].Elements
	if els[0].FontID != "0" || els[0].FontHeight != 40 || els[0].FontWidth != 18 || els[0].Orient != model.OrientN {
		t.Fatalf("explicit: %+v", els[0])
	}
	if els[1].FontID != "0" || els[1].FontHeight != 30 || els[1].FontWidth != 12 {
		t.Fatalf("cf: %+v", els[1])
	}
}

func TestBitmapFontIDDoesNotStick(t *testing.T) {
	res := Parse("^XA^CFD,18,10^AA,9,5^FDA^FS^FDB^FS^A@N,20,20^FDC^FS^XZ")
	els := res.Labels[0].Elements
	if len(els) != 3 {
		t.Fatalf("elements: %+v", els)
	}
	if els[0].FontID != "A" || els[0].FontHeight != 9 || els[0].FontWidth != 5 {
		t.Fatalf("A: %+v", els[0])
	}
	if els[1].FontID != "D" || els[1].FontHeight != 18 || els[1].FontWidth != 10 {
		t.Fatalf("default D: %+v", els[1])
	}
	if els[2].FontID != "@" || els[2].FontHeight != 20 {
		t.Fatalf("@: %+v", els[2])
	}
}

func TestScalableFontCommand(t *testing.T) {
	res := Parse("^XA^A@R,22,11,E:ARI000.FNT^FDTurn^FS^XZ")
	el := res.Labels[0].Elements[0]
	if el.FontID != "@" || el.Text != "Turn" || el.Orient != model.OrientR || el.FontHeight != 22 || el.FontWidth != 11 {
		t.Fatalf("A@: %+v", el)
	}
}

func TestFieldOrientationDefault(t *testing.T) {
	res := Parse("^XA^FWR^A0,16,16^FDSide^FS^A0N,16,16^FDFlat^FS^XZ")
	els := res.Labels[0].Elements
	if els[0].Orient != model.OrientR {
		t.Fatalf("fw: %+v", els[0])
	}
	if els[1].Orient != model.OrientN {
		t.Fatalf("override: %+v", els[1])
	}
}

func TestFieldBlock(t *testing.T) {
	res := Parse("^XA^FO0,0^FB200,3,-2,C,4^FDHello^FS^XZ")
	b := res.Labels[0].Elements[0].Block
	if b == nil || b.Width != 200 || b.MaxLines != 3 || b.LineSpacing != -2 || b.Justify != model.JustifyCenter || b.HangingIndent != 4 {
		t.Fatalf("block: %+v", b)
	}
}

func TestFieldBlockRejected(t *testing.T) {
	res := Parse("^XA^FB0,1,0,L,0^FDHi^FS^XZ")
	if res.Labels[0].Elements[0].Block != nil {
		t.Fatal("expected no block")
	}
	if !hasWarning(res, "field block") {
		t.Fatalf("warnings: %+v", res.Warnings)
	}
}

func TestReverseField(t *testing.T) {
	res := Parse("^XA^FO0,0^FR^FDHi^FS^FDNo^FS^XZ")
	els := res.Labels[0].Elements
	if !els[0].Reverse || els[1].Reverse {
		t.Fatalf("reverse: %+v %+v", els[0].Reverse, els[1].Reverse)
	}
}

func TestHexEscapeUTF8(t *testing.T) {
	res := Parse("^XA^CI28^FH^FDJos_C3_A9 N_C3_BA_C3_B1ez^FS^XZ")
	if got := res.Labels[0].Elements[0].Text; got != "José Núñez" {
		t.Fatalf("text: %q", got)
	}
}

func TestHexEscapeLatin1(t *testing.T) {
	res := Parse("^XA^FH_^FD_E9^FS^XZ")
	if got := res.Labels[0].Elements[0].Text; got != "é" {
		t.Fatalf("text: %q", got)
	}
}

func TestLiteralUTF8(t *testing.T) {
	res := Parse("^XA^CI28^FDCalle Álamo^FS^XZ")
	if got := res.Labels[0].Elements[0].Text; got != "Calle Álamo" {
		t.Fatalf("text: %q", got)
	}
}

func TestInvalidUTF8Warns(t *testing.T) {
	res := Parse("^XA^CI28^FH^FD_FF^FS^XZ")
	if !hasWarning(res, "UTF-8") {
		t.Fatalf("warnings: %+v text %q", res.Warnings, res.Labels[0].Elements[0].Text)
	}
}

func TestBoxCircleDiagonal(t *testing.T) {
	res := Parse("^XA^FO1,2^GB30,10,2,W,3^FS^FO0,0^GC40,2,B^FS^FO0,0^GD20,15,3,B,L^FS^XZ")
	els := res.Labels[0].Elements
	if els[0].Kind != model.KindBox || els[0].Width != 30 || els[0].Height != 10 || els[0].Thickness != 2 || els[0].Black || els[0].Rounding != 3 || els[0].X != 1 {
		t.Fatalf("box: %+v", els[0])
	}
	if els[1].Kind != model.KindCircle || els[1].Width != 40 || els[1].Thickness != 2 || !els[1].Black {
		t.Fatalf("circle: %+v", els[1])
	}
	if els[2].Kind != model.KindDiagonal || els[2].RightLean || els[2].Width != 20 || els[2].Height != 15 {
		t.Fatalf("diagonal: %+v", els[2])
	}
}

func TestBarcodes(t *testing.T) {
	res := Parse("^XA^BY3,2.5,80^FO0,0^BCN,90,Y,N,N^FD123^FS^FO0,0^B3R,Y,40,N,N^FDAB^FS^FO0,0^BEN,50,Y,Y^FD123456789012^FS^FO0,0^BQN,2,4^FDQA,hello^FS^XZ")
	els := res.Labels[0].Elements
	if els[0].Symbology != model.SymCode128 || els[0].BarHeight != 90 || !els[0].Interpret || els[0].InterpretAbove || els[0].ModuleWidth != 3 || els[0].Ratio != 2.5 || els[0].Text != "123" {
		t.Fatalf("code128: %+v", els[0])
	}
	if els[1].Symbology != model.SymCode39 || els[1].Orient != model.OrientR || !els[1].CheckDigit || els[1].Interpret || els[1].BarHeight != 40 {
		t.Fatalf("code39: %+v", els[1])
	}
	if els[2].Symbology != model.SymEAN13 || !els[2].InterpretAbove || els[2].BarHeight != 50 {
		t.Fatalf("ean: %+v", els[2])
	}
	if els[3].Symbology != model.SymQR || els[3].Text != "hello" || els[3].ErrorCorrection != 'Q' || els[3].Magnification != 4 || els[3].QRModel != 2 {
		t.Fatalf("qr: %+v", els[3])
	}
}

func TestQRWithoutPrefixUsesParameter(t *testing.T) {
	// The printer always reads the first three characters as the header.
	// "pqt" is not a valid one, so ^BQ's level H applies and "pqt" is dropped.
	res := Parse("^XA^BQN,2,3,H^FDpqtpayload^FS^XZ")
	el := res.Labels[0].Elements[0]
	if el.Text != "payload" || el.ErrorCorrection != 'H' {
		t.Fatalf("qr: %+v", el)
	}
	if !hasWarning(res, `"pqt"`) {
		t.Fatalf("expected a header warning: %+v", res.Warnings)
	}
}

func TestQRHeaderAndDefaults(t *testing.T) {
	res := Parse("^XA^BQN,2,3^FDLA,hello^FS^BQN,2,3^FDxyzhello^FS^BQN,2,3^FDQM,N0123^FS^XZ")
	els := res.Labels[0].Elements
	if els[0].Text != "hello" || els[0].ErrorCorrection != 'L' {
		t.Fatalf("LA,: %+v", els[0])
	}
	if els[1].Text != "hello" || els[1].ErrorCorrection != 'Q' {
		t.Fatalf("an invalid header should default to Q: %+v", els[1])
	}
	if els[2].Text != "0123" {
		t.Fatalf("manual numeric mode: %q", els[2].Text)
	}
}

func TestGraphicASCIIHex(t *testing.T) {
	res := Parse("^XA^FO0,0^GFA,8,8,1,FF818181818181FF^FS^XZ")
	el := res.Labels[0].Elements[0]
	want := []byte{0xFF, 0x81, 0x81, 0x81, 0x81, 0x81, 0x81, 0xFF}
	if el.Kind != model.KindGraphic || el.RowBytes != 1 || !bytes.Equal(el.Graphic, want) {
		t.Fatalf("graphic: %+v %x", el, el.Graphic)
	}
}

func TestGraphicCompression(t *testing.T) {
	// bytes per row = 1. "!" fills a row with F and "81" is a raw row.
	res := Parse("^XA^GFA,8,8,1,!818181818181!^FS^XZ")
	want := []byte{0xFF, 0x81, 0x81, 0x81, 0x81, 0x81, 0x81, 0xFF}
	got := res.Labels[0].Elements[0].Graphic
	if !bytes.Equal(got, want) {
		t.Fatalf("compressed: %x warnings %+v", got, res.Warnings)
	}
}

func TestGraphicLineRepeat(t *testing.T) {
	res := Parse("^XA^GFA,3,3,1,!::^FS^XZ")
	want := []byte{0xFF, 0xFF, 0xFF}
	if got := res.Labels[0].Elements[0].Graphic; !bytes.Equal(got, want) {
		t.Fatalf("repeat row: %x warnings %+v", got, res.Warnings)
	}
}

func TestGraphicRepeatCounts(t *testing.T) {
	// h = 40 copies of the following nibble. Row length is 2 nibbles, so 20 bytes of 0xFF.
	res := Parse("^XA^GFA,20,20,1,hF^FS^XZ")
	got := res.Labels[0].Elements[0].Graphic
	if len(got) != 20 || !bytes.Equal(got, bytes.Repeat([]byte{0xFF}, 20)) {
		t.Fatalf("repeat: %d %x", len(got), got)
	}

	// comma pads the rest of the row with zeros. Row is 2 bytes / 4 nibbles.
	padded := Parse("^XA^GFA,2,2,2,AB,^FS^XZ")
	if !bytes.Equal(padded.Labels[0].Elements[0].Graphic, []byte{0xAB, 0x00}) {
		t.Fatalf("pad: %x %+v", padded.Labels[0].Elements[0].Graphic, padded.Warnings)
	}
}

func TestGraphicZ64(t *testing.T) {
	raw := []byte{0xFF, 0x81, 0x81, 0xFF}
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())
	crc := fmt.Sprintf("%04X", crc16XMODEM([]byte(b64)))
	zpl := fmt.Sprintf("^XA^GFA,%d,%d,1,:Z64:%s:%s^FS^XZ", len(raw), len(raw), b64, crc)
	res := Parse(zpl)
	if len(res.Labels) != 1 || len(res.Labels[0].Elements) != 1 {
		t.Fatalf("warnings: %+v", res.Warnings)
	}
	if !bytes.Equal(res.Labels[0].Elements[0].Graphic, raw) {
		t.Fatalf("z64: %x warnings %+v", res.Labels[0].Elements[0].Graphic, res.Warnings)
	}
}

func TestGraphicZ64BadCRCStillDecodes(t *testing.T) {
	raw := []byte{0x0F, 0xF0}
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	_, _ = zw.Write(raw)
	_ = zw.Close()
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())
	zpl := fmt.Sprintf("^XA^GFA,2,2,1,:Z64:%s:0000^FS^XZ", b64)
	res := Parse(zpl)
	if !bytes.Equal(res.Labels[0].Elements[0].Graphic, raw) {
		t.Fatalf("graphic: %x", res.Labels[0].Elements[0].Graphic)
	}
	if !hasWarning(res, "CRC") {
		t.Fatalf("warnings: %+v", res.Warnings)
	}
}

func TestGraphicBinaryRejected(t *testing.T) {
	res := Parse("^XA^GFB,1,1,1,^FS^XZ")
	if len(res.Labels[0].Elements) != 0 {
		t.Fatalf("elements: %+v", res.Labels[0].Elements)
	}
	if !hasWarning(res, "binary") {
		t.Fatalf("warnings: %+v", res.Warnings)
	}
}

func TestCRC16XMODEMKnownVector(t *testing.T) {
	if got := crc16XMODEM([]byte("123456789")); got != 0x31C3 {
		t.Fatalf("crc: %04X", got)
	}
}

func TestEmptyAndJunkDoNotPanic(t *testing.T) {
	cases := []string{"", "hello", "^", "^XA", "^XZ", "~~", "^CC", "^GF", "^FD^FS"}
	for _, c := range cases {
		res := Parse(c)
		_ = res.Labels
		_ = res.Warnings
	}
}

func TestFieldDataKeepsSpaces(t *testing.T) {
	res := Parse("^XA^FD  hi  ^FS^XZ")
	if got := res.Labels[0].Elements[0].Text; got != "  hi  " {
		t.Fatalf("text: %q", got)
	}
}

func codes(tokens []token) []string {
	out := make([]string, len(tokens))
	for i, tok := range tokens {
		out[i] = tok.code
	}
	return out
}

func hasWarning(res Result, fragment string) bool {
	for _, w := range res.Warnings {
		if strings.Contains(w.Message, fragment) {
			return true
		}
	}
	return false
}

func TestHugeNumbersAreClamped(t *testing.T) {
	res := Parse("^XA^FO0,0^GC100000,1^FS^FO99999999999999999999999,5^GB5,5^FS^XZ")
	if len(res.Labels) != 1 || len(res.Labels[0].Elements) != 2 {
		t.Fatalf("labels: %+v", res.Labels)
	}
	els := res.Labels[0].Elements
	if els[0].Width != maxParam {
		t.Fatalf("circle diameter: got %d, want %d", els[0].Width, maxParam)
	}
	if els[1].X != maxParam {
		t.Fatalf("overflowing ^FO x: got %d, want %d", els[1].X, maxParam)
	}
	if !hasWarning(res, "clamped") {
		t.Fatalf("expected a clamp warning: %+v", res.Warnings)
	}
}

func TestEscapedCopiedZPLIsUnescaped(t *testing.T) {
	plain := Parse("^XA\n^FO10,10^A0N,20,20^FDJosé \"A\"^FS\n^FO0,0^FB100,2^FDuno\\&dos^FS\n^XZ\n")
	for _, input := range []string{
		`^XA\n^FO10,10^A0N,20,20^FDJos\u00e9 \"A\"^FS\n^FO0,0^FB100,2^FDuno\&dos^FS\n^XZ\n`,
		`"^XA\n^FO10,10^A0N,20,20^FDJosé \"A\"^FS\n^FO0,0^FB100,2^FDuno\&dos^FS\n^XZ\n"`,
		`^XA\n^FO10,10^A0N,20,20^FDJosé \"A\"^FS\n^FO0,0^FB100,2^FDuno\&dos^FS\n^XZ\n"`,
	} {
		res := Parse(input)
		if len(res.Labels) != 1 || len(res.Labels[0].Elements) != 2 {
			t.Fatalf("%s: labels %+v", input, res.Labels)
		}
		for i, el := range res.Labels[0].Elements {
			if el.Text != plain.Labels[0].Elements[i].Text {
				t.Fatalf("%s: field %d is %q, want %q", input, i, el.Text, plain.Labels[0].Elements[i].Text)
			}
		}
		if !hasWarning(res, "unescaped") {
			t.Fatalf("%s: expected an unescape warning: %+v", input, res.Warnings)
		}
	}
	if hasWarning(plain, "unescaped") {
		t.Fatal("ZPL with real line breaks must not be unescaped")
	}
	// ZPL with real line breaks keeps a literal \n in its field data.
	kept := Parse("^XA^FDC:\\new^FS\n^XZ")
	if kept.Labels[0].Elements[0].Text != `C:\new` {
		t.Fatalf("literal backslash-n in multi-line ZPL changed: %q", kept.Labels[0].Elements[0].Text)
	}
}

func TestPrinterSettingsAreAcceptedSilently(t *testing.T) {
	res := Parse("~SD15^XA^PR8,D,A^MD10^MMT^MNY^MTD^FO1,1^GB5,5^FS^JUS^XZ")
	if len(res.Warnings) != 0 {
		t.Fatalf("printer settings should not warn: %+v", res.Warnings)
	}
	if len(res.Labels) != 1 || len(res.Labels[0].Elements) != 1 {
		t.Fatalf("labels: %+v", res.Labels)
	}
}

func TestCode128ModeIsParsed(t *testing.T) {
	res := Parse("^XA^BCN,50,Y,N,N,A^FD123456^FS^BCN,50,N,N,,D^FD(01)123^FS^BCN,50^FDX^FS^XZ")
	els := res.Labels[0].Elements
	if els[0].Code128Mode != 'A' || els[1].Code128Mode != 'D' || els[2].Code128Mode != 0 {
		t.Fatalf("modes %q %q %q", els[0].Code128Mode, els[1].Code128Mode, els[2].Code128Mode)
	}
	if els[1].Interpret || els[1].CheckDigit {
		t.Fatalf("an empty check-digit parameter should keep the later ones in place: %+v", els[1])
	}
}

func TestEmptyParametersKeepTheirPlace(t *testing.T) {
	res := Parse("^XA^FO,50^GB5,5^FS^FO10,10^BQ,2,7^FDQA,HI^FS^FO10,10^BCE,95,N,N,,^FD1^FS^XZ")
	els := res.Labels[0].Elements
	if els[0].X != 0 || els[0].Y != 50 {
		t.Fatalf("^FO,50 placed the box at %d,%d", els[0].X, els[0].Y)
	}
	if els[1].QRModel != 2 || els[1].Magnification != 7 {
		t.Fatalf("^BQ,2,7 gave model %d magnification %d", els[1].QRModel, els[1].Magnification)
	}
	if els[2].BarHeight != 95 || els[2].Interpret {
		t.Fatalf("^BCE,95,N should keep height 95 and no interpretation line: %+v", els[2])
	}
	if !hasWarning(res, `orientation "E"`) {
		t.Fatalf("expected a warning for orientation E: %+v", res.Warnings)
	}
}
