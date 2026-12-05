package parser

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

// maxSerialCopies caps how many ^PQ copies of one serialized label are
// rendered. The copies are pages of a preview, so a print run of thousands
// is shown by its first few.
const maxSerialCopies = 50

// maxExtraCopies caps the copies added across one Parse, so many small
// serialized labels cannot multiply the parsed size.
const maxExtraCopies = 1000

// cmdSN is ^SNv,n,z: a field whose data is v, counting by n on each copy.
// It stands in for ^FD.
func (p *parser) cmdSN(tok token) {
	args := strings.Split(trimField(tok.args), ",")
	start := strings.TrimSpace(args[0])
	if start == "" {
		start = "1"
	}
	step := 1
	if len(args) > 1 && strings.TrimSpace(args[1]) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(args[1]))
		if err != nil {
			p.warn("^SN", tok.pos, "serial increment is not a number; 1 is used")
		} else {
			step = n
		}
	}
	zeros := len(args) > 2 && strings.EqualFold(strings.TrimSpace(args[2]), "Y")
	if p.hasData {
		p.warn("^SN", tok.pos, "^SN replaced the field data")
	}
	p.data = start
	p.hasData = true
	p.dataPos = tok.pos
	p.serial = &model.Serial{Numbered: true, Step: step, LeadingZeros: zeros}
}

// cmdSF is ^SFa,b: after ^FD, the data positions under mask a advance by b on
// each copy.
func (p *parser) cmdSF(tok token) {
	mask, inc, _ := strings.Cut(trimField(tok.args), ",")
	if mask == "" {
		p.warn("^SF", tok.pos, "serialization mask is empty and was ignored")
		return
	}
	inc = strings.TrimSpace(inc)
	if inc == "" {
		inc = "1"
	}
	p.serial = &model.Serial{Mask: mask, Increment: inc}
}

// cmdPQ is ^PQq,p,r,o. Only the quantity and the replicates of each serial
// number change what is drawn.
func (p *parser) cmdPQ(tok token) {
	sc := p.scan(tok)
	if q, ok := sc.integer(); ok && q > 0 {
		p.quantity = q
	}
	_, _ = sc.integer()
	if r, ok := sc.integer(); ok && r > 0 {
		p.replicates = r
	}
}

// serialCopies is the closed label as it prints. A label whose fields count
// (^SN, ^SF) prints differently on each ^PQ copy, so each copy is its own
// label. Identical copies are drawn once.
func (p *parser) serialCopies() []model.Label {
	serialized := false
	for _, el := range p.label.Elements {
		if el.Serial != nil {
			serialized = true
			break
		}
	}
	if !serialized || p.quantity <= 1 {
		return []model.Label{p.label}
	}
	copies := p.quantity
	if copies > maxSerialCopies {
		p.warn("^PQ", p.labelStart, fmt.Sprintf("only the first %d serialized copies are drawn", maxSerialCopies))
		copies = maxSerialCopies
	}
	if left := maxExtraCopies - p.extraCopies; copies-1 > left {
		p.warn("^PQ", p.labelStart, fmt.Sprintf("the input asks for more than %d serialized copies; the rest are not drawn", maxExtraCopies))
		copies = left + 1
	}
	p.extraCopies += copies - 1
	per := max(p.replicates, 1)
	out := make([]model.Label, copies)
	for i := range copies {
		label := p.label
		label.Elements = make([]model.Element, len(p.label.Elements))
		for j, el := range p.label.Elements {
			if el.Serial != nil {
				el.Text = advanceSerial(el.Text, el.Serial, i/per)
			}
			label.Elements[j] = el
		}
		out[i] = label
	}
	return out
}

// advanceSerial returns data as it prints on the steps-th serial number.
func advanceSerial(data string, s *model.Serial, steps int) string {
	if steps == 0 {
		return data
	}
	if s.Numbered {
		return advanceNumber(data, s.Step*steps, s.LeadingZeros)
	}
	out := []byte(data)
	for range min(steps, 100000) {
		addMasked(out, s.Mask, s.Increment)
	}
	return string(out)
}

// advanceNumber adds delta to the digits at the end of data. With
// leadingZeros the number keeps its width; without it, the number is
// printed plainly.
func advanceNumber(data string, delta int, leadingZeros bool) string {
	end := len(data)
	start := end
	for start > 0 && data[start-1] >= '0' && data[start-1] <= '9' {
		start--
	}
	if start == end {
		return data
	}
	digits := data[start:end]
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return data
	}
	n += int64(delta)
	if n < 0 {
		n = 0
	}
	num := strconv.FormatInt(n, 10)
	if leadingZeros && len(num) < len(digits) {
		num = strings.Repeat("0", len(digits)-len(num)) + num
	}
	return data[:start] + num
}

// addMasked adds inc to data once. The mask and the increment line up with
// the right end of data; each mask character names the base of its position:
// D decimal, H hex, O octal, A letters, N digits then letters, % skipped.
// Lowercase mask letters write lowercase. A carry out of the leftmost masked
// position is dropped, so the field wraps.
func addMasked(data []byte, mask, inc string) {
	carry := 0
	for k := 1; k <= len(mask) && k <= len(data); k++ {
		m := mask[len(mask)-k]
		pos := len(data) - k
		add := carry
		if k <= len(inc) {
			add += digitValue(inc[len(inc)-k], m)
		}
		base, ok := maskBase(m)
		if !ok || add == 0 {
			// Nothing reaches this position, so it keeps its character
			// (and its case).
			continue
		}
		v := digitValue(data[pos], m) + add
		carry = v / base
		data[pos] = digitChar(v%base, m)
	}
}

func maskBase(m byte) (int, bool) {
	switch m {
	case 'D', 'd':
		return 10, true
	case 'H', 'h':
		return 16, true
	case 'O', 'o':
		return 8, true
	case 'A', 'a':
		return 26, true
	case 'N', 'n':
		return 36, true
	default:
		return 0, false
	}
}

func digitValue(c, m byte) int {
	if m == 'A' || m == 'a' {
		switch {
		case c >= 'A' && c <= 'Z':
			return int(c - 'A')
		case c >= 'a' && c <= 'z':
			return int(c - 'a')
		case c >= '0' && c <= '9':
			return int(c - '0')
		}
		return 0
	}
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'A' && c <= 'Z':
		return int(c-'A') + 10
	case c >= 'a' && c <= 'z':
		return int(c-'a') + 10
	}
	return 0
}

func digitChar(v int, m byte) byte {
	lower := m >= 'a' && m <= 'z'
	if m == 'A' || m == 'a' {
		if lower {
			return byte('a' + v)
		}
		return byte('A' + v)
	}
	if v < 10 {
		return byte('0' + v)
	}
	if lower {
		return byte('a' + v - 10)
	}
	return byte('A' + v - 10)
}
