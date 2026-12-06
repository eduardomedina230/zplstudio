package parser

import (
	"fmt"
	"strings"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

const (
	defaultFontHeight = 15
	defaultModule     = 2
	defaultRatio      = 3.0
	defaultBarHeight  = 10
)

// Result is a parse of one ZPL document.
type Result struct {
	Labels   []model.Label
	Warnings []model.Warning
	Commands []Command
}

// Parse converts ZPL source into labels. Unknown commands become warnings.
// Malformed input never panics.
func Parse(input string) Result {
	input, unescaped := unescapeCopiedZPL(input)
	tokens, warnings := Lex(input)
	if unescaped {
		warnings = append([]model.Warning{{
			Command:  "input",
			Position: 0,
			Message:  `the ZPL had escaped \n sequences, as when copied from JSON or a log, and was unescaped first`,
		}}, warnings...)
	}
	p := &parser{
		res:    Result{Warnings: warnings},
		fontID: "0",
		fontH:  defaultFontHeight,
		fontW:  defaultFontHeight,
		module: defaultModule,
		ratio:  defaultRatio,
		barH:   defaultBarHeight,
	}
	for _, tok := range tokens {
		name := string(tok.prefix) + tok.code
		p.res.Commands = append(p.res.Commands, Command{Name: name, Position: tok.pos})
		p.dispatch(tok, name)
		if p.sc != nil && p.sc.clamped {
			p.warn(name, tok.pos, "a numeric parameter was clamped to the ZPL limit of 32000")
		}
		p.sc = nil
	}
	if p.inLabel {
		p.warn("^XA", p.labelStart, "label is missing ^XZ and was closed automatically")
		p.closeLabel()
	}
	return p.res
}

type parser struct {
	res        Result
	inLabel    bool
	label      model.Label
	labelStart int

	homeX, homeY int
	pw, ll       int
	defOrient    model.Orientation
	fontID       string
	fontH, fontW int
	module       int
	ratio        float64
	barH         int
	ci           int
	labelReverse bool // ^LR: reverse every field until ^LRN

	originX, originY int
	typeset          bool
	fieldOrient      model.Orientation
	fieldOrientSet   bool
	fieldFont        bool
	fieldFontID      string
	fieldH, fieldW   int
	fieldCommand     string
	fieldPos         int
	reverse          bool
	block            *model.FieldBlock
	hex              *byte
	pending          model.Kind
	hasData          bool
	data             string
	dataPos          int

	boxW, boxH, boxT, boxR int
	boxBlack               bool
	rightLean              bool
	sym                    model.Symbology
	barHeight              int
	interpret              bool
	interpretAbove         bool
	checkDigit             bool
	code128Mode            byte
	magnification          int
	qrModel                int
	qrEC                   byte
	rowBytes               int
	graphic                []byte
	graphicOK              bool
	serial                 *model.Serial

	quantity    int // ^PQ copies of the current label
	replicates  int // ^PQ labels per serial number
	extraCopies int // serialized copies added so far, across labels

	sc *scanner // scanner of the command being dispatched
}

// scan returns a parameter scanner for tok and remembers it so Parse can
// warn when a value was clamped.
func (p *parser) scan(tok token) *scanner {
	p.sc = newScanner(tok.args)
	return p.sc
}

func (p *parser) warn(command string, pos int, message string) {
	p.res.Warnings = append(p.res.Warnings, model.Warning{
		Command:  command,
		Position: pos,
		Message:  message,
	})
}

func (p *parser) dispatch(tok token, name string) {
	switch tok.code {
	case "XA":
		p.cmdXA(tok)
	case "XZ":
		p.cmdXZ(tok)
	case "SN":
		p.cmdSN(tok)
	case "SF":
		p.cmdSF(tok)
	case "PQ":
		p.cmdPQ(tok)
	case "FO":
		p.cmdOrigin(tok, false)
	case "FT":
		p.cmdOrigin(tok, true)
	case "FM":
		p.cmdFM(tok, name)
	case "FD":
		p.cmdFD(tok)
	case "FS":
		p.cmdFS(tok)
	case "FH":
		p.cmdFH(tok)
	case "FR":
		p.reverse = true
	case "FB":
		p.cmdFB(tok, name)
	case "FW":
		p.cmdFW(tok, name)
	case "LH":
		p.cmdLH(tok)
	case "LR":
		p.cmdLR(tok)
	case "PW":
		p.cmdPW(tok, name)
	case "LL":
		p.cmdLL(tok, name)
	case "CI":
		p.cmdCI(tok, name)
	case "CF":
		p.cmdCF(tok, name)
	case "FX":
		// Comment. The command is recorded and otherwise ignored.
	case "PR", "MD", "SD", "MM", "MN", "MT", "JU":
		// Printer settings: print speed (^PR), darkness (^MD, ~SD), media
		// handling (^MM, ^MN, ^MT), and saving the configuration (^JU).
		// They change how a printer feeds and burns the label, not which
		// dots it prints, so the preview accepts them without a warning.
	case "GB":
		p.cmdGB(tok, name)
	case "GC":
		p.cmdGC(tok, name)
	case "GD":
		p.cmdGD(tok, name)
	case "BY":
		p.cmdBY(tok, name)
	case "BC":
		p.cmdBC(tok, name)
	case "B3":
		p.cmdB3(tok, name)
	case "BE":
		p.cmdBE(tok, name)
	case "BQ":
		p.cmdBQ(tok, name)
	case "GF":
		p.cmdGF(tok, name)
	case "CC", "CT":
		// The lexer already applied the prefix change.
	default:
		if strings.HasPrefix(tok.code, "A") && len(tok.code) == 2 {
			p.cmdFont(tok, name)
			return
		}
		p.warn(name, tok.pos, "unsupported command")
	}
}

func (p *parser) cmdXA(tok token) {
	if p.inLabel {
		p.warn("^XA", tok.pos, "label is missing ^XZ and was closed automatically")
		p.closeLabel()
	}
	p.inLabel = true
	p.label = model.Label{}
	p.labelStart = tok.pos
	p.resetField()
	p.originX, p.originY = 0, 0
	p.typeset = false
	p.quantity, p.replicates = 1, 0
}

func (p *parser) cmdXZ(tok token) {
	if !p.inLabel {
		p.warn("^XZ", tok.pos, "ignored ^XZ outside of a label")
		return
	}
	p.closeLabel()
}

func (p *parser) closeLabel() {
	p.label.PrintWidth = p.pw
	p.label.LabelLength = p.ll
	p.label.HomeX = p.homeX
	p.label.HomeY = p.homeY
	p.res.Labels = append(p.res.Labels, p.serialCopies()...)
	p.label = model.Label{}
	p.inLabel = false
	p.resetField()
}

func (p *parser) resetField() {
	p.fieldOrientSet = false
	p.fieldFont = false
	p.fieldFontID = ""
	p.fieldH, p.fieldW = 0, 0
	p.fieldCommand = ""
	p.fieldPos = 0
	p.reverse = false
	p.block = nil
	p.hex = nil
	p.pending = 0
	p.hasData = false
	p.data = ""
	p.boxW, p.boxH, p.boxT, p.boxR = 0, 0, 0, 0
	p.boxBlack = true
	p.rightLean = false
	p.sym = 0
	p.barHeight = 0
	p.interpret = false
	p.interpretAbove = false
	p.checkDigit = false
	p.code128Mode = 0
	p.magnification = 0
	p.qrModel = 0
	p.qrEC = 0
	p.rowBytes = 0
	p.graphic = nil
	p.graphicOK = false
	p.serial = nil
}

func (p *parser) cmdOrigin(tok token, typeset bool) {
	sc := p.scan(tok)
	x, xOK := sc.integer()
	y, yOK := sc.integer()
	if !xOK {
		x = 0
	}
	if !yOK {
		y = 0
	}
	if !sc.empty() {
		// ^FT's third parameter is an alignment hint. It is accepted and unused.
		_, _ = sc.integer()
	}
	p.originX = x
	p.originY = y
	p.typeset = typeset
}

func (p *parser) cmdFD(tok token) {
	if p.hasData {
		p.warn("^FD", tok.pos, "extra ^FD replaced the previous field data")
	}
	text, warn := decodeField(tok.args, p.ci, p.hex)
	if warn != "" {
		p.warn("^FD", tok.pos, warn)
	}
	p.data = text
	p.hasData = true
	p.dataPos = tok.pos
	p.hex = nil
}

func (p *parser) cmdFS(tok token) {
	if !p.inLabel {
		p.warn("^FS", tok.pos, "field outside of ^XA/^XZ was ignored")
		p.resetField()
		return
	}
	if el, ok := p.build(tok.pos); ok {
		p.label.Elements = append(p.label.Elements, el)
	}
	p.resetField()
}

func (p *parser) cmdFH(tok token) {
	ind := byte('_')
	sc := p.scan(tok)
	rest := sc.rest()
	if rest != "" {
		ind = rest[0]
	}
	p.hex = &ind
}

func (p *parser) cmdFB(tok token, name string) {
	sc := p.scan(tok)
	width, widthOK := sc.integer()
	lines, linesOK := sc.integer()
	spacing, spacingOK := sc.integer()
	just, justOK := sc.justify()
	indent, indentOK := sc.integer()
	if !widthOK || width <= 0 {
		p.warn(name, tok.pos, "field block width must be positive; ^FB was ignored")
		return
	}
	if !linesOK || lines <= 0 {
		lines = 1
	}
	if lines > 9999 {
		lines = 9999
	}
	if !spacingOK {
		spacing = 0
	}
	if !justOK {
		just = model.JustifyLeft
	}
	if !indentOK || indent < 0 {
		if indentOK && indent < 0 {
			p.warn(name, tok.pos, "negative hanging indent was treated as zero")
		}
		indent = 0
	}
	p.block = &model.FieldBlock{
		Width:         width,
		MaxLines:      lines,
		LineSpacing:   spacing,
		Justify:       just,
		HangingIndent: indent,
	}
}

func (p *parser) cmdFW(tok token, name string) {
	sc := p.scan(tok)
	if sc.empty() {
		p.defOrient = model.OrientN
		return
	}
	o, ok := sc.orientation()
	if !ok {
		p.warn(name, tok.pos, "field orientation was not N, R, I or B; the previous value was kept")
		return
	}
	p.defOrient = o
	if _, jok := sc.justify(); !jok && !sc.empty() {
		p.warn(name, tok.pos, "field justification was ignored")
	}
}

func (p *parser) cmdLH(tok token) {
	sc := p.scan(tok)
	x, xOK := sc.integer()
	y, yOK := sc.integer()
	if !xOK {
		x = 0
	}
	if !yOK {
		y = 0
	}
	p.homeX = x
	p.homeY = y
}

// cmdFM handles ^FM, the multiple field origin locations meant for
// PDF417 and MicroPDF417 symbols that span several places. Label generators
// also use it as a plain origin for other fields, so the first x,y pair is
// taken as a ^FO; any further pairs are reported and ignored.
func (p *parser) cmdFM(tok token, name string) {
	sc := p.scan(tok)
	x, xOK := sc.integer()
	y, yOK := sc.integer()
	if !xOK {
		x = 0
	}
	if !yOK {
		y = 0
	}
	if !sc.empty() {
		p.warn(name, tok.pos, "only the first ^FM origin is used; the other locations were ignored")
	}
	p.originX = x
	p.originY = y
	p.typeset = false
}

// cmdLR sets label reverse print. As on a Zebra printer it acts like ^FR on
// the current field and every later one, across labels, until ^LRN; it does
// not invert fields drawn before it.
func (p *parser) cmdLR(tok token) {
	sc := p.scan(tok)
	if sc.empty() {
		p.labelReverse = true
		return
	}
	on, ok := sc.yesNo()
	if !ok {
		p.warn("^LR", tok.pos, "label reverse expected Y or N")
		return
	}
	p.labelReverse = on
}

func (p *parser) cmdPW(tok token, name string) {
	sc := p.scan(tok)
	n, ok := sc.integer()
	if !ok || n <= 0 {
		p.warn(name, tok.pos, "print width must be a positive number of dots")
		return
	}
	p.pw = n
}

func (p *parser) cmdLL(tok token, name string) {
	sc := p.scan(tok)
	n, ok := sc.integer()
	if !ok || n <= 0 {
		p.warn(name, tok.pos, "label length must be a positive number of dots")
		return
	}
	p.ll = n
}

func (p *parser) cmdCI(tok token, name string) {
	sc := p.scan(tok)
	n, ok := sc.integer()
	if !ok {
		p.warn(name, tok.pos, "character set id is missing; the previous encoding was kept")
		return
	}
	p.ci = n
}

func (p *parser) cmdCF(tok token, name string) {
	sc := p.scan(tok)
	id := ""
	rest := strings.TrimLeft(sc.s, " \t")
	if rest != "" && (isCodeChar(rest[0]) || rest[0] == '@') {
		id = strings.ToUpper(string(rest[0]))
		if rest[0] == '@' {
			id = "@"
		}
		sc.s = rest[1:]
		sc.skipSep()
	}
	h, hOK := sc.integer()
	w, wOK := sc.integer()
	if id != "" {
		p.fontID = id
	}
	if hOK {
		if h <= 0 {
			p.warn(name, tok.pos, "font height must be positive")
		} else {
			p.fontH = h
			if !wOK {
				p.fontW = h
			}
		}
	}
	if wOK {
		if w <= 0 {
			p.warn(name, tok.pos, "font width must be positive")
		} else {
			p.fontW = w
		}
	}
}

func (p *parser) cmdFont(tok token, name string) {
	sc := p.scan(tok)
	var orient model.Orientation
	orientSet := false
	// ^AA,9,5 omits the orientation, so the parameter list starts with a comma.
	if strings.HasPrefix(strings.TrimLeft(sc.s, " \t"), ",") {
		sc.skipSep()
	} else if o, ok := sc.orientation(); ok {
		orient = o
		orientSet = true
	}
	h, hOK := sc.integer()
	w, wOK := sc.integer()
	p.fieldFont = true
	if len(tok.code) >= 2 {
		p.fieldFontID = tok.code[1:]
	}
	if hOK && h > 0 {
		p.fieldH = h
	} else if hOK {
		p.warn(name, tok.pos, "font height must be positive; the default size was kept")
	}
	if wOK && w > 0 {
		p.fieldW = w
	} else if wOK {
		p.warn(name, tok.pos, "font width must be positive; the default size was kept")
	}
	if orientSet {
		p.fieldOrient = orient
		p.fieldOrientSet = true
	}
	// ^A@ may carry a printer font name after the size. The renderer uses the
	// embedded condensed face for ^A0 and ^A@, and bitmap cell sizes for ^AA–^AH.
}

func (p *parser) cmdGB(tok token, name string) {
	sc := p.scan(tok)
	w, _ := sc.integer()
	h, _ := sc.integer()
	t, tOK := sc.integer()
	black, blackOK := sc.colorBlack()
	r, _ := sc.integer()
	if !tOK || t <= 0 {
		t = 1
	}
	if !blackOK {
		black = true
	}
	if r < 0 {
		r = 0
	}
	if r > 8 {
		r = 8
		p.warn(name, tok.pos, "box rounding was clamped to 8")
	}
	p.pending = model.KindBox
	p.boxW, p.boxH, p.boxT, p.boxR = w, h, t, r
	p.boxBlack = black
	p.remember(name, tok.pos)
}

func (p *parser) cmdGC(tok token, name string) {
	sc := p.scan(tok)
	d, dOK := sc.integer()
	t, tOK := sc.integer()
	black, blackOK := sc.colorBlack()
	if !dOK || d <= 0 {
		p.warn(name, tok.pos, "circle diameter must be positive; ^GC was ignored")
		return
	}
	if !tOK || t <= 0 {
		t = 1
	}
	if !blackOK {
		black = true
	}
	p.pending = model.KindCircle
	p.boxW = d
	p.boxT = t
	p.boxBlack = black
	p.remember(name, tok.pos)
}

func (p *parser) cmdGD(tok token, name string) {
	sc := p.scan(tok)
	w, _ := sc.integer()
	h, _ := sc.integer()
	t, tOK := sc.integer()
	black, blackOK := sc.colorBlack()
	lean := true
	sc.s = strings.TrimLeft(sc.s, " \t")
	if sc.s != "" {
		switch sc.s[0] {
		case 'R', 'r', '/':
			lean = true
		case 'L', 'l', '\\':
			lean = false
		default:
			p.warn(name, tok.pos, "diagonal direction was not R or L; right-leaning was used")
		}
	}
	if !tOK || t <= 0 {
		t = 1
	}
	if !blackOK {
		black = true
	}
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	p.pending = model.KindDiagonal
	p.boxW, p.boxH, p.boxT = w, h, t
	p.boxBlack = black
	p.rightLean = lean
	p.remember(name, tok.pos)
}

func (p *parser) cmdBY(tok token, name string) {
	sc := p.scan(tok)
	w, wOK := sc.integer()
	ratio, ratioOK := sc.float()
	h, hOK := sc.integer()
	if wOK {
		if w < 1 {
			p.warn(name, tok.pos, "module width was below 1 and reset to the default")
			p.module = defaultModule
		} else {
			p.module = w
		}
	}
	if ratioOK {
		if ratio < 2 || ratio > 3 {
			p.warn(name, tok.pos, "wide-to-narrow ratio is normally between 2 and 3")
		}
		if ratio > 0 {
			p.ratio = ratio
		}
	}
	if hOK && h > 0 {
		p.barH = h
	}
}

func (p *parser) cmdBC(tok token, name string) {
	sc := p.scan(tok)
	p.sym = model.SymCode128
	p.pending = model.KindBarcode
	p.applyLinearOrient(sc, name, tok.pos)
	if h, ok := sc.integer(); ok && h > 0 {
		p.barHeight = h
	}
	p.interpret = true
	if yn, ok := sc.yesNo(); ok {
		p.interpret = yn
	}
	if yn, ok := sc.yesNo(); ok {
		p.interpretAbove = yn
	}
	if yn, ok := sc.yesNo(); ok {
		p.checkDigit = yn
	}
	switch m := sc.letter(); m {
	case 0, 'N', 'U', 'A', 'D':
		p.code128Mode = m
	default:
		p.warn(name, tok.pos, fmt.Sprintf("Code 128 mode %q is not N, U, A, or D; N is used", m))
	}
	p.remember(name, tok.pos)
}

func (p *parser) cmdB3(tok token, name string) {
	sc := p.scan(tok)
	p.sym = model.SymCode39
	p.pending = model.KindBarcode
	p.applyLinearOrient(sc, name, tok.pos)
	if yn, ok := sc.yesNo(); ok {
		p.checkDigit = yn
	}
	if h, ok := sc.integer(); ok && h > 0 {
		p.barHeight = h
	}
	p.interpret = true
	if yn, ok := sc.yesNo(); ok {
		p.interpret = yn
	}
	if yn, ok := sc.yesNo(); ok {
		p.interpretAbove = yn
	}
	p.remember(name, tok.pos)
}

func (p *parser) cmdBE(tok token, name string) {
	sc := p.scan(tok)
	p.sym = model.SymEAN13
	p.pending = model.KindBarcode
	p.applyLinearOrient(sc, name, tok.pos)
	if h, ok := sc.integer(); ok && h > 0 {
		p.barHeight = h
	}
	p.interpret = true
	if yn, ok := sc.yesNo(); ok {
		p.interpret = yn
	}
	if yn, ok := sc.yesNo(); ok {
		p.interpretAbove = yn
	}
	p.remember(name, tok.pos)
}

func (p *parser) cmdBQ(tok token, name string) {
	sc := p.scan(tok)
	p.sym = model.SymQR
	p.pending = model.KindBarcode
	p.applyLinearOrient(sc, name, tok.pos)
	if modelN, ok := sc.integer(); ok {
		p.qrModel = modelN
		if modelN != 0 && modelN != 2 {
			p.warn(name, tok.pos, "QR model 2 is drawn; other models are planned")
		}
	} else {
		p.qrModel = 2
	}
	if mag, ok := sc.integer(); ok && mag > 0 {
		p.magnification = mag
	}
	sc.s = strings.TrimLeft(sc.s, " \t")
	if sc.s != "" && isQRLevel(sc.s[0]) {
		p.qrEC = sc.s[0]
	}
	p.remember(name, tok.pos)
}

func (p *parser) applyLinearOrient(sc *scanner, name string, pos int) {
	if o, ok := sc.orientation(); ok {
		p.fieldOrient = o
		p.fieldOrientSet = true
		return
	}
	// An unknown letter still fills the orientation slot, so the height and
	// the other parameters after it stay in place.
	rest := sc.rest()
	if rest == "" || rest[0] == ',' || (rest[0] >= '0' && rest[0] <= '9') {
		if rest != "" && rest[0] == ',' {
			sc.skipSep()
		}
		return
	}
	bad, after, _ := strings.Cut(rest, ",")
	sc.s = after
	p.warn(name, pos, fmt.Sprintf("orientation %q is not N, R, I, or B; the ^FW default is used", bad))
}

func (p *parser) cmdGF(tok token, name string) {
	format, _, total, rowBytes, data, errText := parseGFArgs(tok.args)
	if errText != "" {
		p.warn(name, tok.pos, errText)
		return
	}
	raw, warn := decodeGraphic(format, rowBytes, total, data)
	if warn != "" {
		p.warn(name, tok.pos, warn)
	}
	if raw == nil {
		return
	}
	p.pending = model.KindGraphic
	p.rowBytes = rowBytes
	p.graphic = raw
	p.graphicOK = true
	p.boxW = rowBytes * 8
	p.boxH = len(raw) / rowBytes
	p.remember(name, tok.pos)
}

func (p *parser) remember(command string, pos int) {
	p.fieldCommand = command
	p.fieldPos = pos
}

func (p *parser) build(pos int) (model.Element, bool) {
	el := model.Element{
		X:        p.originX + p.homeX,
		Y:        p.originY + p.homeY,
		Typeset:  p.typeset,
		Reverse:  p.reverse || p.labelReverse,
		Command:  p.fieldCommand,
		Position: p.fieldPos,
		Serial:   p.serial,
	}
	if p.fieldOrientSet {
		el.Orient = p.fieldOrient
	} else {
		el.Orient = p.defOrient
	}
	switch p.pending {
	case model.KindBox:
		el.Kind = model.KindBox
		el.Width, el.Height, el.Thickness = p.boxW, p.boxH, p.boxT
		el.Black = p.boxBlack
		el.Rounding = p.boxR
		if el.Command == "" {
			el.Command = "^GB"
			el.Position = pos
		}
		return el, true
	case model.KindCircle:
		el.Kind = model.KindCircle
		el.Width = p.boxW
		el.Thickness = p.boxT
		el.Black = p.boxBlack
		return el, true
	case model.KindDiagonal:
		el.Kind = model.KindDiagonal
		el.Width, el.Height, el.Thickness = p.boxW, p.boxH, p.boxT
		el.Black = p.boxBlack
		el.RightLean = p.rightLean
		return el, true
	case model.KindGraphic:
		if !p.graphicOK {
			return model.Element{}, false
		}
		el.Kind = model.KindGraphic
		el.RowBytes = p.rowBytes
		el.Graphic = append([]byte(nil), p.graphic...)
		el.Width = p.boxW
		el.Height = p.boxH
		return el, true
	case model.KindBarcode:
		if !p.hasData || p.data == "" {
			p.warn(p.fieldCommand, pos, "barcode field has no data")
			return model.Element{}, false
		}
		el.Kind = model.KindBarcode
		el.Symbology = p.sym
		el.Text = p.data
		el.ModuleWidth = p.module
		el.Ratio = p.ratio
		el.BarHeight = p.barHeight
		if el.BarHeight <= 0 {
			el.BarHeight = p.barH
		}
		el.Interpret = p.interpret
		el.InterpretAbove = p.interpretAbove
		el.CheckDigit = p.checkDigit
		el.Code128Mode = p.code128Mode
		el.Magnification = p.magnification
		el.QRModel = p.qrModel
		if p.sym == model.SymQR {
			level, payload := splitQR(p.data)
			if p.qrEC != 0 {
				level = p.qrEC
			}
			// Field-data prefix wins when it is present, which splitQR reports
			// by returning a level only for a prefixed payload. Re-split so an
			// explicit "QA," prefix overrides the ^BQ parameter.
			if prefixed, body, ok := explicitQR(p.data); ok {
				level = prefixed
				payload = body
			}
			el.ErrorCorrection = level
			el.Text = payload
			if el.Text == "" {
				p.warn("^BQ", pos, "QR field has no data")
				return model.Element{}, false
			}
			if el.QRModel == 0 {
				el.QRModel = 2
			}
			if el.Magnification <= 0 {
				el.Magnification = p.module
			}
		}
		return el, true
	default:
		if !p.hasData || p.data == "" {
			return model.Element{}, false
		}
		el.Kind = model.KindText
		el.Text = p.data
		el.Command = "^FD"
		if p.fieldPos != 0 {
			el.Position = p.dataPos
		}
		el.FontID = p.fontID
		if p.fieldFont && p.fieldFontID != "" {
			el.FontID = p.fieldFontID
		}
		el.FontHeight = p.fontH
		el.FontWidth = p.fontW
		if p.fieldFont {
			if p.fieldH > 0 {
				el.FontHeight = p.fieldH
			}
			if p.fieldW > 0 {
				el.FontWidth = p.fieldW
			} else if p.fieldH > 0 {
				el.FontWidth = p.fieldH
			}
		}
		if el.FontHeight <= 0 {
			el.FontHeight = defaultFontHeight
		}
		if el.FontWidth <= 0 {
			el.FontWidth = el.FontHeight
		}
		el.Block = p.block
		return el, true
	}
}

func explicitQR(data string) (byte, string, bool) {
	if len(data) >= 4 && data[2] == ',' && isQRLevel(data[0]) && isQRMode(data[1]) {
		return data[0], data[3:], true
	}
	if len(data) >= 3 && data[1] == ',' && isQRLevel(data[0]) {
		return data[0], data[2:], true
	}
	return 0, "", false
}
