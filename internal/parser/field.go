package parser

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func trimField(s string) string {
	for len(s) > 0 {
		c := s[len(s)-1]
		if c != '\n' && c != '\r' {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}

func unescapeHex(data []byte, indicator byte) []byte {
	if indicator == 0 || len(data) == 0 {
		return data
	}
	out := make([]byte, 0, len(data))
	for i := 0; i < len(data); i++ {
		if data[i] == indicator && i+2 < len(data) && isHex(data[i+1]) && isHex(data[i+2]) {
			out = append(out, hexVal(data[i+1])<<4|hexVal(data[i+2]))
			i += 2
			continue
		}
		out = append(out, data[i])
	}
	return out
}

func decodeField(data string, ci int, hexIndicator *byte) (string, string) {
	raw := []byte(trimField(data))
	if hexIndicator != nil {
		raw = unescapeHex(raw, *hexIndicator)
	}
	if ci == 28 {
		if utf8.Valid(raw) {
			return string(raw), ""
		}
		return replaceInvalidUTF8(raw), "field data is not valid UTF-8 for ^CI28"
	}
	// Every other ^CI value is read as ISO-8859-1. Named code pages are planned.
	runes := make([]rune, len(raw))
	for i, b := range raw {
		runes[i] = rune(b)
	}
	return string(runes), ""
}

func replaceInvalidUTF8(raw []byte) string {
	var b strings.Builder
	for len(raw) > 0 {
		r, size := utf8.DecodeRune(raw)
		b.WriteRune(r)
		raw = raw[size:]
	}
	return b.String()
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func hexVal(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	default:
		return 0
	}
}

// qrFieldData splits QR field data the way a printer does. Its first three
// characters are a header — error correction level, input mode, and a comma,
// as in "QA," — and are never encoded, even when they are not a valid header:
// some senders put three throwaway letters there on purpose. The level comes
// from the header when it is valid, else from ^BQ, else Q.
func qrFieldData(data string, param byte) (level byte, payload, warn string) {
	level = 'Q'
	if param != 0 {
		level = param
	}
	if len(data) < 3 {
		return level, "", "QR field data is shorter than its 3-character header (such as QA,)"
	}
	if isQRLevel(data[0]) {
		level = data[0]
	}
	payload = data[3:]
	if data[2] != ',' {
		warn = fmt.Sprintf("QR field data starts with %q, which the printer reads as its header (such as QA,) and does not encode", data[:3])
	}
	if data[1] == 'M' || data[1] == 'm' {
		// Manual input names the character mode of the data that follows.
		switch {
		case strings.HasPrefix(payload, "N"), strings.HasPrefix(payload, "A"):
			payload = payload[1:]
		case len(payload) >= 5 && payload[0] == 'B':
			payload = payload[5:]
		default:
			warn = "QR manual input mode is drawn as automatic"
		}
	}
	return level, payload, warn
}

func isQRLevel(c byte) bool {
	switch c {
	case 'L', 'l', 'M', 'm', 'Q', 'q', 'H', 'h':
		return true
	default:
		return false
	}
}
