package webuiagent

import "strings"

// shlexSplit splits a script line like POSIX shell words, the rules of
// Python's shlex.split(line, comments=True): single quotes are literal,
// a backslash inside double quotes escapes only " and \, a backslash
// elsewhere escapes any character, and # starts a comment, also inside a word.
func shlexSplit(s string) ([]string, error) {
	var words []string
	var tok strings.Builder
	inWord, quoted := false, false
	rs := []rune(s)
	emit := func() {
		if inWord || quoted {
			words = append(words, tok.String())
		}
		tok.Reset()
		inWord, quoted = false, false
	}
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			emit()
		case c == '#':
			emit()
			for i < len(rs) && rs[i] != '\n' {
				i++
			}
		case c == '\\':
			if i+1 >= len(rs) {
				return nil, agentErr("脚本行解析失败：No escaped character")
			}
			i++
			tok.WriteRune(rs[i])
			inWord = true
		case c == '\'' || c == '"':
			end, err := quote(rs, i, &tok)
			if err != nil {
				return nil, err
			}
			i, inWord, quoted = end, true, true
		default:
			tok.WriteRune(c)
			inWord = true
		}
	}
	emit()
	return words, nil
}

// quote copies the quoted text that starts at rs[start] into tok and returns
// the index of the closing quote.
func quote(rs []rune, start int, tok *strings.Builder) (int, error) {
	q := rs[start]
	for i := start + 1; i < len(rs); i++ {
		c := rs[i]
		switch {
		case c == q:
			return i, nil
		case q == '"' && c == '\\':
			if i+1 >= len(rs) {
				return 0, agentErr("脚本行解析失败：No escaped character")
			}
			i++
			if rs[i] != '"' && rs[i] != '\\' {
				tok.WriteRune('\\')
			}
			tok.WriteRune(rs[i])
		default:
			tok.WriteRune(c)
		}
	}
	return 0, agentErr("脚本行解析失败：No closing quotation")
}
