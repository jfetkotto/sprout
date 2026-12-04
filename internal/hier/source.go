package hier

// BlockEnd returns the line (1-based) that closes the statement starting on
// line from: the end, endcase or join that brings its begin, case or fork
// back to the depth it started at, or for a statement without one, its
// semicolon. An else straight after either carries the statement on, as in
// "if (a) begin ... end else begin ... end". It returns 0 if the text runs
// out first.
//
// It reads the text as tokens rather than lines, so an "end" that closes an
// enclosing generate block on the next line is not taken as part of the
// statement, and comments and strings that hold such words are skipped.
func BlockEnd(lines []string, from int) int {
	depth, parens := 0, 0
	pending := 0 // the line that closed the statement, if nothing else follows
	inComment := false
	for ln := from; ln <= len(lines); ln++ {
		rs := []rune(lines[ln-1])
		for i := 0; i < len(rs); {
			r := rs[i]
			switch {
			case inComment:
				if r == '*' && i+1 < len(rs) && rs[i+1] == '/' {
					inComment = false
					i++
				}
				i++
				continue
			case r == '/' && i+1 < len(rs) && rs[i+1] == '/':
				i = len(rs)
				continue
			case r == '/' && i+1 < len(rs) && rs[i+1] == '*':
				inComment = true
				i += 2
				continue
			case r == ' ' || r == '\t' || r == '\r':
				i++
				continue
			}
			// A token: whatever it is, if the statement had closed, this
			// either carries it on (else) or shows that it had ended.
			word := ""
			start := i
			switch {
			case r == '"':
				for i++; i < len(rs) && rs[i] != '"'; i++ {
					if rs[i] == '\\' {
						i++
					}
				}
				i++
			case r == '\\': // an escaped identifier runs to white space
				for i < len(rs) && rs[i] != ' ' && rs[i] != '\t' {
					i++
				}
			case isIdentStart(r):
				for i < len(rs) && (isIdentStart(rs[i]) || rs[i] >= '0' && rs[i] <= '9' || rs[i] == '$') {
					i++
				}
				word = string(rs[start:i])
			default:
				i++
			}
			if pending > 0 {
				if word != "else" {
					return pending
				}
				pending = 0
				continue
			}
			switch {
			case word == "begin" || word == "case" || word == "casez" || word == "casex" || word == "fork":
				depth++
			case word == "end" || word == "endcase" || word == "join" || word == "join_any" || word == "join_none":
				depth--
				if depth <= 0 {
					pending = ln
				}
			case r == '(' && word == "":
				parens++
			case r == ')' && word == "":
				parens--
			case r == ';' && depth == 0 && parens == 0:
				pending = ln
			}
		}
	}
	return pending
}

func isIdentStart(r rune) bool {
	return r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// SourceFile is the file a node's contents are written in: its module's,
// or for a generate block, the file it is in.
func (n *Node) SourceFile() string {
	if n == nil {
		return ""
	}
	if n.DefFile != "" {
		return n.DefFile
	}
	return n.File
}

// SourceRange is the lines (1-based) of a logic cell's source in lines,
// the text of its file: from its first line to the one that closes it.
// The syntax tree records only where each statement starts, so the end is
// found in the text. It is 0, 0 if the text does not reach the cell.
func (c *Cell) SourceRange(lines []string) (from, to int) {
	from, to = c.SourceLines()
	if from < 1 || from > len(lines) {
		return 0, 0
	}
	return from, max(to, min(BlockEnd(lines, from), len(lines)))
}
