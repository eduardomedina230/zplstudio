package parser

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// maxGraphicBytes caps a decoded ^GF so a hostile payload cannot exhaust memory.
const maxGraphicBytes = 4 << 20

func decodeGraphic(format byte, rowBytes, totalBytes int, data string) ([]byte, string) {
	format = byte(strings.ToUpper(string(format))[0])
	switch format {
	case 'A', 'C':
	case 'B':
		return nil, "binary ^GF data is planned; this field was skipped"
	default:
		return nil, fmt.Sprintf("graphic format %q is not supported", string(format))
	}
	if rowBytes <= 0 {
		return nil, "graphic bytes per row must be positive"
	}
	if rowBytes > maxGraphicBytes {
		return nil, "graphic bytes per row is too large"
	}
	stripped := stripGraphicSpace(data)
	if stripped == "" {
		return nil, "graphic data is empty"
	}
	var raw []byte
	var warn string
	if isZ64(stripped) || isB64(stripped) {
		decoded, w, err := decodeZ64(stripped)
		if err != nil {
			return nil, err.Error()
		}
		raw = decoded
		warn = w
	} else {
		expanded, w := expandASCIIHex(stripped, rowBytes)
		if expanded == "" && w != "" {
			return nil, w
		}
		warn = w
		if len(expanded)%2 == 1 {
			expanded = expanded[:len(expanded)-1]
			warn = joinWarn(warn, "graphic hex length was odd and the last nibble was dropped")
		}
		var err error
		raw, err = hex.DecodeString(expanded)
		if err != nil {
			return nil, "graphic hex data could not be decoded"
		}
	}
	if len(raw) > maxGraphicBytes {
		raw = raw[:maxGraphicBytes]
		warn = joinWarn(warn, "graphic data was truncated to the size limit")
	}
	if totalBytes > 0 && len(raw) > totalBytes {
		raw = raw[:totalBytes]
	}
	if rem := len(raw) % rowBytes; rem != 0 {
		raw = raw[:len(raw)-rem]
		warn = joinWarn(warn, "graphic data did not fill the last row")
	}
	if len(raw) == 0 {
		return nil, joinWarn(warn, "graphic data decoded to zero rows")
	}
	if totalBytes > 0 && len(raw) < totalBytes {
		warn = joinWarn(warn, "graphic data is shorter than the declared byte count")
	}
	return raw, warn
}

func stripGraphicSpace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\n', '\r', '\v', '\f':
			continue
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func isZ64(s string) bool {
	return len(s) >= 5 && strings.EqualFold(s[:5], ":Z64:")
}

func isB64(s string) bool {
	return len(s) >= 5 && strings.EqualFold(s[:5], ":B64:")
}

func decodeZ64(s string) ([]byte, string, error) {
	zlibOn := isZ64(s)
	parts := strings.Split(s, ":")
	// ["", "Z64", payload, crc]
	if len(parts) < 4 || parts[2] == "" {
		return nil, "", fmt.Errorf("graphic %s payload is incomplete", strings.ToUpper(parts[safe(parts, 1)]))
	}
	payload := parts[2]
	crcText := parts[3]
	var warn string
	if len(crcText) >= 4 && isHexString(crcText[:4]) {
		want := strings.ToUpper(crcText[:4])
		got := fmt.Sprintf("%04X", crc16XMODEM([]byte(payload)))
		if want != got {
			warn = fmt.Sprintf("graphic CRC mismatch (got %s, declared %s); the image was still decoded", got, want)
		}
	} else {
		warn = "graphic payload has no CRC"
	}
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(payload)
	}
	if err != nil {
		return nil, "", fmt.Errorf("graphic base64 payload could not be decoded")
	}
	if !zlibOn {
		return raw, warn, nil
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, "", fmt.Errorf("graphic zlib header is invalid")
	}
	defer zr.Close()
	limited := io.LimitReader(zr, maxGraphicBytes+1)
	out, err := io.ReadAll(limited)
	if err != nil {
		return nil, "", fmt.Errorf("graphic zlib data could not be inflated")
	}
	if len(out) > maxGraphicBytes {
		return nil, "", fmt.Errorf("inflated graphic exceeds the size limit")
	}
	return out, warn, nil
}

func safe(parts []string, i int) int {
	if i < len(parts) {
		return i
	}
	return 0
}

func isHexString(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isHex(s[i]) {
			return false
		}
	}
	return s != ""
}

func crc16XMODEM(data []byte) uint16 {
	var crc uint16
	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// expandASCIIHex applies Zebra's ASCII graphic compression.
// G–Y repeat the following hex nibble 1–19 times, g–z repeat it 20–400
// in steps of 20, comma fills the rest of the row with 0, exclamation fills
// it with F, and colon repeats the previous row.
func expandASCIIHex(data string, rowBytes int) (string, string) {
	if isPureHex(data) {
		return strings.ToUpper(data), ""
	}
	rowLen := rowBytes * 2
	var rows []string
	var row strings.Builder
	var warn string
	repeat := 0
	last := ""

	flush := func(line string) bool {
		if len(rows) >= maxGraphicBytes/rowBytes+1 {
			warn = joinWarn(warn, "graphic data was truncated to the size limit")
			return false
		}
		rows = append(rows, line)
		last = line
		return true
	}

	for i := 0; i < len(data); i++ {
		c := data[i]
		switch {
		case c >= 'G' && c <= 'Y':
			repeat += int(c - 'F')
		case c >= 'g' && c <= 'z':
			repeat += int(c-'f') * 20
		case c == ',' || c == '!':
			if repeat != 0 {
				warn = joinWarn(warn, "graphic repeat count was discarded at a row marker")
				repeat = 0
			}
			fill := byte('0')
			if c == '!' {
				fill = 'F'
			}
			if row.Len() > rowLen {
				warn = joinWarn(warn, "graphic row is longer than bytes per row")
				return "", warn
			}
			line := row.String() + strings.Repeat(string(fill), rowLen-row.Len())
			row.Reset()
			if !flush(line) {
				return strings.Join(rows, ""), warn
			}
		case c == ':':
			if repeat != 0 || row.Len() != 0 {
				warn = joinWarn(warn, "graphic line-repeat marker was inside a row")
				repeat = 0
				row.Reset()
				continue
			}
			if last == "" {
				warn = joinWarn(warn, "graphic line-repeat marker had no previous row")
				continue
			}
			if !flush(last) {
				return strings.Join(rows, ""), warn
			}
		case isHex(c):
			count := repeat
			if count == 0 {
				count = 1
			}
			repeat = 0
			if count > maxGraphicBytes*2 {
				count = maxGraphicBytes * 2
				warn = joinWarn(warn, "graphic repeat count was capped")
			}
			upper := strings.ToUpper(string(c))
			row.WriteString(strings.Repeat(upper, count))
			for row.Len() >= rowLen {
				line := row.String()[:rowLen]
				rest := row.String()[rowLen:]
				row.Reset()
				row.WriteString(rest)
				if !flush(line) {
					return strings.Join(rows, ""), warn
				}
			}
		default:
			warn = joinWarn(warn, fmt.Sprintf("graphic data ignored byte %q", c))
		}
	}
	if repeat != 0 {
		warn = joinWarn(warn, "graphic data ended with a dangling repeat count")
	}
	if row.Len() > 0 {
		if row.Len() < rowLen {
			row.WriteString(strings.Repeat("0", rowLen-row.Len()))
			warn = joinWarn(warn, "graphic last row was padded with zeros")
		}
		line := row.String()
		if len(line) > rowLen {
			line = line[:rowLen]
		}
		flush(line)
	}
	return strings.Join(rows, ""), warn
}

func isPureHex(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isHex(s[i]) {
			return false
		}
	}
	return true
}

func joinWarn(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + "; " + b
}

func parseGFArgs(args string) (format byte, binaryCount, total, rowBytes int, data string, err string) {
	s := strings.TrimLeft(args, " \t\r\n")
	format = 'A'
	if s != "" && ((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= 'a' && s[0] <= 'z')) {
		format = s[0]
		if format >= 'a' && format <= 'z' {
			format -= 'a' - 'A'
		}
		s = s[1:]
	}
	nums := [3]int{}
	for i := 0; i < 3; i++ {
		s = strings.TrimLeft(s, " \t\r\n")
		if strings.HasPrefix(s, ",") {
			s = strings.TrimLeft(s[1:], " \t\r\n")
		}
		n, rest, ok := leadingInt(s)
		if !ok {
			return 0, 0, 0, 0, "", "graphic command is missing a numeric parameter"
		}
		nums[i] = n
		s = rest
	}
	s = strings.TrimLeft(s, " \t\r\n")
	if strings.HasPrefix(s, ",") {
		s = s[1:]
	}
	return format, nums[0], nums[1], nums[2], s, ""
}
