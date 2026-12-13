package layer

import (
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
	zones     []string // TJ_ZONES：芯片最高温取值的 temp 节点
	zoneIsCPU []bool   // 与 zones 同长，标记是否属于 CPU 核心温区（供 TJStep 单次遍历复用）
	cpuZones  []string // TJ_CPU_ZONES：CPU 核心 temp 节点（芯片曲线用）
	trips     []string // TRIPS：要读取校正的降频点节点

	hotT0, coolT0 int64 // TJ_HOT_T0 / TJ_COOL_T0
	hotSet        bool  // TJ_HOT_T0 非空
	coolSet       bool  // TJ_COOL_T0 非空
	want          string
	warned        string // DTJ_WARNED

	badT0   int64 // TRIP_BAD_T0
	badSet  bool
	fixGap  int64 // TRIP_FIX_GAP
	fixLogT int64 // TRIP_FIX_LOGT

	// 事件驱动 tripCheck 状态：任何变更/重启/异常后连续 5 轮全通才进入 300 秒稳态兜底
	tripWant      string
	tripTDToken   string
	tripStable    int
	tripNextCheck int64
	tripForce     bool

	// 芯片曲线解析单槽缓存（按原始配置串失效）
	tjcRaw  string
	tjcThs  []int64
	tjcEnts []curve.RT

	// 单轮读数复用缓存（由 TJStep 填充，供本轮 runtimeCurve 与 stateValues 复用）
	tickCPU      *int64
	tickCPUSet   bool
	tickDynTJ    string
	tickDynTJSet bool
	tickGTrip    string
	tickGTripSet bool
}

func (t *tjState) resetTimers() {
	t.hotSet, t.coolSet = false, false
}

// DiscoverTJ 等价于 discover_tj：按 type 前缀给芯片传感器分类（编号每次开机会变，不能写死）。
func (l *Layer) DiscoverTJ(zones nodes.Zones) {
	l.tj.zones, l.tj.zoneIsCPU, l.tj.cpuZones, l.tj.trips = nil, nil, nil, nil
	l.HWTrip0, l.GTrip = "", ""
	for _, zt := range zones {
		z, t := zt.Dir, zt.Type
		cpu := strings.HasPrefix(t, "cpu-0-") || strings.HasPrefix(t, "cpu-1-")
		gpuNsp := strings.HasPrefix(t, "gpuss-") || strings.HasPrefix(t, "nsphmx-")
		if cpu || strings.HasPrefix(t, "cpullc-") || gpuNsp {
			l.tj.zones = append(l.tj.zones, z+"/temp")
			l.tj.zoneIsCPU = append(l.tj.zoneIsCPU, cpu)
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

// maxOf 是 tj_max_v / tj_cpu_max_v 的共同实现：只认全数字读数（负数、空串、其他字符都跳过），
// 没有任何有效读数时为 nil（故障），不能当作 0°C。
func maxOf(ps []string) *int64 {
	var m *int64
	for _, p := range ps {
		n, ok := nodes.ReadLineUint(p)
		if !ok {
			continue
		}
		if m == nil || n > *m {
			v := n
			m = &v
		}
	}
	return m
}

// scanZones 单次遍历全部芯片温区，同时求芯片最高温与（当 zoneIsCPU 有效时）CPU 核心最高温。
func scanZones(zones []string, isCPU []bool) (*int64, *int64, bool) {
	trackCPU := len(isCPU) == len(zones)
	var allM, cpuM *int64
	for i, p := range zones {
		n, ok := nodes.ReadLineUint(p)
		if !ok {
			continue
		}
		if allM == nil || n > *allM {
			v := n
			allM = &v
		}
		if trackCPU && isCPU[i] && (cpuM == nil || n > *cpuM) {
			v := n
			cpuM = &v
		}
	}
	return allM, cpuM, trackCPU
}

// CPUMax 等价于 tj_cpu_max_v：CPU 核心传感器（cpu-0-*/cpu-1-*）的最高值（m°C），无读数为 nil。
func (l *Layer) CPUMax() *int64 { return maxOf(l.tj.cpuZones) }

// ConsumeTickCPU 返回本轮 TJStep 已读取的 CPU 核心最高温并清空标志；未在同轮读过时 ok 为 false。
func (l *Layer) ConsumeTickCPU() (*int64, bool) {
	if !l.tj.tickCPUSet {
		return nil, false
	}
	l.tj.tickCPUSet = false
	return l.tj.tickCPU, true
}

// ResetTickCache 清空本轮读数复用缓存（由 Engine.Tick 开头与退出时调用）。
func (l *Layer) ResetTickCache() {
	l.tj.tickCPU, l.tj.tickCPUSet = nil, false
	l.tj.tickDynTJ, l.tj.tickDynTJSet = "", false
	l.tj.tickGTrip, l.tj.tickGTripSet = "", false
}

// TickDynTJ 返回本轮 TJStep 读到的 dynamic_tj 值；未在同轮读过时 ok 为 false。
func (l *Layer) TickDynTJ() (string, bool) {
	return l.tj.tickDynTJ, l.tj.tickDynTJSet
}

// TickGTrip 返回本轮 tripCheck 读到的 gpuss-0 trip_point_2_temp 值；未读过时 ok 为 false。
func (l *Layer) TickGTrip() (string, bool) {
	return l.tj.tickGTrip, l.tj.tickGTripSet
}

// TJCurveEval 等价于 tj_curve_eval：芯片温度曲线，命中档阈值记在 TJCTh；温度回落到 TJCTh-回差 以上时仍按这档。
// t 为 nil 表示没有 CPU 读数。
func (l *Layer) TJCurveEval(t *int64) (curve.RT, bool) {
	raw := l.Cfg.TJCurve
	if raw == "" || t == nil {
		l.TJCTh = 0
		return curve.RT{}, false
	}
	if l.tj.tjcRaw != raw {
		l.tj.tjcRaw = raw
		l.tj.tjcThs = curve.Thresholds(raw)
		l.tj.tjcEnts = curve.RTEntries(raw)
	}
	hit := curve.HystThreshold(*t, l.Cfg.TJCurveHyst, l.TJCTh, l.tj.tjcThs)
	l.TJCTh = hit
	if hit <= 0 {
		return curve.RT{}, false
	}
	return curve.LookupRTEntries(hit, l.tj.tjcEnts)
}

// writeRead 等价于 `echo v > f; rval f; [ "$RVAL" = v ]`：写失败也照样读取比较。
func writeRead(path, v string) (string, bool) {
	_ = nodes.Write(path, v)
	got, _ := nodes.ReadValue(path)
	return got, got == v
}

// DynTJWrite 等价于 dyntj_write：写入并读取一致，同时刷新本轮 dynamic_tj 缓存并触发后续 trip 复核。
func (l *Layer) DynTJWrite(v int64) bool {
	got, ok := writeRead(l.DynTJPath, itoa(v))
	l.tj.tickDynTJ, l.tj.tickDynTJSet = got, true
	l.tj.tripStable, l.tj.tripForce = 0, true
	return ok
}

func (l *Layer) needTripCheck(want, tok string, now int64) bool {
	t := &l.tj
	return t.tripForce || l.ReloadPending || l.TripBad > 0 || t.tripWant != want ||
		tok != t.tripTDToken || t.tripStable < 5 || now >= t.tripNextCheck
}

func (l *Layer) fixTrips(bad []string, want string, now int64) {
	t := &l.tj
	okN, fail := 0, 0
	for _, p := range bad {
		got, ok := writeRead(p, want)
		if p == l.GTrip {
			t.tickGTrip, t.tickGTripSet = got, true
		}
		if ok {
			okN++
		} else {
			fail++
		}
	}
	l.TripFixes += okN
	l.TripBad = fail
	if now-t.fixLogT >= 60 || fail > 0 {
		l.logf("tj: trip mismatch %d (want %s): fixed %d failed %d", len(bad), want, okN, fail)
		t.fixLogT = now
	}
	if fail > 0 {
		t.badT0 = now
		t.fixGap = min(t.fixGap*2, 60)
	} else {
		t.badSet = false
		t.fixGap = 6
	}
}

// tripCheck 等价于 trip_check：want 为期望值；仅在 dynamic_tj 已等于期望值时调用。
// 稳态下连续 5 轮（约 10 秒）全部节点可读且一致后退回 300 秒兜底；目标变化、服务重启或 ReloadPending 期间每轮核对。
func (l *Layer) tripCheck(want string) {
	t := &l.tj
	now := l.Sys.Uptime()
	tok := l.Sys.ThermaldToken()
	if !l.needTripCheck(want, tok, now) {
		return
	}
	var bad []string
	readAll := true
	for _, p := range t.trips {
		v, ok := nodes.ReadFirstLine(p)
		if !ok {
			readAll = false
			continue
		}
		if p == l.GTrip {
			t.tickGTrip, t.tickGTripSet = v, true
		}
		if v != want {
			bad = append(bad, p)
		}
	}
	l.TripBad = len(bad)
	if len(bad) == 0 {
		t.badSet, t.fixGap, t.tripForce = false, 6, false
		t.tripWant, t.tripTDToken = want, tok
		if readAll && !l.ReloadPending {
			t.tripStable++
			if t.tripStable >= 5 {
				t.tripNextCheck = now + 300
			}
		} else {
			t.tripStable = 0
		}
		return
	}
	t.tripStable, t.tripForce = 0, true
	if !t.badSet {
		t.badT0, t.badSet = now, true
		return
	}
	if now-t.badT0 >= t.fixGap {
		l.fixTrips(bad, want, now)
	}
}

// TJStep 等价于 tj_step（含 trip_check）。
func (l *Layer) TJStep(in TJInputs) {
	t := &l.tj
	t.tickDynTJSet, t.tickGTripSet = false, false
	allM, cpuM, cpuOK := scanZones(t.zones, t.zoneIsCPU)
	l.TJNow = allM
	t.tickCPU, t.tickCPUSet = cpuM, cpuOK
	if l.State != "active" || !in.Enable || l.Cfg.TJLayer != 1 {
		l.TJState = "off"
		t.resetTimers()
		t.want = ""
		l.TripBad = 0
		t.badSet = false
		t.tripStable, t.tripForce = 0, true
		return
	}
	c := l.Cfg
	switch {
	case in.Tripped && in.TripSrc == "batt":
		l.TJState = "fuse"
		t.resetTimers()
		t.want = tjFactoryS
	case l.TJNow == nil:
		// 芯片温度全部读不到：不计冷却也不计过热；保护中保持保护，否则标记故障。两者都回出厂阈值
		t.resetTimers()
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
		t.tickDynTJ, t.tickDynTJSet = cur, true
		t.warned = ""
		l.tripCheck(t.want)
		return
	}
	t.badSet = false
	t.fixGap = 6
	t.tripStable, t.tripForce = 0, true
	shown := cur
	if shown == "" {
		shown = "?"
	}
	got, ok := writeRead(l.DynTJPath, t.want)
	t.tickDynTJ, t.tickDynTJSet = got, true
	if ok {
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
		if up-t.coolT0 >= c.TJGuardCool {
			l.TJState = "armed"
			t.resetTimers()
			l.logf("tj: guard re-armed (tj=%d <= %d for %ds)", now, c.TJGuardRearm, c.TJGuardCool)
		}
	} else {
		t.coolSet = false
	}
}

// tjHot 是布防中的一轮：芯片温度不低于保险阈值持续 TJ_GUARD_HOLD 秒后触发保护，否则记为布防。
func (l *Layer) tjHot(t *tjState, c *conf.Config, now int64) {
	up := l.Sys.Uptime()
	if now >= c.TJGuard {
		if !t.hotSet {
			t.hotT0, t.hotSet = up, true
		}
		if hot := up - t.hotT0; hot >= c.TJGuardHold {
			l.TJState = "guard"
			t.resetTimers()
			l.logf("tj: guard trip (tj=%d >= %d for %ds)", now, c.TJGuard, hot)
			return
		}
	} else {
		t.hotSet = false
	}
	l.TJState = "armed"
}

// ExitCleanup 是退出清理里的配置层部分：配置层文件保留（原厂其余规则都在），但芯片阈值回到出厂值，
// 守护不在就没有 Tj 保险；撤下或接管途中被结束时把未确认的恢复写入文件，新实例重新读取补做。
func (l *Layer) ExitCleanup() {
	if l.State == "active" || strings.HasPrefix(l.State, "error:") {
		l.lay.rsDTJ = !l.DynTJWrite(TJFactory)
	}
	l.PendSave()
}

// LogStart 写启动日志里配置层与芯片阈值这一行。
func (l *Layer) LogStart() {
	c := l.Cfg
	l.logf("  TJ_LAYER=%d GPU_STOCK_OFF=%d target=%d guard=%d/%ds rearm=%d/%ds",
		c.TJLayer, c.GPUStockOff, c.TJTarget, c.TJGuard, c.TJGuardHold, c.TJGuardRearm, c.TJGuardCool)
}
