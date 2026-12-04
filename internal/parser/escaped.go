package parser

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// unescapeCopiedZPL undoes the escaping ZPL picks up when it is copied out of
// a JSON payload, a log line, or source code: a single line with literal \n
// sequences, often wrapped in double quotes. Printers would choke on that
// text, but it is a common way for people to get hold of a label.
//
// It only acts when the input has no real line breaks and does contain a
// literal \n, so ordinary ZPL is left alone. Escapes other than \n \r \t \"
// \\ \/ and \uXXXX are kept as they are, so ZPL's own \& line break in ^FB
// field data survives.
func unescapeCopiedZPL(input string) (string, bool) {
	s := strings.TrimSpace(input)
	if strings.ContainsAny(s, "\r\n") || !strings.Contains(s, `\n`) {
		return input, false
	}
	if len(s) >= 2 && s[0] == '"' && (s[1] == '^' || s[1] == '~') {
		s = s[1:]
	}
	if strings.HasSuffix(s, `"`) && !strings.HasSuffix(s, `\"`) {
		s = s[:len(s)-1]
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 == len(s) {
			b.WriteByte(c)
			continue
		}
		switch next := s[i+1]; next {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case '"', '\\', '/':
			b.WriteByte(next)
		case 'u':
			if i+6 <= len(s) {
				if n, err := strconv.ParseUint(s[i+2:i+6], 16, 32); err == nil {
					b.WriteRune(rune(n))
					i += 5
					continue
				}
			}
			b.WriteByte(c)
			continue
		default:
			b.WriteByte(c)
			continue
		}
		i++
	}
	out := b.String()
	if !utf8.ValidString(out) {
		return input, false
	}
	return out, true
}
