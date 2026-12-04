package parser

import (
	"strings"
	"unicode/utf8"

	"github.com/eduardomedina230/zplstudio/internal/model"
)

// Command is one ZPL command as it appeared in the source.
type Command struct {
	Name     string `json:"command"`
	Position int    `json:"position"`
}

type token struct {
	prefix byte
	code   string
	args   string
	pos    int
}

// Lex splits ZPL into commands. ^CC, ~CC, ^CT and ~CT change the prefixes
// used for every command that follows.
func Lex(input string) ([]token, []model.Warning) {
	input = strings.TrimPrefix(input, "\uFEFF")
	caret := byte('^')
	tilde := byte('~')
	var tokens []token
	var warnings []model.Warning
	i := 0
	n := len(input)
	for i < n {
		c := input[i]
		if c != caret && c != tilde {
			if isSpace(c) {
				i++
				continue
			}
			start := i
			for i < n && input[i] != caret && input[i] != tilde {
				i++
			}
			warnings = append(warnings, model.Warning{
				Position: start,
				Message:  "skipped unexpected bytes between commands",
			})
			continue
		}
		prefix := c
		pos := i
		i++
		if i >= n {
			warnings = append(warnings, model.Warning{
				Command:  string(prefix),
				Position: pos,
				Message:  "truncated command",
			})
			break
		}
		code, used := readCode(input[i:])
		i += used
		if code == "CC" || code == "CT" {
			ch, next, ok := readPrefixChange(input[i:], caret, tilde)
			i += next
			tok := token{prefix: prefix, code: code, pos: pos}
			if ok {
				tok.args = string(ch)
				if code == "CC" {
					caret = ch
				} else {
					tilde = ch
				}
				if caret == tilde {
					warnings = append(warnings, model.Warning{
						Command:  string(prefix) + code,
						Position: pos,
						Message:  "caret and tilde prefixes are now the same character",
					})
				}
			} else {
				warnings = append(warnings, model.Warning{
					Command:  string(prefix) + code,
					Position: pos,
					Message:  "prefix change is missing its new character",
				})
			}
			tokens = append(tokens, tok)
			continue
		}
		argStart := i
		for i < n && input[i] != caret && input[i] != tilde {
			i++
		}
		tokens = append(tokens, token{
			prefix: prefix,
			code:   code,
			args:   input[argStart:i],
			pos:    pos,
		})
	}
	return tokens, warnings
}

func readCode(s string) (string, int) {
	if s == "" {
		return "", 0
	}
	if s[0] == 'A' || s[0] == 'a' {
		if len(s) > 1 && isFontID(s[1]) {
			return strings.ToUpper(s[:1]) + upperByte(s[1]), 2
		}
		return strings.ToUpper(s[:1]), 1
	}
	if len(s) > 1 && isCodeChar(s[1]) {
		return strings.ToUpper(s[:2]), 2
	}
	return strings.ToUpper(s[:1]), 1
}

func upperByte(c byte) string {
	if c == '@' {
		return "@"
	}
	return strings.ToUpper(string(c))
}

func isFontID(c byte) bool {
	return isCodeChar(c) || c == '@'
}

func isCodeChar(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

// readPrefixChange reads the single-character argument of ^CC or ^CT.
// The returned index is relative to the start of the full input when start
// is the absolute index; callers pass the remaining slice, so the index is
// relative to that slice. The lexer adds it to the current cursor.
func readPrefixChange(rest string, caret, tilde byte) (byte, int, bool) {
	i := 0
	for i < len(rest) && isSpace(rest[i]) {
		i++
	}
	if i < len(rest) && rest[i] == ',' {
		i++
		for i < len(rest) && isSpace(rest[i]) {
			i++
		}
	}
	if i >= len(rest) {
		return 0, i, false
	}
	c := rest[i]
	if c == caret || c == tilde {
		return 0, i, false
	}
	// Prefixes are a single byte. Reject a multibyte rune so we do not
	// split a UTF-8 character and treat its tail as a command.
	if c >= utf8.RuneSelf {
		return 0, i, false
	}
	return c, i + 1, true
}
