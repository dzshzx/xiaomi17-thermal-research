package webuiagent

import (
	"slices"
	"testing"
)

func TestShlexSplit(t *testing.T) {
	for line, want := range map[string][]string{
		"click button '保 存'\n":         {"click", "button", "保 存"},
		`text switch "a \"b\" \x" # c`: {"text", "switch", `a "b" \x`},
		"a#b c\n":                      {"a"},
		`'' x\ y "" z`:                 {"", "x y", "", "z"},
		"   # only a comment\n":        nil,
		`eval 'document.title'`:        {"eval", "document.title"},
	} {
		got, err := shlexSplit(line)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("shlexSplit(%q) = %q, %v; want %q", line, got, err, want)
		}
	}
	for _, bad := range []string{`"open`, `x\`} {
		if _, err := shlexSplit(bad); err == nil {
			t.Errorf("shlexSplit(%q) accepted", bad)
		}
	}
}
