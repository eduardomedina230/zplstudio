package parser

import (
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

func splitQR(data string) (byte, string) {
	if len(data) >= 4 && data[2] == ',' && isQRLevel(data[0]) && isQRMode(data[1]) {
		return data[0], data[3:]
	}
	if len(data) >= 3 && data[1] == ',' && isQRLevel(data[0]) {
		return data[0], data[2:]
	}
	return 'M', data
}

func isQRLevel(c byte) bool {
	switch c {
	case 'L', 'l', 'M', 'm', 'Q', 'q', 'H', 'h':
		return true
	default:
		return false
	}
}

func isQRMode(c byte) bool {
	switch c {
	case 'A', 'a', 'M', 'm':
		return true
	default:
		return false
	}
}
