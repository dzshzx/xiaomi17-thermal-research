package webuiagent

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// splitWords 按 POSIX shell 引号规则将一行脚本拆分为参数词：空白分隔词，单引号内原样保留，
// 双引号内除反斜杠转义 `$`、“ ` “、`"` 与 `\` 外均原样保留，引号外反斜杠保留下一字符，
// 词首的 `#` 开启注释。每行只能是一条简单命令，不做任何展开：单引号外的 `$` 与 “ ` “
// 以及 `;`、`|`、`&`、`<`、`>`、`(`、`)` 等操作符均报错（需放入单引号）；`~`、`*` 与花括号保持原样。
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

// unquote 去除单个词片段的引号与转义并写入 b；遇到需要展开的片段时返回 false。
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

// unescape 去除 s 中转义后继字符的反斜杠并写入 b：special 为空（引号外）时转义任意字符，
// 否则仅转义 special 中的字符。
func unescape(b *strings.Builder, s, special string) {
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		switch next := s[i+1]; {
		case special == "" || strings.IndexByte(special, next) >= 0:
			i++
			b.WriteByte(next)
		default:
			b.WriteByte('\\')
		}
	}
}
