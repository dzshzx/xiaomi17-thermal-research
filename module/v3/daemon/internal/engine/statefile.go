package engine

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/nodes"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// stateCore 是决定 state.txt 是否需要立即写入文件的核心控制状态；
// 任意字段变化时当轮立即写盘，完全不变时按 10 秒心跳写入文件（远低于 WebUI 的 30 秒失活阈值）。
type stateCore struct {
	mode        string
	rtActive    bool
	rtDesc      string
	gpuActive   bool
	gpuDesc     string
	chMode      string
	chBand      int
	chBandSet   bool
	usb         string
	confSHA     string
	tripReason  string
	tripSrc     string
	layerState  string
	layerSet    string
	layerReload bool
	tjState     string
	tripBad     int
	tripFixes   int
	rtHystTh    int64
	gpuHystTh   int64
}

func (e *Engine) currentStateCore() stateCore {
	l := e.l
	return stateCore{
		mode: e.state, rtActive: e.rtActive, rtDesc: e.rtDesc,
		gpuActive: e.gpuActive, gpuDesc: e.gpuDesc,
		chMode: e.chMode, chBand: e.chBand, chBandSet: e.chBandSet,
		usb: e.usb, confSHA: e.confSHA,
		tripReason: e.tripReason, tripSrc: e.tripSrc,
		layerState: l.State, layerSet: l.Set, layerReload: l.ReloadPending,
		tjState: l.TJState, tripBad: l.TripBad, tripFixes: l.TripFixes,
		rtHystTh: e.rtHystTh, gpuHystTh: e.gpuHystTh,
	}
}

// rv 等价于 rval：节点读数原样输出（文本也原样），读不到为空。
func rv(path string) string {
	v, _ := nodes.ReadValue(path)
	return v
}

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

var bindNeedle = []byte("thermal_message/cpu_nolimit_temp")

// countBind 等价于 grep -c 'thermal_message/cpu_nolimit_temp' /proc/mounts；读不到为空（下一轮重查）。
func (e *Engine) countBind() string {
	b, err := os.ReadFile(e.env.Sys(paths.ProcMounts))
	if err != nil {
		return ""
	}
	b = bytes.TrimSuffix(b, []byte{'\n'})
	n := 0
	for len(b) > 0 {
		var ln []byte
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			ln, b = b[:i], b[i+1:]
		} else {
			ln, b = b, nil
		}
		if bytes.Contains(ln, bindNeedle) {
			n++
		}
	}
	return strconv.Itoa(n)
}

func writeKV(sb *strings.Builder, k, v string) {
	sb.WriteString(k)
	sb.WriteByte('=')
	sb.WriteString(v)
	sb.WriteByte('\n')
}

// writeState 是 ④ 状态文件（供 WebUI 读取）：按 stateKeys 顺序一行一个 key=value，写 .tmp 后改名。
// 核心控制状态变化时当轮立即写盘；稳态下每 10 秒心跳写盘（TickMS==0 的离线测试每轮写），省去空转时的展示节点读取与闪存写入。
func (e *Engine) writeState() {
	now := e.now()
	core := e.currentStateCore()
	if e.o.TickMS > 0 && e.stateWritten && core == e.stateCore {
		elapsed := now.Sub(e.stateLastWrite)
		if elapsed >= 0 && elapsed < 10*time.Second {
			return
		}
	}
	c := &e.cfg
	l := e.l
	e.bindAge++
	if e.nlBind == "" || e.bindAge >= 15 {
		e.nlBind = e.countBind()
		e.bindAge = 0
	}
	s := e.sensors
	d := e.dirs
	i := itoa
	cpVbus, cpIbus := "", ""
	if e.cpRead {
		cpVbus, cpIbus = rv(e.env.Sys(paths.CPVbus)), rv(e.env.Sys(paths.CPIbus))
	}
	chBand := ""
	if e.chBandSet {
		chBand = strconv.Itoa(e.chBand)
	}
	tjs := "fault"
	if l.TJNow != nil {
		tjs = "ok"
	}
	boostVal := e.tickBoost
	if !e.tickBoostSet {
		boostVal = rv(e.env.Sys(paths.Boost))
	}
	dyntjVal, ok := l.TickDynTJ()
	if !ok {
		dyntjVal = rv(l.DynTJPath)
	}
	gtripVal, ok := l.TickGTrip()
	if !ok {
		gtripVal = rv(l.GTrip)
	}
	sub := func(dir, name string) string {
		if dir == "" {
			return ""
		}
		return rv(dir + "/" + name)
	}

	var sb strings.Builder
	sb.Grow(1280)
	kv := func(k, v string) { writeKV(&sb, k, v) }
	kv("ts", now.Format("2006-01-02 15:04:05"))
	kv("ts_epoch", strconv.FormatInt(now.Unix(), 10))
	kv("mode", e.state)
	kv("body", i(e.body))
	kv("dirs", "F:"+i(d[0])+" B:"+i(d[1])+" L:"+i(d[2])+" R:"+i(d[3])+" T:"+i(d[4]))
	kv("sensors", "pa1:"+optStr(s[0])+" ct:"+optStr(s[1])+" pa2:"+optStr(s[2])+" qt:"+optStr(s[3])+
		" wt:"+optStr(s[4])+" bt:"+optStr(s[5])+" cu:"+optStr(s[6]))
	kv("rt_enable", i(c.RuntimeEnable))
	kv("rt_active", boolStr(e.rtActive))
	kv("rt_desc", or(e.rtDesc, "off"))
	kv("trip_src", e.tripSrc)
	kv("nolimit", rv(e.env.Sys(paths.NoLimit)))
	kv("cdev0", sub(e.cdL0, "cur_state"))
	kv("cdev1", sub(e.cdL1, "cur_state"))
	kv("gpu_enable", i(c.GPUEnable))
	kv("gpu_active", boolStr(e.gpuActive))
	kv("gpu_desc", or(e.gpuDesc, "off"))
	kv("gpu_cdev", sub(e.cdGPU, "cur_state"))
	kv("gpu_max", rv(e.env.Sys(paths.GPUMax)))
	kv("p0_max", rv(e.env.Sys(paths.P0Max)))
	kv("p0_min", rv(e.env.Sys(paths.P0Min)))
	kv("p6_max", rv(e.env.Sys(paths.P6Max)))
	kv("p6_min", rv(e.env.Sys(paths.P6Min)))
	kv("ch_enable", i(c.ChargeEnable))
	kv("ch_mode", e.chMode)
	kv("ch_band", chBand)
	kv("batt", optStr(e.t))
	kv("tdie", optStr(e.cp))
	kv("usb", e.usb)
	kv("ch_effective", e.voteEffective())
	kv("usb_uv", rv(e.env.Sys(paths.USBUV)))
	kv("usb_ua", rv(e.env.Sys(paths.USBUA)))
	kv("bat_ua", rv(e.env.Sys(paths.BattUA)))
	kv("cp_vbus", cpVbus)
	kv("cp_ibus", cpIbus)
	kv("wtr", rv(e.env.Sys(paths.WTR)))
	kv("wctrl", rv(e.env.Sys(paths.WCtrl)))
	kv("conf_sha", e.confSHA)
	kv("boost_enable", i(c.BoostEnable))
	kv("boost", boostVal)
	kv("sconfig", rv(e.env.Sys(paths.SConfig)))
	kv("trip", e.tripReason)
	kv("layer", l.State)
	kv("layer_set", l.Set)
	kv("layer_reload", boolStr(l.ReloadPending))
	kv("gpu_stock_off", i(c.GPUStockOff))
	kv("chg_stock_off", i(c.CHGStockOff))
	kv("fuse_cpu_keep", i(c.FuseCPUKeep))
	kv("tj_cpu", optStr(l.TJCPU))
	kv("tjc_th", i(l.TJCTh))
	kv("tj_layer", i(c.TJLayer))
	kv("tj_target", i(c.TJTarget))
	kv("tj_state", l.TJState)
	kv("tj_sensor", tjs)
	kv("tj_max", optStr(l.TJNow))
	kv("tj_guard", i(c.TJGuard))
	kv("dyntj", dyntjVal)
	kv("hwtrip", rv(l.HWTrip0))
	kv("gpu_trip", gtripVal)
	kv("nolimit_bind", e.nlBind)
	kv("trip_bad", strconv.Itoa(l.TripBad))
	kv("trip_fixes", strconv.Itoa(l.TripFixes))
	kv("rt_hyst_th", i(e.rtHystTh))
	kv("gpu_hyst_th", i(e.gpuHystTh))

	tmp := e.statePath + ".tmp"
	if os.WriteFile(tmp, []byte(sb.String()), 0o644) != nil {
		return
	}
	if os.Rename(tmp, e.statePath) == nil {
		e.stateCore, e.stateLastWrite, e.stateWritten = core, now, true
	}
}
