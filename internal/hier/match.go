package hier

import (
	"regexp"
	"strings"
	"unicode"
)

// TextMatcher matches text with a query as typed: it matches text that holds
// the query as it stands, or that the query matches as a regular expression.
// So names such as g[0] find themselves, "^u_.*alu$" works, and a half-typed
// expression is just text. As vim's smartcase, case is ignored unless the
// query has a capital, not counting those of escapes such as \S.
func TextMatcher(query string) func(string) bool {
	literal := LiteralMatcher(query)
	if query == "" || regexp.QuoteMeta(query) == query {
		return literal
	}
	flags := ""
	if foldsCase(query) {
		flags = "(?i)"
	}
	re, err := regexp.Compile(flags + query)
	if err != nil {
		return literal
	}
	return func(s string) bool { return literal(s) || re.MatchString(s) }
}

// LiteralMatcher matches text holding the query, with smartcase; * and # use
// it, as what they search for is a name and not a pattern.
func LiteralMatcher(query string) func(string) bool {
	fold := foldsCase(query)
	if fold {
		query = strings.ToLower(query)
	}
	return func(s string) bool {
		if query == "" {
			return false
		}
		if fold {
			s = strings.ToLower(s)
		}
		return strings.Contains(s, query)
	}
}

func foldsCase(query string) bool {
	escaped := false
	for _, r := range query {
		if !escaped && unicode.IsUpper(r) {
			return false
		}
		escaped = !escaped && r == '\\'
	}
	return true
}

// Query is a search: its text, and whether that is a name to be found as it
// stands rather than a pattern.
type Query struct {
	Text    string
	Literal bool
}

// Matcher matches a piece of text.
func (q Query) Matcher() func(string) bool {
	if q.Literal {
		return LiteralMatcher(q.Text)
	}
	return TextMatcher(q.Text)
}

// IsPath reports whether the query names a place in the hierarchy, and so is
// matched against full paths: it has a dot, other than one a pattern repeats,
// as in ".*".
func (q Query) IsPath() bool {
	if q.Literal {
		return strings.Contains(q.Text, ".")
	}
	escaped := false
	for i := 0; i < len(q.Text); i++ {
		c := q.Text[i]
		if c == '.' && (escaped || i+1 == len(q.Text) || !strings.ContainsRune("*+?{", rune(q.Text[i+1]))) {
			return true
		}
		escaped = !escaped && c == '\\'
	}
	return false
}
