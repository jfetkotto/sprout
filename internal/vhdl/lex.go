// Package vhdl reads the declarations of VHDL source that say what an entity
// looks like from outside: its generics and ports, and the packages their
// types come from. Architectures, and everything else, are passed over. It
// writes each entity as an empty SystemVerilog module (see Stubs), so that the
// rest of sprout needs to know nothing of VHDL.
package vhdl

import "strings"

type tokKind uint8

const (
	tEOF    tokKind = iota
	tIdent          // a name or a reserved word, extended names included
	tNumber         // decimal or based
	tString         // "..." or a bit string such as x"FF"
	tChar           // '0'
	tPunct
)

type token struct {
	kind tokKind
	// text is as written; low is text in lower case, which is how VHDL
	// compares everything but extended identifiers and literals.
	text, low string
	line      int // from 0
}

// is reports whether the token is the reserved word or punctuation s, which is
// given in lower case.
func (t token) is(s string) bool { return (t.kind == tIdent || t.kind == tPunct) && t.low == s }

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80 }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isWord(c byte) bool   { return isLetter(c) || isDigit(c) || c == '_' }

// lex splits source into tokens. It accepts anything: what it does not know
// becomes punctuation, for the parser to pass over.
func lex(src string) []token {
	var out []token
	line := 0
	emit := func(k tokKind, from, to int) {
		text := src[from:to]
		low := strings.ToLower(text)
		if k == tIdent && text != "" && text[0] == '\\' {
			low = text
		}
		out = append(out, token{kind: k, text: text, low: low, line: line})
	}
	// until is the end of what starts at from and runs to the next c, on the
	// same line.
	until := func(from int, c byte) int {
		for i := from; i < len(src) && src[i] != '\n'; i++ {
			if src[i] == c {
				return i + 1
			}
		}
		return from
	}
	for i := 0; i < len(src); {
		c := src[i]
		next := byte(0)
		if i+1 < len(src) {
			next = src[i+1]
		}
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			i++
		case c == '-' && next == '-':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '/' && next == '*':
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return out
			}
			line += strings.Count(src[i:i+2+end], "\n")
			i += end + 4
		case isLetter(c):
			j := i + 1
			for j < len(src) && isWord(src[j]) {
				j++
			}
			// A bit string: x"FF", ub"01" and the like.
			if j < len(src) && src[j] == '"' && j-i <= 2 {
				if end := until(j+1, '"'); end > j+1 {
					emit(tString, i, end)
					i = end
					continue
				}
			}
			emit(tIdent, i, j)
			i = j
		case isDigit(c):
			j := i + 1
			for j < len(src) && (isWord(src[j]) || src[j] == '.' && j+1 < len(src) && isDigit(src[j+1])) {
				j++
			}
			if j < len(src) && src[j] == '#' { // 16#FF#
				if end := until(j+1, '#'); end > j+1 {
					j = end
					for j < len(src) && isWord(src[j]) {
						j++
					}
				}
			}
			emit(tNumber, i, j)
			i = j
		case c == '"':
			end := until(i+1, '"')
			if end == i+1 {
				emit(tPunct, i, end)
			} else {
				emit(tString, i, end)
			}
			i = end
		case c == '\\':
			end := until(i+1, '\\')
			if end == i+1 {
				emit(tPunct, i, end)
			} else {
				emit(tIdent, i, end)
			}
			i = end
		case c == '\'':
			// '0' is a character, unless the quote is that of an attribute,
			// which follows a name or a closing bracket.
			attribute := len(out) > 0 && (out[len(out)-1].kind == tIdent || out[len(out)-1].text == ")")
			if !attribute && i+2 < len(src) && src[i+2] == '\'' && next != '\n' {
				emit(tChar, i, i+3)
				i += 3
				continue
			}
			emit(tPunct, i, i+1)
			i++
		default:
			n := 1
			switch string([]byte{c, next}) {
			case "**", ":=", "<=", ">=", "=>", "<>", "/=":
				n = 2
			}
			emit(tPunct, i, i+n)
			i += n
		}
	}
	return out
}
