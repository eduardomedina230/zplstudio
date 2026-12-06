package render

import (
	"fmt"
	"image"
	"strings"
)

// Code 128 as a Zebra encodes it. In ^BC mode N, the default, the printer
// does not optimize: it starts in subset B and changes subset only where the
// data says so with invocation codes (">;" start C, ">5" switch to C, and so
// on). Mode A picks subsets itself; mode D is GS1-128 with a leading FNC1.

const (
	c128CodeC  = 99
	c128CodeB  = 100
	c128CodeA  = 101
	c128FNC1   = 102
	c128StartA = 103
	c128StartB = 104
	c128StartC = 105
	c128Stop   = 106
)

// c128Widths holds the bar and space widths, in modules, of each symbol
// value. 106 is the stop pattern, which has a final 2-module bar.
var c128Widths = [107]string{
	"212222", "222122", "222221", "121223", "121322", "131222", "122213", "122312", "132212", "221213",
	"221312", "231212", "112232", "122132", "122231", "113222", "123122", "123221", "223211", "221132",
	"221231", "213212", "223112", "312131", "311222", "321122", "321221", "312212", "322112", "322211",
	"212123", "212321", "232121", "111323", "131123", "131321", "112313", "132113", "132311", "211313",
	"231113", "231311", "112133", "112331", "132131", "113123", "113321", "133121", "313121", "211331",
	"231131", "213113", "213311", "213131", "311123", "311321", "331121", "312113", "312311", "332111",
	"314111", "221411", "431111", "111224", "111422", "121124", "121421", "141122", "141221", "112214",
	"112412", "122114", "122411", "142112", "142211", "241211", "221114", "413111", "241112", "134111",
	"111242", "121142", "121241", "114212", "124112", "124211", "411212", "421112", "421211", "212141",
	"214121", "412121", "111143", "111341", "131141", "114113", "114311", "411113", "411311", "113141",
	"114131", "311141", "411131", "211412", "211214", "211232", "2331112",
}

type c128Encoder struct {
	values []int
	subset byte // 'A', 'B', or 'C'
}

func (e *c128Encoder) start(subset byte) {
	e.subset = subset
	switch subset {
	case 'A':
		e.values = append(e.values, c128StartA)
	case 'C':
		e.values = append(e.values, c128StartC)
	default:
		e.values = append(e.values, c128StartB)
	}
}

func (e *c128Encoder) switchTo(subset byte) {
	if e.subset == subset {
		return
	}
	e.subset = subset
	switch subset {
	case 'A':
		e.values = append(e.values, c128CodeA)
	case 'C':
		e.values = append(e.values, c128CodeC)
	default:
		e.values = append(e.values, c128CodeB)
	}
}

// char encodes one character in subset A or B, switching when the character
// is not in the current one.
func (e *c128Encoder) char(c byte) error {
	switch {
	case c >= 128:
		return fmt.Errorf("byte 0x%02X is not in Code 128", c)
	case c < 32:
		e.switchTo('A')
		e.values = append(e.values, int(c)+64)
	case c >= 96:
		e.switchTo('B')
		e.values = append(e.values, int(c)-32)
	default:
		if e.subset == 'C' {
			e.switchTo('B')
		}
		e.values = append(e.values, int(c)-32)
	}
	return nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// encodeCode128 returns the symbol values (start through data, without the
// check symbol and stop) and the human-readable text.
func encodeCode128(data string, mode byte) ([]int, string, error) {
	if data == "" {
		return nil, "", fmt.Errorf("barcode field has no data")
	}
	switch mode {
	case 'A', 'U':
		return encodeCode128Auto(data, false)
	case 'D':
		return encodeCode128Auto(data, true)
	default:
		return encodeCode128Invoked(data)
	}
}

// encodeCode128Invoked is mode N: subset B unless invocation codes say
// otherwise. Invocation codes are not printed in the interpretation line.
func encodeCode128Invoked(data string) ([]int, string, error) {
	e := &c128Encoder{}
	i := 0
	switch {
	case strings.HasPrefix(data, ">9"):
		e.start('A')
		i = 2
	case strings.HasPrefix(data, ">;"):
		e.start('C')
		i = 2
	case strings.HasPrefix(data, ">:"):
		e.start('B')
		i = 2
	default:
		e.start('B')
	}
	var human strings.Builder
	for i < len(data) {
		c := data[i]
		if c == '>' && i+1 < len(data) {
			if v, ok := e.invocation(data[i+1]); ok {
				if v >= 0 {
					e.values = append(e.values, v)
				}
				if data[i+1] == '0' {
					human.WriteByte('>')
				}
				i += 2
				continue
			}
		}
		if e.subset == 'C' {
			if i+1 < len(data) && isDigit(c) && isDigit(data[i+1]) {
				e.values = append(e.values, int(c-'0')*10+int(data[i+1]-'0'))
				human.WriteString(data[i : i+2])
				i += 2
				continue
			}
			// A lone digit or a letter cannot go in subset C.
			e.switchTo('B')
		}
		if err := e.char(c); err != nil {
			return nil, "", err
		}
		human.WriteByte(c)
		i++
	}
	return e.values, human.String(), nil
}

// invocation handles ">x". It returns the value to add (-1 when the code
// only changes the subset) and whether x is an invocation code.
func (e *c128Encoder) invocation(x byte) (int, bool) {
	switch x {
	case '0': // ">"
		if e.subset == 'C' {
			e.switchTo('B')
		}
		return int('>') - 32, true
	case '=': // "~"
		if e.subset != 'B' {
			e.switchTo('B')
		}
		return int('~') - 32, true
	case '1':
		return 95, true
	case '2':
		return 96, true
	case '3':
		return 97, true
	case '4':
		return 98, true
	case '5':
		e.switchTo('C')
		return -1, true
	case '6':
		if e.subset == 'B' {
			return 100, true // FNC4
		}
		e.switchTo('B')
		return -1, true
	case '7':
		if e.subset == 'A' {
			return 101, true // FNC4
		}
		e.switchTo('A')
		return -1, true
	case '8':
		return c128FNC1, true
	case '9':
		e.switchTo('A')
		return -1, true
	case ':':
		e.switchTo('B')
		return -1, true
	case ';':
		e.switchTo('C')
		return -1, true
	default:
		return 0, false
	}
}

// encodeCode128Auto picks subsets to keep the symbol short: subset C for
// runs of digits long enough to pay for the switch. gs1 adds the leading
// FNC1 of GS1-128 and leaves the parentheses of application identifiers
// out of the bars.
func encodeCode128Auto(data string, gs1 bool) ([]int, string, error) {
	human := data
	if gs1 {
		data = strings.NewReplacer("(", "", ")", "", " ", "").Replace(data)
		if data == "" {
			return nil, "", fmt.Errorf("barcode field has no data")
		}
	}
	e := &c128Encoder{}
	run := digitRun(data, 0)
	switch {
	case run >= 4 || (run == len(data) && run >= 2 && run%2 == 0):
		e.start('C')
	case data[0] < 32:
		e.start('A')
	default:
		e.start('B')
	}
	if gs1 {
		e.values = append(e.values, c128FNC1)
	}
	for i := 0; i < len(data); {
		run := digitRun(data, i)
		atEnd := i+run == len(data)
		if e.subset == 'C' || run >= 6 || (atEnd && run >= 4) {
			if run >= 2 {
				if run%2 == 1 && e.subset != 'C' {
					// The odd digit goes first, in the current subset.
					if err := e.char(data[i]); err != nil {
						return nil, "", err
					}
					i++
					run--
				}
				e.switchTo('C')
				for ; run >= 2; run -= 2 {
					e.values = append(e.values, int(data[i]-'0')*10+int(data[i+1]-'0'))
					i += 2
				}
				continue
			}
		}
		if err := e.char(data[i]); err != nil {
			return nil, "", err
		}
		i++
	}
	return e.values, human, nil
}

func digitRun(s string, i int) int {
	n := 0
	for i+n < len(s) && isDigit(s[i+n]) {
		n++
	}
	return n
}

// code128Checksum is the modulo-103 check symbol.
func code128Checksum(values []int) int {
	sum := values[0]
	for i, v := range values[1:] {
		sum += (i + 1) * v
	}
	return sum % 103
}

// code128Image draws the symbol one dot per module and one row tall, with
// the check symbol and stop pattern appended.
func code128Image(values []int) *image.Paletted {
	all := append(append([]int(nil), values...), code128Checksum(values), c128Stop)
	modules := 0
	for _, v := range all {
		for _, w := range c128Widths[v] {
			modules += int(w - '0')
		}
	}
	img := image.NewPaletted(image.Rect(0, 0, modules, 1), monoPalette)
	x := 0
	for _, v := range all {
		for k, w := range c128Widths[v] {
			n := int(w - '0')
			if k%2 == 0 {
				for j := range n {
					img.SetColorIndex(x+j, 0, 1)
				}
			}
			x += n
		}
	}
	return img
}
