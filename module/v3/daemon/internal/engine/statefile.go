package engine

import (
	"os"
	"strconv"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/nodes"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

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

// countBind 等价于 grep -c 'thermal_message/cpu_nolimit_temp' /proc/mounts；读不到为空（下一轮重查）。
func (e *Engine) countBind() string {
	b, err := os.ReadFile(e.env.Sys(paths.ProcMounts))
	if err != nil {
		return ""
	}
	n := 0
	for _, ln := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		if strings.Contains(ln, "thermal_message/cpu_nolimit_temp") {
			n++
		}
	}
	return strconv.Itoa(n)
}

// stateValues 生成本轮 state.txt 的字段值（与 stateKeys 一一对应）。
// 节点读数每轮直接读；机身七个传感器复用本轮读数；绑定挂载计数只用于显示，每 15 轮（约 30 秒）重查一次。
func (e *Engine) stateValues() map[string]string {
	c := &e.cfg
	l := e.l
	now := e.now()
	e.bindAge++
	if e.nlBind == "" || e.bindAge >= 15 {
		e.nlBind = e.countBind()
		e.bindAge = 0
	}
	s := e.sensors
	d := e.dirs
	i := itoa
	sens := "pa1:" + optStr(s[0]) + " ct:" + optStr(s[1]) + " pa2:" + optStr(s[2]) + " qt:" + optStr(s[3]) +
		" wt:" + optStr(s[4]) + " bt:" + optStr(s[5]) + " cu:" + optStr(s[6])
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
	sub := func(dir, name string) string {
		if dir == "" {
			return ""
		}
		return rv(dir + "/" + name)
	}
	return map[string]string{
		"ts":            now.Format("2006-01-02 15:04:05"),
		"ts_epoch":      strconv.FormatInt(now.Unix(), 10),
		"mode":          e.state,
		"body":          i(e.body),
		"dirs":          "F:" + i(d[0]) + " B:" + i(d[1]) + " L:" + i(d[2]) + " R:" + i(d[3]) + " T:" + i(d[4]),
		"sensors":       sens,
		"rt_enable":     i(c.RuntimeEnable),
		"rt_active":     boolStr(e.rtActive),
		"rt_desc":       or(e.rtDesc, "off"),
		"trip_src":      e.tripSrc,
		"nolimit":       rv(e.env.Sys(paths.NoLimit)),
		"cdev0":         sub(e.cdL0, "cur_state"),
		"cdev1":         sub(e.cdL1, "cur_state"),
		"gpu_enable":    i(c.GPUEnable),
		"gpu_active":    boolStr(e.gpuActive),
		"gpu_desc":      or(e.gpuDesc, "off"),
		"gpu_cdev":      sub(e.cdGPU, "cur_state"),
		"gpu_max":       rv(e.env.Sys(paths.GPUMax)),
		"p0_max":        rv(e.env.Sys(paths.P0Max)),
		"p0_min":        rv(e.env.Sys(paths.P0Min)),
		"p6_max":        rv(e.env.Sys(paths.P6Max)),
		"p6_min":        rv(e.env.Sys(paths.P6Min)),
		"ch_enable":     i(c.ChargeEnable),
		"ch_mode":       e.chMode,
		"ch_band":       chBand,
		"batt":          optStr(e.t),
		"tdie":          optStr(e.cp),
		"usb":           e.usb,
		"ch_effective":  e.voteEffective(),
		"usb_uv":        rv(e.env.Sys(paths.USBUV)),
		"usb_ua":        rv(e.env.Sys(paths.USBUA)),
		"bat_ua":        rv(e.env.Sys(paths.BattUA)),
		"cp_vbus":       cpVbus,
		"cp_ibus":       cpIbus,
		"wtr":           rv(e.env.Sys(paths.WTR)),
		"wctrl":         rv(e.env.Sys(paths.WCtrl)),
		"conf_sha":      e.confSHA,
		"boost_enable":  i(c.BoostEnable),
		"boost":         rv(e.env.Sys(paths.Boost)),
		"sconfig":       rv(e.env.Sys(paths.SConfig)),
		"trip":          e.tripReason,
		"layer":         l.State,
		"layer_set":     l.Set,
		"layer_reload":  boolStr(l.ReloadPending),
		"gpu_stock_off": i(c.GPUStockOff),
		"chg_stock_off": i(c.CHGStockOff),
		"fuse_cpu_keep": i(c.FuseCPUKeep),
		"tj_cpu":        optStr(l.TJCPU),
		"tjc_th":        i(l.TJCTh),
		"tj_layer":      i(c.TJLayer),
		"tj_target":     i(c.TJTarget),
		"tj_state":      l.TJState,
		"tj_sensor":     tjs,
		"tj_max":        optStr(l.TJNow),
		"tj_guard":      i(c.TJGuard),
		"dyntj":         rv(l.DynTJPath),
		"hwtrip":        rv(l.HWTrip0),
		"gpu_trip":      rv(l.GTrip),
		"nolimit_bind":  e.nlBind,
		"trip_bad":      strconv.Itoa(l.TripBad),
		"trip_fixes":    strconv.Itoa(l.TripFixes),
		"rt_hyst_th":    i(e.rtHystTh),
		"gpu_hyst_th":   i(e.gpuHystTh),
	}
}

// writeState 是 ④ 状态文件（供 WebUI 读取）：按 stateKeys 顺序一行一个 key=value，写 .tmp 后改名。
func (e *Engine) writeState() {
	m := e.stateValues()
	var sb strings.Builder
	for _, k := range stateKeys {
		sb.WriteString(k + "=" + m[k] + "\n")
	}
	tmp := e.statePath + ".tmp"
	if os.WriteFile(tmp, []byte(sb.String()), 0o644) != nil {
		return
	}
	os.Rename(tmp, e.statePath)
}
