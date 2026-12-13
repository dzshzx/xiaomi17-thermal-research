package layer

// shell 测试之外的补充：日志文案逐行对照、数据文件格式、discover_tj 分类、tj_curve_eval 回差、启动日志行、
// Tj 保险边界、所有权记录的读取失败与重复核对、配置层同步的放置与回滚分支。
// TestLogLinesMatchShell 的日志期望值取自把同一操作序列交给 shell 版（test_tj_layer.py 的 prelude+FUNCS+tail）跑出的 $D/log；
// 其余用例的期望值按 Go 版现行行为写定，没有与 shell 版对照。

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/nodes"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

func TestLogLinesMatchShell(t *testing.T) {
	cases := []struct {
		name string
		run  func(f *fx)
		want []string
	}{
		{"接管、保险、ROM 变化、关闭", func(f *fx) {
			f.tick(1, "base")
			f.step()
			f.write("z/cpu/temp", "108000\n")
			f.steps(3)
			f.write("z/cpu/temp", "90000\n")
			f.steps(31)
			f.write("odm/thermal-camera.conf", "changed\n")
			f.tick(1, "nogpu")
			f.write("dst/extra.conf", "x\n")
			f.tick(1, "base")
			f.rm("dst/extra.conf")
			f.write("odm/thermal-camera.conf", "stock-camera")
			f.tick(0, "base")
		}, []string{
			"layer: applied 2 files (base)",
			"layer: off/ -> active/base",
			"tj: dynamic_tj 95000 -> 105000 (armed)",
			"tj: guard trip (tj=108000 >= 107000 for 4s)",
			"tj: dynamic_tj 105000 -> 95000 (guard)",
			"tj: guard re-armed (tj=90000 <= 95000 for 60s)",
			"tj: dynamic_tj 95000 -> 105000 (armed)",
			"layer: reverted 2 files",
			"layer: skip:odm_mismatch odm: thermal-camera.conf",
			"layer: active/base -> skip:odm_mismatch/",
			"layer: skip:odm_mismatch odm: thermal-camera.conf",
			"layer: skip:odm_mismatch/ -> off/",
		}},
		{"恢复失败与退避", func(f *fx) {
			f.sync(1, "nogpu")
			f.l.lay.want = "1:nogpu"
			f.sys.spOK = false
			f.tick(0, "base")
			f.tick(0, "base")
			f.dtjBad()
			f.ticks(30, 0, "base")
		}, []string{
			"layer: applied 2 files (nogpu)",
			"layer: reverted 2 files",
			"layer: mi_thermald restart not confirmed (attempt 1); next attempt in ~30s",
			"layer: active/nogpu -> error:restore/",
			"layer: dynamic_tj 95000 not confirmed after revert; will retry",
			"layer: mi_thermald restart not confirmed (attempt 2); next attempt in ~60s",
			"layer: dynamic_tj 95000 not confirmed after revert; will retry",
		}},
		{"降频点校正与失读", func(f *fx) {
			f.sync(1)
			f.tr()
			f.steps(5)
			f.lose()
			f.steps(2)
			f.write("z/cpu/temp", "60000\n")
			f.step()
		}, []string{
			"layer: applied 2 files (base)",
			"tj: dynamic_tj 95000 -> 105000 (armed)",
			"tj: trip mismatch 1 (want 105000): fixed 1 failed 0",
			"tj: no valid chip temperature; factory threshold until readings return",
			"tj: dynamic_tj 105000 -> 95000 (fault)",
			"tj: chip temperature readings back (tj=60000)",
			"tj: dynamic_tj 95000 -> 105000 (armed)",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFx(t)
			c.run(f)
			if !reflect.DeepEqual(f.log.lines, c.want) {
				t.Errorf("got:\n  %s\nwant:\n  %s", strings.Join(f.log.lines, "\n  "), strings.Join(c.want, "\n  "))
			}
		})
	}
}

func TestDataFileFormats(t *testing.T) {
	f := newFx(t)
	f.sync(1, "nogpu")
	// layer.manifest：四套模块清单合并后 sort -u
	var all []string
	for _, set := range []string{"thermal", "thermal-nogpu", "thermal-nochg", "thermal-nogpu-nochg"} {
		all = append(all, strings.Split(strings.TrimSpace(f.cat("mod/"+set+"/manifest.txt")), "\n")...)
	}
	want := uniqSorted(all)
	if got := f.cat("data/layer.manifest") + "\n"; got != strings.Join(want, "\n")+"\n" {
		t.Errorf("layer.manifest:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
	// layer.pending：dtj=0|1 td=0|1，带换行
	f.l.ReloadPending = true
	f.l.PendSave()
	if b, _ := os.ReadFile(f.p("data/layer.pending")); string(b) != "dtj=0 td=1\n" {
		t.Errorf("layer.pending = %q", b)
	}
	f.l.lay.rsDTJ = true
	f.l.PendSave()
	if b, _ := os.ReadFile(f.p("data/layer.pending")); string(b) != "dtj=1 td=1\n" {
		t.Errorf("layer.pending = %q", b)
	}
	f.newDaemon()
	if f.l.State != "error:restore" || !f.l.lay.rsDTJ || !f.l.ReloadPending {
		t.Errorf("PendLoad: %s %v %v", f.l.State, f.l.lay.rsDTJ, f.l.ReloadPending)
	}
	if last := f.log.lines[len(f.log.lines)-1]; last != "layer: pending restore from previous run (dtj=1 td=1)" {
		t.Errorf("log %q", last)
	}
	// 两项都为 0 的旧标记：读取后删除，不进 error:restore
	f.write("data/layer.pending", "dtj=0 td=0\n")
	f.newDaemon()
	if f.l.State != "off" || f.exists("data/layer.pending") {
		t.Errorf("zero pending: %s %v", f.l.State, f.exists("data/layer.pending"))
	}
	// 复制后的所有者、不可变位与 restorecon 都经 Sys
	if len(f.sys.restorecon) == 0 || f.sys.restorecon[0] != f.p("dst") || len(f.sys.chown) != 2 || len(f.sys.chattr) != 2 {
		t.Errorf("sys calls: restorecon=%v chown=%d chattr=%d", f.sys.restorecon, len(f.sys.chown), len(f.sys.chattr))
	}
	if st, _ := os.Stat(f.p("dst/thermal-normal.conf")); st.Mode().Perm() != 0o771 {
		t.Errorf("mode %v", st.Mode())
	}
}

func uniqSorted(in []string) []string {
	m := map[string]bool{}
	var out []string
	for _, s := range in {
		if !m[s] {
			m[s] = true
			out = append(out, s)
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func TestDiscoverTJ(t *testing.T) {
	root := t.TempDir()
	zones := []struct {
		dir, typ     string
		trip0, trip2 bool
	}{
		{"thermal_zone0", "cpu-0-0-0", false, false},
		{"thermal_zone1", "cpu-1-2-1", false, false},
		{"thermal_zone10", "cpullc-0", false, true}, // cpullc 不进降频点清单
		{"thermal_zone2", "gpuss-0", false, true},
		{"thermal_zone3", "nsphmx-1", false, true},
		{"thermal_zone4", "cpu-hw-trip-0", true, false},
		{"thermal_zone5", "cpu-hw-trip-1", true, false},
		{"thermal_zone6", "battery", false, false},
		{"thermal_zone7", "gpuss-1", false, false}, // 没有 trip_point_2_temp
		{"thermal_zone8", "cpu-2-0", false, false},
	}
	base := filepath.Join(root, "sys/class/thermal")
	for _, z := range zones {
		d := filepath.Join(base, z.dir)
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "type"), []byte(z.typ+"\n"), 0o644)
		if z.trip0 {
			_ = os.WriteFile(filepath.Join(d, "trip_point_0_temp"), []byte("95000\n"), 0o644)
		}
		if z.trip2 {
			_ = os.WriteFile(filepath.Join(d, "trip_point_2_temp"), []byte("95000\n"), 0o644)
		}
	}
	l := New(paths.Env{Sysroot: root}, &fakeLog{}, &fakeSys{}, nil)
	l.DiscoverTJ(nodes.ZoneTypes(l.Env))
	z := func(n, leaf string) string { return filepath.Join(base, n, leaf) }
	wantZones := []string{z("thermal_zone0", "temp"), z("thermal_zone1", "temp"), z("thermal_zone10", "temp"),
		z("thermal_zone2", "temp"), z("thermal_zone3", "temp"), z("thermal_zone7", "temp")}
	wantCPU := []string{z("thermal_zone0", "temp"), z("thermal_zone1", "temp")}
	wantTrips := []string{z("thermal_zone2", "trip_point_2_temp"), z("thermal_zone3", "trip_point_2_temp"),
		z("thermal_zone4", "trip_point_0_temp"), z("thermal_zone5", "trip_point_0_temp")}
	if !reflect.DeepEqual(l.tj.zones, wantZones) {
		t.Errorf("zones %v", l.tj.zones)
	}
	if !reflect.DeepEqual(l.tj.cpuZones, wantCPU) {
		t.Errorf("cpu %v", l.tj.cpuZones)
	}
	if !reflect.DeepEqual(l.tj.trips, wantTrips) {
		t.Errorf("trips %v", l.tj.trips)
	}
	if l.HWTrip0 != z("thermal_zone4", "temp") || l.GTrip != z("thermal_zone2", "trip_point_2_temp") {
		t.Errorf("hwtrip=%s gtrip=%s", l.HWTrip0, l.GTrip)
	}
	if l.DynTJPath != filepath.Join(root, "sys/class/thermal/thermal_message/dynamic_tj") {
		t.Errorf("dyntj %s", l.DynTJPath)
	}
}

// tj_max_v / tj_cpu_max_v 的 `read -r _v` 语义：只看第一行、要以换行结尾、必须全是数字。
func TestMaxReadSemantics(t *testing.T) {
	d := t.TempDir()
	vals := map[string]string{"a": "61000\n", "b": "  70000 \n", "c": "-5\n", "d": "80000", "e": "x1\n",
		"f": "50000\n99000\n", "g": "", "h": "\n"}
	var ps []string
	for k, v := range vals {
		_ = os.WriteFile(filepath.Join(d, k), []byte(v), 0o644)
		ps = append(ps, filepath.Join(d, k))
	}
	ps = append(ps, filepath.Join(d, "missing"))
	l := New(paths.Env{}, &fakeLog{}, &fakeSys{}, nil)
	l.tj.cpuZones = ps
	if m := l.CPUMax(); m == nil || *m != 70000 {
		t.Errorf("CPUMax = %v", m)
	}
	l.tj.cpuZones = []string{filepath.Join(d, "c"), filepath.Join(d, "d"), filepath.Join(d, "g")}
	if m := l.CPUMax(); m != nil {
		t.Errorf("CPUMax invalid = %v", *m)
	}
}

func TestTJCurveEval(t *testing.T) {
	f := newFx(t)
	f.cfg.TJCurve = "90000:2000000/3000000 95000:1500000"
	f.cfg.TJCurveHyst = 3000
	v := func(n int64) *int64 { return &n }
	seq := []struct {
		t    *int64
		hit  bool
		th   int64
		v0   int64
		desc string
	}{
		{v(85000), false, 0, 0, "未到首档"},
		{v(91000), true, 90000, 2000000, "进首档"},
		{v(96000), true, 95000, 1500000, "升温立即进二档"},
		{v(93000), true, 95000, 1500000, "回落在回差内仍按二档"},
		{v(91000), true, 90000, 2000000, "回落超过回差退到首档"},
		{v(88000), true, 90000, 2000000, "首档回差内保持"},
		{v(86000), false, 0, 0, "退出全部档"},
		{v(96000), true, 95000, 1500000, "再升温"},
		{nil, false, 0, 0, "没有 CPU 读数清零记忆"},
		{v(93000), true, 90000, 2000000, "记忆已清，按实际档"},
	}
	for _, s := range seq {
		rt, ok := f.l.TJCurveEval(s.t)
		if ok != s.hit || f.l.TJCTh != s.th || (ok && rt.V0 != s.v0) {
			t.Errorf("%s: ok=%v th=%d rt=%+v", s.desc, ok, f.l.TJCTh, rt)
		}
	}
	f.cfg.TJCurve = ""
	if _, ok := f.l.TJCurveEval(v(99000)); ok || f.l.TJCTh != 0 {
		t.Errorf("空曲线应不命中并清零")
	}
}

func TestLogStart(t *testing.T) {
	f := newFx(t)
	f.l.LogStart()
	want := "  TJ_LAYER=1 GPU_STOCK_OFF=1 target=105000 guard=107000/4s rearm=95000/60s"
	if got := f.log.lines[len(f.log.lines)-1]; got != want {
		t.Errorf("%q", got)
	}
}

// thermald_restart：最多 20 个半秒；PID 非空且与旧列表不同才确认。
func TestThermaldRestart(t *testing.T) {
	f := newFx(t)
	if !f.l.thermaldRestart() || f.sys.sleeps != 1 {
		t.Errorf("确认应在第一次等待后: sleeps=%d", f.sys.sleeps)
	}
	f.sys.spOK = false
	f.sys.sleeps = 0
	if f.l.thermaldRestart() || f.sys.sleeps != 20 {
		t.Errorf("未确认应等满 20 次: sleeps=%d", f.sys.sleeps)
	}
}

// Tj 保险的边界：阈值本身算过热、恢复门槛本身算冷却；保护中回升到门槛以上，冷却计时从头算。
func TestLayerTJGuardEdges(t *testing.T) {
	runCases(t, []lcase{
		{"等于保险阈值算过热", func(f *fx) string {
			f.sync(1)
			f.step()
			f.write("z/cpu/temp", "107000\n")
			f.steps(2)
			a := f.l.TJState
			f.step()
			return a + " " + f.l.TJState
		}, "armed guard"},
		{"等于恢复门槛算冷却", func(f *fx) string {
			f.hot()
			f.write("z/cpu/temp", "95000\n")
			f.steps(30)
			a := f.l.TJState
			f.step()
			return a + " " + f.l.TJState
		}, "guard armed"},
		{"冷却中回升则重新计时", func(f *fx) string {
			f.hot()
			f.write("z/cpu/temp", "90000\n")
			f.steps(20)
			f.write("z/cpu/temp", "100000\n")
			f.step()
			f.write("z/cpu/temp", "90000\n")
			f.steps(30)
			a := f.l.TJState
			f.step()
			return a + " " + f.l.TJState
		}, "guard armed"},
	})
}

// 所有权记录存在却读不了（权限）：记录失败，不能当作写好了接着接管。
func TestLayerRecordUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root 下读权限不生效")
	}
	runCases(t, []lcase{
		{"记录读不了不接管", func(f *fx) string {
			f.sync(1)
			if err := os.Chmod(f.p("data/layer.manifest"), 0); err != nil {
				f.t.Fatal(err)
			}
			f.sync(1)
			return s("L=%s n=%d", f.l.State, f.n())
		}, "L=skip:record_failed n=0"},
	})
}

// 模块清单的行原样进入记录：字段用制表符分隔时，核对旧条目不能把它们按「名 哈希 哈希」重排后再写一份。
func TestLayerRecordKeepsModuleLines(t *testing.T) {
	runCases(t, []lcase{
		{"制表符分隔的清单原样记录", func(f *fx) string {
			f.write("mod/thermal/manifest.txt", strings.ReplaceAll(f.cat("mod/thermal/manifest.txt")+"\n", " ", "\t"))
			var want []string
			for _, set := range []string{"thermal", "thermal-nogpu", "thermal-nochg", "thermal-nogpu-nochg"} {
				want = append(want, strings.Split(f.cat("mod/"+set+"/manifest.txt"), "\n")...)
			}
			slices.Sort(want)
			want = slices.Compact(want)
			f.sync(1)
			f.sync(1)
			return s("L=%s same=%v", f.l.State, f.cat("data/layer.manifest") == strings.Join(want, "\n"))
		}, "L=active same=true"},
	})
}

// 配置层同步的放置与回滚分支：目标目录不存在、清单空行、损坏与他人文件的日志，
// 复制或改名失败时即使目标已与清单一致也撤回，复制内容不符不放入，回滚时按是否覆盖过旧文件保留或撤回待重启。
func TestLayerSyncBranches(t *testing.T) {
	logs := func(f *fx, from int) string { return strings.Join(f.log.lines[from:], "|") }
	runCases(t, []lcase{
		{"目标目录不存在时先建目录", func(f *fx) string {
			f.rmrf("dst")
			f.sync(1)
			return s("L=%s n=%d", f.l.State, f.n())
		}, "L=active n=2"},
		{"清单空行不计数", func(f *fx) string {
			f.write("mod/thermal/manifest.txt", strings.Replace(f.cat("mod/thermal/manifest.txt")+"\n", "\n", "\n\n", 1))
			f.sync(1)
			return s("L=%s n=%d", f.l.State, f.n())
		}, "L=active n=2"},
		{"载荷损坏的日志", func(f *fx) string {
			f.write("mod/thermal/thermal-normal.conf", "corrupt")
			f.sync(1)
			return s("L=%s log=%s", f.l.State, logs(f, 0))
		}, "L=skip:payload_corrupt log=layer: skip:payload_corrupt payload: thermal-normal.conf"},
		{"他人文件的日志", func(f *fx) string {
			f.write("dst/extra.conf", "theirs")
			f.sync(1)
			return s("L=%s log=%s", f.l.State, logs(f, 0))
		}, "L=skip:foreign_config log=layer: skip:foreign_config extra.conf"},
		{"改名失败时目标已一致也撤回", func(f *fx) string {
			f.sync(1)
			f.failMv("thermal-camera.conf")
			f.sync(1, "nogpu")
			return s("L=%s n=%d", f.l.State, f.n())
		}, "L=skip:copy_failed n=0"},
		{"复制失败时目标已一致也撤回", func(f *fx) string {
			f.sync(1)
			f.ops().copy = func(src, dst string) error {
				if strings.Contains(src, "thermal-camera.conf") {
					return errors.New("cp stub")
				}
				return copyFile(src, dst)
			}
			f.sync(1, "nogpu")
			return s("L=%s n=%d", f.l.State, f.n())
		}, "L=skip:copy_failed n=0"},
		{"复制内容与清单不符不放入目标", func(f *fx) string {
			f.ops().copy = func(src, dst string) error {
				if strings.Contains(src, "thermal-normal.conf") {
					return os.WriteFile(dst, []byte("garbage"), 0o644)
				}
				return copyFile(src, dst)
			}
			f.sync(1)
			return s("L=%s nA=%d", f.l.State, f.nA())
		}, "L=skip:copy_failed nA=0"},
		{"覆盖过旧文件后复制失败且撤不净仍重启服务", func(f *fx) string {
			f.sync(1)
			f.failMv("thermal-normal.conf")
			f.failRm("thermal-")
			r0 := f.r()
			f.sync(1, "nogpu")
			return s("L=%s restarts=%d", f.l.State, f.r()-r0)
		}, "L=error:revert restarts=1"},
		{"只放了新文件时清单更新失败不重启服务", func(f *fx) string {
			f.ops().copy = func(src, dst string) error {
				_ = os.Mkdir(f.p("data/layer.manifest.tmp"), 0o755)
				return copyFile(src, dst)
			}
			r0 := f.r()
			f.sync(1)
			return s("L=%s n=%d restarts=%d log=%s", f.l.State, f.n(), f.r()-r0, logs(f, 0))
		}, "L=skip:record_failed n=0 restarts=0 log=layer: reverted 2 files|layer: cannot update ownership record; reverted"},
		{"复制失败回滚时先报恢复结果再记复制失败", func(f *fx) string {
			f.sync(1)
			f.spcnt()
			lim := 15
			f.cpLimit(&lim)
			n0 := len(f.log.lines)
			f.sync(1, "nogpu")
			return s("L=%s log=%s", f.l.State, logs(f, n0))
		}, "L=error:restore log=layer: reverted 2 files|layer: mi_thermald restart not confirmed (attempt 1); next attempt in ~30s|layer: copy failed, reverted"},
	})
}

func TestTickCacheInvalidation(t *testing.T) {
	f := newFx(t)
	f.sync(1)
	gt := f.p("z/gpu/trip_point_2_temp")
	if err := os.WriteFile(gt, []byte("105000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.p("tm/dynamic_tj"), []byte("105000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.l.GTrip = gt
	f.l.tj.trips = []string{gt}
	f.l.TJStep(TJInputs{Enable: true})
	if v, ok := f.l.TickDynTJ(); !ok || v != "105000" {
		t.Fatalf("TickDynTJ = (%q, %v), want (105000, true)", v, ok)
	}
	if v, ok := f.l.TickGTrip(); !ok || v != "105000" {
		t.Fatalf("TickGTrip = (%q, %v), want (105000, true)", v, ok)
	}
	if !f.l.DynTJWrite(TJFactory) {
		t.Fatal("DynTJWrite failed")
	}
	if v, ok := f.l.TickDynTJ(); !ok || v != "95000" {
		t.Fatalf("after DynTJWrite, TickDynTJ = (%q, %v), want (95000, true)", v, ok)
	}
	f.l.thermaldRestart()
	if _, ok := f.l.TickDynTJ(); ok {
		t.Fatal("TickDynTJ should be invalidated after thermaldRestart")
	}
	if _, ok := f.l.TickGTrip(); ok {
		t.Fatal("TickGTrip should be invalidated after thermaldRestart")
	}
	f.l.TJStep(TJInputs{Enable: true})
	f.l.ResetTickCache()
	if _, ok := f.l.TickDynTJ(); ok {
		t.Fatal("TickDynTJ should be cleared by ResetTickCache")
	}
	if _, ok := f.l.ConsumeTickCPU(); ok {
		t.Fatal("ConsumeTickCPU should be cleared by ResetTickCache")
	}
}

func TestTripCheckEventDriven(t *testing.T) {
	f := newFx(t)
	f.sync(1)
	gt := f.p("z/gpu/trip_point_2_temp")
	if err := os.WriteFile(gt, []byte("105000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.p("tm/dynamic_tj"), []byte("105000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.l.GTrip = gt
	f.l.tj.trips = []string{gt}
	// 连续 5 轮全通后进入 300 秒稳态静默
	for i := 0; i < 5; i++ {
		*f.sys.clock += 2
		f.l.TJStep(TJInputs{Enable: true})
	}
	if err := os.WriteFile(gt, []byte("95000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	*f.sys.clock += 2
	f.l.TJStep(TJInputs{Enable: true})
	if f.l.TripBad != 0 {
		t.Fatalf("steady window should skip tripCheck, got TripBad=%d", f.l.TripBad)
	}
	// 模拟 mi_thermald 意外重启（ThermaldToken 变化）：立即恢复核对并检出不一致
	f.sys.restarts++
	*f.sys.clock += 2
	f.l.TJStep(TJInputs{Enable: true})
	if f.l.TripBad != 1 {
		t.Fatalf("after thermald token change, TripBad=%d want 1", f.l.TripBad)
	}
}
