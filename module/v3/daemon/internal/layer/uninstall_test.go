package layer

// 卸载脚本 module/v3/uninstall.sh 与守护写下的清单、待恢复记录之间的约定：先用本包把配置层放到测试样本里，
// 再把真实 uninstall.sh 的设备路径换成测试样本路径，用 sh 执行。原 scripts/test_tj_layer.py 的「卸载撤下配置层」
// 「卸载补做待恢复」两项（随 shell 版 v2 删除迁到这里）。

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// hostPath 匹配脚本里残留的真实设备路径（/dev/null 除外）。
var hostPath = regexp.MustCompile(`(^|[\s"'=(:<>|])/(sys|proc|data|system|odm|vendor|dev/[^n\s]|dev/n[^u])[^\s"';)]*`)

func (f *fx) uninstall() {
	f.t.Helper()
	b, err := os.ReadFile("../../../uninstall.sh")
	if err != nil {
		f.t.Fatal(err)
	}
	u := string(b)
	for _, r := range [][2]string{
		{"/data/adb/xiaomi_charge_thermal", f.p("data")},
		{"/data/vendor/thermal/config", f.p("dst")},
		{"/sys/class/thermal/thermal_message/dynamic_tj", f.p("tm/dynamic_tj")},
		{"/sys/class/thermal/thermal_message/cpu_nolimit_temp", f.p("tm/nl")},
		{"/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove", f.p("tm/wtr")},
		{"/sys/class/thermal/cooling_device*", f.p("nocdev") + "*"},
		{"/dev/*/*/business-votable/curr_max", f.p("novote")},
		{"/data/adb/ksu/bin/resetprop /data/adb/magisk/resetprop", f.p("noresetprop")},
	} {
		if !strings.Contains(u, r[0]) {
			f.t.Fatalf("uninstall.sh 不再含 %s", r[0])
		}
		u = strings.ReplaceAll(u, r[0], r[1])
	}
	// 替换后不许再有真实设备路径：脚本新增的绝对路径会在测试里真的写到宿主机
	if m := hostPath.FindString(u); m != "" {
		f.t.Fatalf("uninstall.sh 有未替换的设备路径 %q，先把它加进上面的替换表", m)
	}
	script := "setprop() { echo x >> '" + f.p("restarts") + "'; }\nchattr() { :; }\n" + u
	cmd := exec.Command("sh")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		f.t.Fatalf("uninstall.sh: %v\n%s", err, out)
	}
}

func (f *fx) uninstallRestarts() int {
	b, _ := os.ReadFile(f.p("restarts"))
	return strings.Count(string(b), "\n")
}

func TestUninstallRemovesLayer(t *testing.T) {
	f := newFx(t)
	f.sync(1)
	f.write("tm/dynamic_tj", "105000\n")
	f.write("dst/extra.conf", "theirs")
	f.write("dst/.xtc.thermal-normal.conf.tmp", "")
	f.uninstall()
	got := s("left=%v dtj=%s man=%s restarts=%d", f.lsA(), f.dtj(), f.manYN(), f.uninstallRestarts())
	if want := "left=[extra.conf] dtj=95000 man=n restarts=1"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// 守护记下待恢复（文件已撤、服务重启没确认）后被卸载：卸载脚本补回写 95000 并重启服务，清掉记录
func TestUninstallCompletesPending(t *testing.T) {
	f := newFx(t)
	f.sync(1, "nogpu")
	f.sys.spOK = false
	f.tick(0, "base")
	f.write("tm/dynamic_tj", "105000\n")
	before := f.pf()
	f.uninstall()
	got := s("pending_before=%t dtj=%s restarts=%d pending_after=%s", before != "none", f.dtj(), f.uninstallRestarts(), f.pf())
	if want := "pending_before=true dtj=95000 restarts=1 pending_after=none"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
