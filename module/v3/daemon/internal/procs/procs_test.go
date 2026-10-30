package procs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

func TestDaemonPIDs(t *testing.T) {
	d := t.TempDir()
	e := paths.Env{Sysroot: d, ModDir: "/data/adb/modules/xiaomi17_charge_thermal"}
	bin := e.ModFile(paths.DaemonBinary)
	mk := func(pid, cmd string, comm string) {
		p := filepath.Join(d, "proc", pid)
		os.MkdirAll(p, 0o755)
		os.WriteFile(filepath.Join(p, "cmdline"), []byte(cmd), 0o644)
		if comm != "" {
			os.WriteFile(filepath.Join(p, "comm"), []byte(comm+"\n"), 0o644)
		}
	}
	mk("12", bin+"\x00", "xtcd")
	mk("7", bin+"\x00ctl\x00status\x00", "xtcd")
	mk("300", "/system/bin/sh\x00"+bin+"\x00", "sh")
	mk("45", bin+"\x00daemon\x00", "xtcd")
	mk("900", "/vendor/bin/mi_thermald\x00", "mi_thermald")
	// v2 shell 守护（原地升级时仍在运行）：/system/bin/sh <模块目录>/run.sh；其他模块目录下的 run.sh 不算
	mk("77", "/system/bin/sh\x00"+e.ModFile("run.sh")+"\x00", "sh")
	mk("78", "/system/bin/sh\x00/data/adb/modules/other/run.sh\x00", "sh")
	os.MkdirAll(filepath.Join(d, "proc", "self"), 0o755)
	got := DaemonPIDs(e)
	if len(got) != 3 || got[0] != 12 || got[1] != 45 || got[2] != 77 {
		t.Errorf("DaemonPIDs = %v", got)
	}
	if !IsDaemon(e, 12) || IsDaemon(e, 7) || IsDaemon(e, 300) || IsDaemon(e, 999) || !IsDaemon(e, 77) || IsDaemon(e, 78) {
		t.Error("IsDaemon")
	}
	if p := PIDsOf(e, "mi_thermald"); len(p) != 1 || p[0] != 900 {
		t.Errorf("PIDsOf = %v", p)
	}
	if !Exists(e, 12) || Exists(e, 13) {
		t.Error("Exists")
	}
}
