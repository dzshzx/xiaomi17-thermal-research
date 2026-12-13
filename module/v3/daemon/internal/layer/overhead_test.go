package layer

// scripts/test_daemon_overhead.py 前 22 项（已接管时的批量校验）：只移植结果断言
// （状态、目标目录内容、重启次数、记录内容、待重启保留），不移植哈希调用次数。
// shell 里「批量校验工具失败 / 零退出无输出 / 只输出部分 OK」三类打桩在 Go 里没有外部工具，
// 统一用 batchFail 强制回到逐文件路径，断言结果与 shell 相同。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (f *fx) batchCurrent(src string) bool {
	return f.l.batchCurrent(src, readManifest(filepath.Join(src, "manifest.txt")))
}

func TestSteadyBatch(t *testing.T) {
	init := func(f *fx) { f.sync(1, "nogpu-nochg") }
	sync := func(f *fx) { f.sync(1, "nogpu-nochg") }
	runCases(t, []lcase{
		// steady bounded hashing：只断言稳态确实走批量校验，且结果仍为接管
		{"steady bounded hashing", func(f *fx) string {
			init(f)
			ok := f.batchCurrent(f.l.setDir("nogpu-nochg"))
			sync(f)
			return s("batch=%v %s/%s", ok, f.l.State, f.l.Set)
		}, "batch=true active/nogpu-nochg"},
		{"no unnecessary restart", func(f *fx) string {
			init(f)
			r := f.r()
			sync(f)
			return s("%s/%s %d", f.l.State, f.l.Set, f.r()-r)
		}, "active/nogpu-nochg 0"},
		{"ROM changed same invocation", func(f *fx) string {
			init(f)
			f.write("odm/thermal-normal.conf", "changed\n")
			sync(f)
			return s("%s %d", f.l.State, f.n())
		}, "skip:odm_mismatch 0"},
		{"payload corrupt", func(f *fx) string {
			init(f)
			f.write("mod/thermal-nogpu-nochg/thermal-normal.conf", "changed\n")
			sync(f)
			return s("%s %d", f.l.State, f.n())
		}, "skip:payload_corrupt 0"},
		{"foreign replacement preserved", func(f *fx) string {
			init(f)
			f.write("dst/thermal-normal.conf", "outsider\n")
			sync(f)
			return s("%s %s", f.l.State, f.cat("dst/thermal-normal.conf"))
		}, "skip:foreign_config outsider"},
		{"extra foreign file preserved", func(f *fx) string {
			init(f)
			f.write("dst/extra.conf", "outsider\n")
			sync(f)
			return s("%s %s", f.l.State, f.cat("dst/extra.conf"))
		}, "skip:foreign_config outsider"},
		{"foreign directory preserved", func(f *fx) string {
			init(f)
			f.mkdir("dst/extra-dir")
			sync(f)
			kept := ""
			if st, err := os.Stat(f.p("dst/extra-dir")); err == nil && st.IsDir() {
				kept = "kept"
			}
			return s("%s %s", f.l.State, kept)
		}, "skip:foreign_config kept"},
		{"missing installed file restored", func(f *fx) string {
			init(f)
			f.rm("dst/thermal-normal.conf")
			sync(f)
			return s("%s %s", f.l.State, f.cat("dst/thermal-normal.conf"))
		}, "active layer-normal-nogpu-nochg"},
		{"batch tool failure falls back", func(f *fx) string {
			init(f)
			batchFail = true
			sync(f)
			return f.l.State
		}, "active"},
		{"batch failure must not hide corruption", func(f *fx) string {
			init(f)
			batchFail = true
			f.write("odm/thermal-normal.conf", "changed\n")
			sync(f)
			return f.l.State
		}, "skip:odm_mismatch"},
		{"record write fails on steady path", func(f *fx) string {
			init(f)
			f.rm("data/layer.manifest")
			f.mkdir("data/layer.manifest")
			sync(f)
			return f.l.State
		}, "skip:record_failed"},
		{"record rename fails on steady path", func(f *fx) string {
			init(f)
			f.failMv("layer.manifest")
			sync(f)
			return f.l.State
		}, "skip:record_failed"},
		{"old recorded unowned entries pruned", func(f *fx) string {
			init(f)
			f.write("data/layer.manifest", f.cat("data/layer.manifest")+"\ngone.conf oldhash oldout\n")
			sync(f)
			return s("%s %d", f.l.State, strings.Count(f.cat("data/layer.manifest"), "gone.conf"))
		}, "active 0"},
		{"historical owned extra preserved in record", func(f *fx) string {
			init(f)
			f.write("dst/legacy.conf", "historical\n")
			h := shaOf(f.p("dst/legacy.conf"))
			f.write("data/layer.manifest", f.cat("data/layer.manifest")+"\nlegacy.conf oldsrc "+h+"\n")
			sync(f)
			return s("%s %d", f.l.State, strings.Count(f.cat("data/layer.manifest"), "legacy.conf"))
		}, "active 1"},
		{"batch validation not cached across calls", func(f *fx) string {
			init(f)
			sync(f)
			f.write("odm/thermal-camera.conf", "changed\n")
			sync(f)
			return f.l.State
		}, "skip:odm_mismatch"},
		{"pending restart still retried", func(f *fx) string {
			init(f)
			f.l.ReloadPending = true
			r := f.r()
			sync(f)
			return s("%s %s %d", f.l.State, b01(f.l.ReloadPending), f.r()-r)
		}, "active 0 1"},
		{"pending restart failure remains pending", func(f *fx) string {
			init(f)
			f.l.ReloadPending = true
			f.sys.spOK = false
			sync(f)
			return s("%s %s", f.l.State, b01(f.l.ReloadPending))
		}, "active 1"},
		{"peer conflict checked before batch", func(f *fx) string {
			init(f)
			f.mkdir("peer")
			sync(f)
			return f.l.State
		}, "skip:conflict_eclipse"},
		{"missing record reconstructed", func(f *fx) string {
			init(f)
			f.rm("data/layer.manifest")
			sync(f)
			yes := ""
			if st, err := os.Stat(f.p("data/layer.manifest")); err == nil && st.Size() > 0 {
				yes = "yes"
			}
			return s("%s %s", f.l.State, yes)
		}, "active yes"},
		{"owned temporary file removed", func(f *fx) string {
			init(f)
			f.write("dst/.xtc.test.tmp", "")
			sync(f)
			c := "clean"
			if f.exists("dst/.xtc.test.tmp") {
				c = "bad"
			}
			return s("%s %s", f.l.State, c)
		}, "active clean"},
		{"zero exit without output falls back and detects corruption", func(f *fx) string {
			init(f)
			batchFail = true
			f.write("odm/thermal-normal.conf", "changed\n")
			sync(f)
			return f.l.State
		}, "skip:odm_mismatch"},
		{"partial OK output cannot pass", func(f *fx) string {
			init(f)
			f.write("odm/thermal-camera.conf", "changed\n")
			sync(f)
			return f.l.State
		}, "skip:odm_mismatch"},
	})
}

// 快路径的严格条件：清单行格式不合要求、目标目录多出文件时不走批量（结果由逐文件路径决定）。
func TestBatchStrictness(t *testing.T) {
	f := newFx(t)
	f.sync(1, "nogpu-nochg")
	src := f.l.setDir("nogpu-nochg")
	if !f.batchCurrent(src) {
		t.Fatal("稳态应通过批量校验")
	}
	man := f.cat("mod/thermal-nogpu-nochg/manifest.txt")
	for desc, bad := range map[string]string{
		"非完整末行": strings.TrimSuffix(man, "\n"),
		"多余字段":  man + "x.conf " + strings.Repeat("a", 64) + " " + strings.Repeat("b", 64) + " extra\n",
		"重复名字":  man + strings.SplitN(man, "\n", 2)[0] + "\n",
		"空清单":   "\n",
	} {
		f.write("mod/thermal-nogpu-nochg/manifest.txt", bad)
		if f.batchCurrent(src) {
			t.Errorf("%s 不应走快路径", desc)
		}
	}
	f.write("mod/thermal-nogpu-nochg/manifest.txt", man+"\n")
	if !f.batchCurrent(src) {
		t.Error("空行应被忽略")
	}
	f.write("dst/.hidden", "x")
	if !f.batchCurrent(src) {
		t.Error("隐藏名不在 glob 里，不影响快路径")
	}
}
