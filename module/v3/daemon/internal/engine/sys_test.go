package engine

// docs/daemon-v3.md 验收记录：2026-10-30 两次把真实 mi_thermald 重启了——一次是 Debian 里跑对照测试
// （能看见手机 /system），一次是在 Android 上跑隔离实例（PATH 里就有 /system/bin）。这里锁定条件：
// 设了 XTC_SYSROOT 时，外部命令只能来自 XTC_TOOLBIN，否则什么都不执行。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/nodes"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// 真机分支：没有 ToolBin、没有 Sysroot 时优先 /system/bin（存在的话），否则按 PATH 查。
func TestToolUsesSystemBinOnlyOnDevice(t *testing.T) {
	want := "setprop"
	if nodes.IsFile("/system/bin/setprop") {
		want = "/system/bin/setprop"
	}
	if got, ok := (&realSys{env: paths.Env{}}).tool("setprop"); !ok || got != want {
		t.Fatalf("真机模式应为 %q，得到 %q（ok=%v）", want, got, ok)
	}
}

// 测试模式：只认 XTC_TOOLBIN 里的模拟程序；没有模拟程序就不执行。
func TestToolRequiresToolBinInTestMode(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "setprop")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, ok := (&realSys{env: paths.Env{Sysroot: t.TempDir(), ToolBin: dir}}).tool("setprop"); !ok || got != stub {
		t.Fatalf("应使用替身 %q，得到 %q（ok=%v）", stub, got, ok)
	}
	if got, ok := (&realSys{env: paths.Env{Sysroot: t.TempDir(), ToolBin: dir}}).tool("restorecon"); ok {
		t.Fatalf("没有替身时不应执行，得到 %q", got)
	}
	if got, ok := (&realSys{env: paths.Env{Sysroot: t.TempDir()}}).tool("setprop"); ok {
		t.Fatalf("只设 sysroot 而未给 ToolBin 时不应执行，得到 %q", got)
	}
}

// 测试模式的 Setprop 不落到宿主 PATH：即使 PATH 里有一个会留下痕迹的 setprop，也不能被执行。
func TestSetpropIgnoresHostPathInTestMode(t *testing.T) {
	dir := t.TempDir()
	mark := filepath.Join(dir, "called")
	script := "#!/bin/sh\nprintf '%s' \"$*\" > " + mark + "\n"
	if err := os.WriteFile(filepath.Join(dir, "setprop"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if err := (&realSys{env: paths.Env{Sysroot: t.TempDir()}}).Setprop("ctl.restart", "mi_thermald"); err != nil {
		t.Fatalf("Setprop 不应报错: %v", err)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("PATH 里的 setprop 被执行了：测试模式必须隔离宿主命令")
	}
}

// 给了 ToolBin 时模拟程序被调用，参数原样传递。
func TestSetpropUsesToolBin(t *testing.T) {
	dir := t.TempDir()
	mark := filepath.Join(dir, "args")
	script := "#!/bin/sh\nprintf '%s' \"$*\" > " + mark + "\n"
	if err := os.WriteFile(filepath.Join(dir, "setprop"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "/nonexistent")
	s := &realSys{env: paths.Env{Sysroot: t.TempDir(), ToolBin: dir}}
	if err := s.Setprop("persist.sys.xtc_test", "1"); err != nil {
		t.Fatalf("Setprop 失败: %v", err)
	}
	b, err := os.ReadFile(mark)
	if err != nil {
		t.Fatalf("替身未被调用: %v", err)
	}
	if got := strings.TrimSpace(string(b)); got != "persist.sys.xtc_test 1" {
		t.Fatalf("参数为 %q", got)
	}
}
