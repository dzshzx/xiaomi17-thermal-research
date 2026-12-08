package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/body"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/layer"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// fakeSys 是配置层系统动作的模拟实现：不调用 setprop / restorecon，不睡眠。
type fakeSys struct{}

func (fakeSys) ThermaldPIDs() []int           { return nil }
func (fakeSys) ThermaldToken() string         { return "" }
func (fakeSys) Setprop(key, val string) error { return nil }
func (fakeSys) Restorecon(dir string)         {}
func (fakeSys) SleepHalfSecond()              {}
func (fakeSys) Uptime() int64                 { return 0 }
func (fakeSys) Chattr(path string)            {}
func (fakeSys) Chown(path string)             {}

// fx 是假 sysroot 测试样本：节点布局与真机相同（thermal_zone/cooling_device 按 type 发现、台账在随机两段目录下），
// 全部位于临时目录；测试只读写这里。
type fx struct {
	t               *testing.T
	root, data, mod string
	e               *Engine
	body            int64 // bodyCalc 模拟函数返回的体感温度（shell 用例直接给 BODY）
	cpuT            *int64
	ticks           []string // layerTick / tjStep 调用顺序
	lastWant        bool
	lastSet         string
	vote            string // 台账目录
	cd0, cd1, cdg   string
	useRealBody     bool
}

const (
	pWTR   = "/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove"
	pNL    = "/sys/class/thermal/thermal_message/cpu_nolimit_temp"
	pBoost = "/sys/devices/system/cpu/cpufreq/boost"
	pBatt  = "/sys/class/power_supply/battery/temp"
	pUSB   = "/sys/class/power_supply/usb/online"
	pTdie  = "/sys/class/xm_power/cp_master/tdie"
	pVbus  = "/sys/class/xm_power/cp_master/vbus"
	pIbus  = "/sys/class/xm_power/cp_master/ibus"
)

func newFx(t *testing.T, conf string) *fx {
	t.Helper()
	d := t.TempDir()
	f := &fx{t: t, root: filepath.Join(d, "sr"), data: filepath.Join(d, "data"), mod: filepath.Join(d, "mod")}
	for i, ty := range []string{"pa_therm1", "charger_therm", "pa_therm2", "quiet_therm", "wifi_therm", "battery", "cpu_therm"} {
		z := "/sys/class/thermal/thermal_zone" + itoa(int64(i))
		f.w(z+"/type", ty)
		f.w(z+"/temp", "35000")
	}
	for i, ty := range []string{"cpu-cluster0", "cpu-cluster1", "gpu"} {
		c := "/sys/class/thermal/cooling_device" + itoa(int64(10+i))
		f.w(c+"/type", ty)
		f.w(c+"/cur_state", "0")
	}
	f.cd0 = "/sys/class/thermal/cooling_device10/cur_state"
	f.cd1 = "/sys/class/thermal/cooling_device11/cur_state"
	f.cdg = "/sys/class/thermal/cooling_device12/cur_state"
	f.vote = "/dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max"
	for k, v := range map[string]string{
		pNL: "0", "/sys/class/thermal/thermal_message/sconfig": "0", "/sys/class/thermal/thermal_message/dynamic_tj": "95000",
		pWTR: "0", "/sys/class/xm_power/charger/charger_thermal/wired_ctrl_limit": "0",
		pTdie: "400", pVbus: "9000", pIbus: "1000",
		pBatt: "350", "/sys/class/power_supply/battery/current_now": "-1000",
		pUSB: "1", "/sys/class/power_supply/usb/voltage_now": "9000000", "/sys/class/power_supply/usb/current_now": "1000000",
		pBoost: "1",
		"/sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq": "3628800", "/sys/devices/system/cpu/cpufreq/policy0/scaling_min_freq": "384000",
		"/sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq": "4608000", "/sys/devices/system/cpu/cpufreq/policy6/scaling_min_freq": "1017600",
		"/sys/class/kgsl/kgsl-3d0/max_gpuclk": "1200000000",
		f.vote + "/status":                    "curr_max: effective=DEBUG_FORCE_CLIENT v=5000\n", f.vote + "/force_active": "0", f.vote + "/force_val": "0",
		"/proc/uptime": "1000.00 2000.00", "/proc/mounts": "tmpfs /sys/class/thermal/thermal_message/cpu_nolimit_temp tmpfs ro 0 0\n/dev/root / ext4 ro 0 0",
	} {
		f.w(k, v)
	}
	f.mw("module.prop", "id=xiaomi17_charge_thermal\nversion=v3.0.0\nversionCode=3000\n")
	f.mw("freq_table.conf", "F0=3000 2000 1000\nF6=3000 2000 1000\n")
	f.mw("gpu_freq_table.conf", "G0=1200000000 1100000000 578000000\n")
	f.mw(defaultConfName, string(moduleDefaultConf(t)))
	os.MkdirAll(f.data, 0o755)
	if conf != "" {
		os.WriteFile(filepath.Join(f.data, "config.conf"), []byte(conf), 0o644)
	}
	o := Options{Env: paths.Env{Sysroot: f.root, Data: f.data, ModDir: f.mod}, TickMS: 0, NodeWaitS: 0, Sys: fakeSys{}}
	e, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	f.e = e
	e.bodyCalc = func(s body.Sensors) body.Result {
		if f.useRealBody {
			return body.Calc(s)
		}
		return body.Result{Body: f.body}
	}
	e.cpuMax = func() *int64 { return f.cpuT }
	e.layerTick = func(want bool, set string) { f.ticks = append(f.ticks, "layer"); f.lastWant, f.lastSet = want, set }
	e.tjStep = func(in layer.TJInputs) { f.ticks = append(f.ticks, "tj") }
	return f
}

// moduleSrc 是模块源码目录 module/v3。
const moduleSrc = "../../.."

// moduleDefaultConf 读模块源码里的 config.default.conf。
func moduleDefaultConf(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(moduleSrc, defaultConfName))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// start 跑启动段，要求进入主循环。
func (f *fx) start() *Engine {
	f.t.Helper()
	if rc := f.e.Start(); rc != startOK {
		f.t.Fatalf("Start = %d, log:\n%s", rc, f.log())
	}
	return f.e
}

func (f *fx) p(rel string) string { return filepath.Join(f.root, rel) }

func (f *fx) w(rel, v string) {
	f.t.Helper()
	p := f.p(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(v+"\n"), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) mw(name, v string) {
	os.MkdirAll(f.mod, 0o755)
	if err := os.WriteFile(filepath.Join(f.mod, name), []byte(v), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// r 读节点（去末尾换行），读不到为空。
func (f *fx) r(rel string) string {
	b, err := os.ReadFile(f.p(rel))
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(b), "\n")
}

// breakNode 把节点换成目录：写入失败（shell 用例的 rm + mkdir）。
func (f *fx) breakNode(rel string) {
	f.t.Helper()
	os.Remove(f.p(rel))
	if err := os.Mkdir(f.p(rel), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) fixNode(rel, v string) {
	f.t.Helper()
	os.Remove(f.p(rel))
	f.w(rel, v)
}

func (f *fx) log() string {
	b, _ := os.ReadFile(filepath.Join(f.data, "engine.log"))
	return string(b)
}

func (f *fx) state() map[string]string {
	b, err := os.ReadFile(filepath.Join(f.data, "state.txt"))
	if err != nil {
		f.t.Fatal(err)
	}
	m := map[string]string{}
	for _, ln := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		k, v, _ := strings.Cut(ln, "=")
		m[k] = v
	}
	return m
}

func (f *fx) setConf(e *Engine, kv map[string]int64) {
	for k, v := range kv {
		switch k {
		default:
			f.t.Fatalf("setConf: unknown %s", k)
		case "ENABLE":
			e.cfg.Enable = v
		case "CHARGE_ENABLE":
			e.cfg.ChargeEnable = v
		case "CHARGE_CLAMP":
			e.cfg.ChargeClamp = v
		case "CHARGE_HYST":
			e.cfg.ChargeHyst = v
		case "GPU_ENABLE":
			e.cfg.GPUEnable = v
		case "GPU_WITHDRAW":
			e.cfg.GPUWithdraw = v
		case "RUNTIME_ENABLE":
			e.cfg.RuntimeEnable = v
		case "RUNTIME_WITHDRAW":
			e.cfg.RuntimeWithdraw = v
		case "FUSE_TEMP":
			e.cfg.FuseTemp = v
		case "TDIE_FUSE":
			e.cfg.TdieFuse = v
		case "TDIE_REARM":
			e.cfg.TdieRearm = v
		case "FUSE_CPU_KEEP":
			e.cfg.FuseCPUKeep = v
		case "REARM_ENABLE":
			e.cfg.RearmEnable = v
		case "REARM_TEMP":
			e.cfg.RearmTemp = v
		case "REARM_HOLD":
			e.cfg.RearmHold = v
		case "RUNTIME_HYST":
			e.cfg.RuntimeHyst = v
		case "GPU_HYST":
			e.cfg.GPUHyst = v
		case "TJ_CURVE_HYST":
			e.cfg.TJCurveHyst = v
		case "GPU_STOCK_OFF":
			e.cfg.GPUStockOff = v
		case "CHG_STOCK_OFF":
			e.cfg.CHGStockOff = v
		case "TJ_LAYER":
			e.cfg.TJLayer = v
		case "BOOST_ENABLE":
			e.cfg.BoostEnable = v
		}
	}
}

func i64(v int64) *int64 { return &v }

func eq(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n  got  %q\n  want %q", name, got, want)
	}
}

func removeAll(p string) { os.RemoveAll(p) }

func contains(t *testing.T, s, sub string) {
	t.Helper()
	if !strings.Contains(s, sub) {
		t.Errorf("missing %q in:\n%s", sub, s)
	}
}

func countLines(s, sub string) int {
	n := 0
	for _, ln := range strings.Split(s, "\n") {
		if strings.Contains(ln, sub) {
			n++
		}
	}
	return n
}
