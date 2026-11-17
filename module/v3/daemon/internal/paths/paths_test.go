package paths

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// 安装钩子 customize.sh 调用的 clean.sh 与守护各有一份废弃清单，两份必须相同。
func TestObsoleteFilesMatchCleanSh(t *testing.T) {
	b, err := os.ReadFile("../../../clean.sh")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), "OBSOLETE_FILES=\"")
	if !ok {
		t.Fatal("clean.sh 里没有 OBSOLETE_FILES=\"")
	}
	list, _, ok := strings.Cut(rest, "\"")
	if !ok {
		t.Fatal("clean.sh 的 OBSOLETE_FILES 没有结束引号")
	}
	if got := strings.Fields(list); !slices.Equal(got, ObsoleteFiles) {
		t.Errorf("clean.sh 的 OBSOLETE_FILES 是 %q，paths.ObsoleteFiles 是 %q", got, ObsoleteFiles)
	}
}
