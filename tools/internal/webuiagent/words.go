package webuiagent

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// splitWords splits one script line into words with the quoting rules of the
// POSIX shell: blanks separate words, single quotes keep everything, double
// quotes keep everything except that a backslash escapes $ ` " and \, a
// backslash elsewhere keeps the next character, and # at the start of a word
// begins a comment. A line is one simple command. Nothing is expanded:
// $ and ` outside single quotes, and operators such as ; | & < > ( ), are
// errors (put such text in single quotes); ~, * and braces stay as written.
func splitWords(line string) ([]string, error) {
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	f, err := syntax.NewParser(syntax.Variant(syntax.LangPOSIX)).Parse(strings.NewReader(line), "")
	if err != nil {
		return nil, agentErr("脚本行解析失败：" + err.Error())
	}
	if len(f.Stmts) == 0 {
		return nil, nil
	}
	st := f.Stmts[0]
	call, ok := st.Cmd.(*syntax.CallExpr)
	if len(f.Stmts) > 1 || !ok || st.Negated || st.Background || len(st.Redirs) > 0 || len(call.Assigns) > 0 {
		return nil, agentErr("脚本行只能是一条简单命令，; | & < > ( ) 之类的字符要放进引号：" + strings.TrimSpace(line))
	}
	words := make([]string, len(call.Args))
	for i, w := range call.Args {
		var b strings.Builder
		for _, p := range w.Parts {
			if !unquote(&b, p) {
				return nil, agentErr("脚本行不展开 $ 与 `，要原样传入就放进单引号：" + strings.TrimSpace(line))
			}
		}
		words[i] = b.String()
	}
	return words, nil
}

// unquote writes the text of one word part with its quotes and escapes
// removed; false for a part that would expand.
func unquote(b *strings.Builder, p syntax.WordPart) bool {
	switch p := p.(type) {
	case *syntax.Lit:
		unescape(b, p.Value, "")
	case *syntax.SglQuoted:
		if p.Dollar {
			return false
		}
		b.WriteString(p.Value)
	case *syntax.DblQuoted:
		if p.Dollar {
			return false
		}
		for _, q := range p.Parts {
			lit, ok := q.(*syntax.Lit)
			if !ok {
				return false
			}
			unescape(b, lit.Value, "$`\"\\")
		}
	default:
		return false
	}
	return true
}

// unescape writes s with each backslash removed that escapes the following
// character: any character when special is empty (outside quotes), else only
// one of special. A backslash before a newline joins the lines.
func unescape(b *strings.Builder, s, special string) {
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		switch next := s[i+1]; {
		case next == '\n':
			i++
		case special == "" || strings.IndexByte(special, next) >= 0:
			i++
			b.WriteByte(next)
		default:
			b.WriteByte('\\')
		}
	}
}
