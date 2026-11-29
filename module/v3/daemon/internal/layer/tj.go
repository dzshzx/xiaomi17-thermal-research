package layer

import (
	"os"
	"strconv"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/conf"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/curve"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/nodes"
)

// 芯片温度阈值（dynamic_tj）。
// mi_thermald 收到 dynamic_tj 后下发到 CPU 两个 hw trip 与 GPU/NSP trip2（CPU 固件上限 105000，
// 超出返回 -34）。配置层删除了 DYNAMIC-TTJ 段，此后只有本模块写它；因此只在配置层生效时持有。
// 独立 Tj 保险：CPU/GPU/NSP 传感器最高值持续 >= TJ_GUARD 达 TJ_GUARD_HOLD 秒，写回出厂 95000，
// 让固件按 95°C 闭环；降到 TJ_GUARD_REARM 以下持续 TJ_GUARD_COOL 秒后恢复目标值。
//
// 降频点校正：mi_thermald 把 dynamic_tj 下发到 17 个 trip 时，固件偶发以 SCMI 拒绝（-13）返回，
// 而 mi_thermald 只在目标变化或自身重启时下发，被拒的那个 trip 会一直停在旧值。
// 持有期间逐个读取，不一致持续 fixGap 秒后由本模块直写；直写失败按 6->60 秒退避。
type tjState struct {
	zones    []string // TJ_ZONES：芯片最高温取值的 temp 节点
	cpuZones []string // TJ_CPU_ZONES：CPU 核心 temp 节点（芯片曲线用）
	trips    []string // TRIPS：要读取校正的降频点节点

	hot, cool     int64 // TJ_HOT / TJ_COOL（秒）
	hotT0, coolT0 int64 // TJ_HOT_T0 / TJ_COOL_T0
	hotSet        bool  // TJ_HOT_T0 非空
	coolSet       bool  // TJ_COOL_T0 非空
	want          string
	warned        string // DTJ_WARNED

	badT0   int64 // TRIP_BAD_T0
	badSet  bool
	fixGap  int64 // TRIP_FIX_GAP
	fixLogT int64 // TRIP_FIX_LOGT
}

// DiscoverTJ 等价于 discover_tj：按 type 前缀给芯片传感器分类（编号每次开机会变，不能写死）。
func (l *Layer) DiscoverTJ() {
	l.tj.zones, l.tj.cpuZones, l.tj.trips = nil, nil, nil
	l.HWTrip0, l.GTrip = "", ""
	for _, zt := range nodes.ZoneTypes(l.Env) {
		z, t := zt[0], zt[1]
		cpu := strings.HasPrefix(t, "cpu-0-") || strings.HasPrefix(t, "cpu-1-")
		gpuNsp := strings.HasPrefix(t, "gpuss-") || strings.HasPrefix(t, "nsphmx-")
		if cpu || strings.HasPrefix(t, "cpullc-") || gpuNsp {
			l.tj.zones = append(l.tj.zones, z+"/temp")
		}
		if cpu {
			l.tj.cpuZones = append(l.tj.cpuZones, z+"/temp")
		}
		if strings.HasPrefix(t, "cpu-hw-trip-") {
			if exists(z + "/trip_point_0_temp") {
				l.tj.trips = append(l.tj.trips, z+"/trip_point_0_temp")
			}
		} else if gpuNsp && exists(z+"/trip_point_2_temp") {
			l.tj.trips = append(l.tj.trips, z+"/trip_point_2_temp")
		}
		switch t {
		case "cpu-hw-trip-0":
			l.HWTrip0 = z + "/temp"
		case "gpuss-0":
			l.GTrip = z + "/trip_point_2_temp"
		}
	}
}

// readLine 等价于 `read -r _v < 文件`：只取第一行并去掉首尾空白；
// 打不开、读失败或第一行没有换行结尾（read 返回失败）时 ok 为 false。
func readLine(path string) (string, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	s := string(b)
	i := strings.IndexByte(s, '\n')
	if i < 0 {
		return "", false
	}
	return strings.Trim(s[:i], " \t"), true
}

// maxOf 是 tj_max_v / tj_cpu_max_v 的共同实现：只认全数字读数（负数、空串、其他字符都跳过），
// 没有任何有效读数时为 nil（故障），不能当作 0°C。
func maxOf(ps []string) *int64 {
	var m *int64
	for _, p := range ps {
		v, ok := readLine(p)
		if !ok || v == "" || strings.Trim(v, "0123456789") != "" {
			continue
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			continue
		}
		if m == nil || n > *m {
			m = &n
		}
	}
	return m
}

// CPUMax 等价于 tj_cpu_max_v：CPU 核心传感器（cpu-0-*/cpu-1-*）的最高值（m°C），无读数为 nil。
func (l *Layer) CPUMax() *int64 { return maxOf(l.tj.cpuZones) }

// TJCurveEval 等价于 tj_curve_eval：芯片温度曲线，命中档阈值记在 TJCTh；温度回落到 TJCTh-回差 以上时仍按这档。
// t 为 nil 表示没有 CPU 读数。
func (l *Layer) TJCurveEval(t *int64) (curve.RT, bool) {
	if l.Cfg.TJCurve == "" || t == nil {
		l.TJCTh = 0
		return curve.RT{}, false
	}
	hit := curve.HystThreshold(*t, l.Cfg.TJCurveHyst, l.TJCTh, curve.Thresholds(l.Cfg.TJCurve))
	l.TJCTh = hit
	if hit <= 0 {
		return curve.RT{}, false
	}
	return curve.LookupRT(hit, l.Cfg.TJCurve)
}

// writeRead 等价于 `echo v > f; rval f; [ "$RVAL" = v ]`：写失败也照样读取比较。
func writeRead(path, v string) bool {
	_ = nodes.Write(path, v)
	got, _ := nodes.ReadValue(path)
	return got == v
}

// DynTJWrite 等价于 dyntj_write：写入并读取一致。
func (l *Layer) DynTJWrite(v int64) bool { return writeRead(l.DynTJPath, itoa(v)) }

// tripCheck 等价于 trip_check：want 为期望值；仅在 dynamic_tj 已等于期望值时调用。
func (l *Layer) tripCheck(want string) {
	var bad []string
	for _, p := range l.tj.trips {
		v, ok := readLine(p)
		if !ok {
			continue
		}
		if v != want {
			bad = append(bad, p)
		}
	}
	n := len(bad)
	l.TripBad = n
	if n == 0 {
		l.tj.badSet = false
		l.tj.fixGap = 6
		return
	}
	now := l.Sys.Uptime()
	if !l.tj.badSet {
		l.tj.badT0, l.tj.badSet = now, true
		return
	}
	if now-l.tj.badT0 < l.tj.fixGap {
		return
	}
	okN, fail := 0, 0
	for _, p := range bad {
		if writeRead(p, want) {
			okN++
		} else {
			fail++
		}
	}
	l.TripFixes += okN
	l.TripBad = fail
	if now-l.tj.fixLogT >= 60 || fail > 0 {
		l.logf("tj: trip mismatch %d (want %s): fixed %d failed %d", n, want, okN, fail)
		l.tj.fixLogT = now
	}
	if fail > 0 {
		l.tj.badT0 = now
		l.tj.fixGap *= 2
		if l.tj.fixGap > 60 {
			l.tj.fixGap = 60
		}
	} else {
		l.tj.badSet = false
		l.tj.fixGap = 6
	}
}

// TJStep 等价于 tj_step（含 trip_check）。
func (l *Layer) TJStep(in TJInputs) {
	t := &l.tj
	l.TJNow = maxOf(t.zones)
	if l.State != "active" || !in.Enable || l.Cfg.TJLayer != 1 {
		l.TJState = "off"
		t.hot, t.cool, t.hotSet, t.coolSet, t.want = 0, 0, false, false, ""
		l.TripBad = 0
		t.badSet = false
		return
	}
	c := l.Cfg
	switch {
	case in.Tripped && in.TripSrc == "batt":
		l.TJState = "fuse"
		t.hot, t.cool, t.hotSet, t.coolSet = 0, 0, false, false
		t.want = tjFactoryS
	case l.TJNow == nil:
		// 芯片温度全部读不到：不计冷却也不计过热；保护中保持保护，否则标记故障。两者都回出厂阈值
		t.hot, t.cool, t.hotSet, t.coolSet = 0, 0, false, false
		if l.TJState != "guard" && l.TJState != "fault" {
			l.TJState = "fault"
			l.logf("tj: no valid chip temperature; factory threshold until readings return")
		}
		t.want = tjFactoryS
	default:
		now := *l.TJNow
		if l.TJState == "fault" {
			l.TJState = "armed"
			l.logf("tj: chip temperature readings back (tj=%d)", now)
		}
		if l.TJState == "guard" {
			l.tjCool(t, c, now)
		} else {
			l.tjHot(t, c, now)
		}
		if l.TJState == "guard" {
			t.want = tjFactoryS
		} else {
			t.want = itoa(c.TJTarget)
		}
	}
	cur, _ := nodes.ReadValue(l.DynTJPath)
	if cur == t.want {
		t.warned = ""
		l.tripCheck(t.want)
		return
	}
	t.badSet = false
	t.fixGap = 6
	shown := cur
	if shown == "" {
		shown = "?"
	}
	if writeRead(l.DynTJPath, t.want) {
		l.logf("tj: dynamic_tj %s -> %s (%s)", shown, t.want, l.TJState)
		t.warned = ""
	} else if t.warned != t.want {
		l.logf("tj: dynamic_tj write %s failed (now %s)", t.want, shown)
		t.warned = t.want
	}
}

// tjCool 是保护中的一轮：芯片温度不高于恢复门槛持续 TJ_GUARD_COOL 秒后重新布防。
func (l *Layer) tjCool(t *tjState, c *conf.Config, now int64) {
	up := l.Sys.Uptime()
	if now <= c.TJGuardRearm {
		if !t.coolSet {
			t.coolT0, t.coolSet = up, true
		}
		t.cool = up - t.coolT0
	} else {
		t.coolSet, t.cool = false, 0
	}
	if t.coolSet && t.cool >= c.TJGuardCool {
		l.TJState = "armed"
		t.cool, t.hot, t.coolSet, t.hotSet = 0, 0, false, false
		l.logf("tj: guard re-armed (tj=%d <= %d for %ds)", now, c.TJGuardRearm, c.TJGuardCool)
	}
}

// tjHot 是布防中的一轮：芯片温度不低于保险阈值持续 TJ_GUARD_HOLD 秒后触发保护，否则记为布防。
func (l *Layer) tjHot(t *tjState, c *conf.Config, now int64) {
	up := l.Sys.Uptime()
	if now >= c.TJGuard {
		if !t.hotSet {
			t.hotT0, t.hotSet = up, true
		}
		t.hot = up - t.hotT0
	} else {
		t.hotSet, t.hot = false, 0
	}
	if t.hotSet && t.hot >= c.TJGuardHold {
		l.TJState = "guard"
		t.cool, t.coolSet, t.hotSet = 0, false, false
		l.logf("tj: guard trip (tj=%d >= %d for %ds)", now, c.TJGuard, t.hot)
	} else {
		l.TJState = "armed"
	}
}

// ExitCleanup 是退出清理里的配置层部分：配置层文件保留（原厂其余规则都在），但芯片阈值回到出厂值，
// 守护不在就没有 Tj 保险；撤下或接管途中被结束时把未确认的恢复落盘，新实例重新读取补做。
func (l *Layer) ExitCleanup() {
	if l.State == "active" || strings.HasPrefix(l.State, "error:") {
		l.DynTJWrite(TJFactory)
	}
	l.PendSave()
}

// LogStart 写启动日志里配置层与芯片阈值这一行。
func (l *Layer) LogStart() {
	c := l.Cfg
	l.logf("  TJ_LAYER=%d GPU_STOCK_OFF=%d target=%d guard=%d/%ds rearm=%d/%ds",
		c.TJLayer, c.GPUStockOff, c.TJTarget, c.TJGuard, c.TJGuardHold, c.TJGuardRearm, c.TJGuardCool)
}
