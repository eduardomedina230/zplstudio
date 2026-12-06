package parser

import (
	"errors"
	"strconv"
	"strings"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

// maxParam is the largest magnitude ZPL allows for any numeric command
// parameter (^FO, ^GB, ^PW, ^BC height, and so on all top out at 32000).
// Clamping here keeps hostile values from reaching the renderer.
const maxParam = 32000

type scanner struct {
	s       string
	clamped bool
}

func newScanner(s string) *scanner {
	return &scanner{s: strings.Trim(s, " \t\r\n")}
}

func (p *scanner) skipSep() {
	p.s = strings.TrimLeft(p.s, " \t")
	if strings.HasPrefix(p.s, ",") {
		p.s = strings.TrimLeft(p.s[1:], " \t")
	}
}

func (p *scanner) empty() bool {
	return strings.Trim(p.s, " \t\r\n") == ""
}

func (p *scanner) rest() string {
	return strings.Trim(p.s, " \t\r\n")
}

func (p *scanner) orientation() (model.Orientation, bool) {
	p.s = strings.TrimLeft(p.s, " \t")
	if p.s == "" {
		return model.OrientN, false
	}
	var o model.Orientation
	switch p.s[0] {
	case 'N', 'n':
		o = model.OrientN
	case 'R', 'r':
		o = model.OrientR
	case 'I', 'i':
		o = model.OrientI
	case 'B', 'b':
		o = model.OrientB
	default:
		return model.OrientN, false
	}
	p.s = p.s[1:]
	p.skipSep()
	return o, true
}

func (p *scanner) integer() (int, bool) {
	p.s = strings.TrimLeft(p.s, " \t")
	n, rest, ok := leadingInt(p.s)
	if !ok {
		if strings.HasPrefix(p.s, ",") {
			// An empty parameter keeps its default and still takes its place.
			p.skipSep()
		}
		return 0, false
	}
	p.s = rest
	p.skipSep()
	if n > maxParam {
		n = maxParam
		p.clamped = true
	} else if n < -maxParam {
		n = -maxParam
		p.clamped = true
	}
	return n, true
}

func (p *scanner) float() (float64, bool) {
	p.s = strings.TrimLeft(p.s, " \t")
	n, rest, ok := leadingFloat(p.s)
	if !ok {
		if strings.HasPrefix(p.s, ",") {
			// An empty parameter keeps its default and still takes its place.
			p.skipSep()
		}
		return 0, false
	}
	p.s = rest
	p.skipSep()
	if n > maxParam {
		n = maxParam
		p.clamped = true
	} else if n < -maxParam {
		n = -maxParam
		p.clamped = true
	}
	return n, true
}

func (p *scanner) yesNo() (bool, bool) {
	p.s = strings.TrimLeft(p.s, " \t")
	if p.s == "" {
		return false, false
	}
	c := p.s[0]
	switch c {
	case 'Y', 'y', 'N', 'n':
		p.s = p.s[1:]
		p.skipSep()
		return c == 'Y' || c == 'y', true
	case ',':
		// An empty parameter keeps its default and still takes its place.
		p.skipSep()
		return false, false
	default:
		return false, false
	}
}

// letter reads a one-letter parameter, uppercased, and moves past it.
// An empty parameter returns 0.
func (p *scanner) letter() byte {
	p.s = strings.TrimLeft(p.s, " \t")
	if p.s == "" {
		return 0
	}
	c := p.s[0]
	if c == ',' {
		p.skipSep()
		return 0
	}
	p.s = p.s[1:]
	p.skipSep()
	if c >= 'a' && c <= 'z' {
		c -= 'a' - 'A'
	}
	return c
}

func (p *scanner) justify() (model.Justify, bool) {
	p.s = strings.TrimLeft(p.s, " \t")
	if p.s == "" {
		return model.JustifyLeft, false
	}
	var j model.Justify
	switch p.s[0] {
	case 'L', 'l', '0':
		j = model.JustifyLeft
	case 'C', 'c':
		j = model.JustifyCenter
	case 'R', 'r', '1':
		j = model.JustifyRight
	case 'J', 'j', '2':
		j = model.JustifyJustified
	default:
		return model.JustifyLeft, false
	}
	p.s = p.s[1:]
	p.skipSep()
	return j, true
}

func (p *scanner) colorBlack() (bool, bool) {
	p.s = strings.TrimLeft(p.s, " \t")
	if p.s == "" {
		return true, false
	}
	switch p.s[0] {
	case 'B', 'b', 'W', 'w':
		black := p.s[0] == 'B' || p.s[0] == 'b'
		p.s = p.s[1:]
		p.skipSep()
		return black, true
	default:
		return true, false
	}
}

func leadingInt(s string) (int, string, bool) {
	if s == "" {
		return 0, s, false
	}
	i := 0
	if s[0] == '+' || s[0] == '-' {
		i++
	}
	startDigits := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == startDigits {
		return 0, s, false
	}
	n, err := strconv.Atoi(s[:i])
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, s, false
	}
	// On overflow Atoi returns the nearest int, which callers then clamp.
	return n, s[i:], true
}

func leadingFloat(s string) (float64, string, bool) {
	if s == "" {
		return 0, s, false
	}
	i := 0
	if s[0] == '+' || s[0] == '-' {
		i++
	}
	start := i
	sawDigit := false
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		sawDigit = true
		i++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			sawDigit = true
			i++
		}
	}
	if !sawDigit || i == start {
		return 0, s, false
	}
	n, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return 0, s, false
	}
	return n, s[i:], true
}
