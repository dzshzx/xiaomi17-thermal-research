package webuiagent

import (
	"slices"
	"testing"
)

func TestSplitWords(t *testing.T) {
	for line, want := range map[string][]string{
		"click button '保 存'\n":                  {"click", "button", "保 存"},
		`text switch "a \"b\" \x \$" # c`:       {"text", "switch", `a "b" \x $`},
		"a#b c\n":                               {"a#b", "c"},
		`'' x\ y "" z`:                          {"", "x y", "", "z"},
		"   # only a comment\n":                 nil,
		"\n":                                    nil,
		`eval 'document.querySelector("#t").x'`: {"eval", `document.querySelector("#t").x`},
		`click button "CPU 上限第 2 档" --contains`: {"click", "button", "CPU 上限第 2 档", "--contains"},
		"viewport 393 852 3\r\n":                {"viewport", "393", "852", "3"},
		`eval ~x*{a,b}`:                         {"eval", "~x*{a,b}"},
	} {
		got, err := splitWords(line)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("splitWords(%q) = %q, %v; want %q", line, got, err, want)
		}
	}
	for _, bad := range []string{`"open`, `eval $x`, "eval \"a`b`\"", `click a; click b`, `click a > f`, `eval f(1)`, `x=1 click a`, `click a &`} {
		if _, err := splitWords(bad); err == nil {
			t.Errorf("splitWords(%q) accepted", bad)
		}
	}
}
