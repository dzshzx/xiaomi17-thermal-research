package engine

// docs/daemon-v3.md「三处行为变化」。

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// 变化 1：轮次顺序。先 tj_step 再 layer_tick（v2 是 layer_tick 在前）。
func TestOrderTJBeforeLayer(t *testing.T) {
	f := newFx(t, "")
	f.start().Tick()
	eq(t, "v3", strings.Join(f.ticks, ","), "tj,layer")
}

// 变化 2：未接电不读 CP 三节点（state 留空），tdie 读数即使超限也不触发保险丝
func TestUnpluggedSkipsCP(t *testing.T) {
	f := newFx(t, "")
	f.w(pUSB, "0")
	f.w(pTdie, "900")
	e := f.start()
	e.Tick()
	e.Tick()
	m := f.state()
	eq(t, "tdie/vbus/ibus", m["tdie"]+"|"+m["cp_vbus"]+"|"+m["cp_ibus"]+"|"+m["usb"], "|||0")
	eq(t, "mode", m["mode"], "ARMED")
}

// 变化 2 的边界：无线充电（usb/online=0 而 wireless/online=1）算接电，照读 CP，tdie 保险丝照常；
// usb/online 节点读不到时按接电处理，CP 保险丝不能因为读不到而失效。
func TestWirelessOrUnreadableUSBReadsCP(t *testing.T) {
	f := newFx(t, "")
	f.w(pUSB, "0")
	f.w("/sys/class/power_supply/wireless/online", "1")
	f.w(pTdie, "900")
	e := f.start()
	e.Tick()
	e.Tick()
	m := f.state()
	eq(t, "wireless tdie", m["tdie"]+"|"+m["usb"], "900|0")
	contains(t, f.log(), "fuse trip: tdie 900>=850; charge only (cpu/gpu curve kept)")

	g := newFx(t, "")
	os.Remove(g.p(pUSB))
	g.w(pTdie, "900")
	ge := g.start()
	ge.Tick()
	ge.Tick()
	m = g.state()
	eq(t, "no usb node tdie", m["tdie"]+"|"+m["usb"], "900|")
	contains(t, g.log(), "fuse trip: tdie 900>=850; charge only (cpu/gpu curve kept)")
}

// 变化 2 的例外：CP 保险丝已因 tdie 跳闸时拔线后继续读 CP，否则无法 re-arm
func TestUnpluggedTdieTripStillReadsCP(t *testing.T) {
	f := newFx(t, "")
	f.w(pTdie, "900")
	e := f.start()
	e.Tick()
	e.Tick()
	eq(t, "tripped", e.state+"/"+e.tripSrc, "TRIPPED/tdie")
	f.w(pUSB, "0")
	f.w(pTdie, "700")
	e.cfg.RearmHold = 4
	e.Tick()
	eq(t, "tdie read", f.state()["tdie"], "700")
	e.Tick()
	eq(t, "re-armed", e.state, "ARMED")
	contains(t, f.log(), "re-arm: src=tdie batt=350 tdie=700 held 4s")
	// re-arm 后不再读
	e.Tick()
	eq(t, "after rearm", f.state()["tdie"], "")
}

// 变化 2：未接电时充电恢复与放行读出不同才写。WTR/force_active 设为只读：写入会失败；
// 读出已是目标值时不写所以成功；读出不同时照写，写失败报 error。
func TestUnpluggedChargeDedup(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root 下只读权限不生效")
	}
	run := func(wtr, fa string, chargeEnable int64, crv ...string) (string, string) {
		f := newFx(t, "")
		f.w(pUSB, "0")
		e := f.start()
		e.Tick() // IDLE -> ARMED
		e.cfg.ChargeEnable = chargeEnable
		if len(crv) > 0 {
			e.cfg.ChargeCurve = crv[0]
		}
		f.w(pWTR, wtr)
		f.w(f.vote+"/force_active", fa)
		os.Chmod(f.p(pWTR), 0o444)
		os.Chmod(f.p(f.vote+"/force_active"), 0o444)
		e.Tick()
		return e.chMode, f.r(pWTR)
	}
	// 充电温控关闭 -> original：读出已是 0，不写
	m, w := run("0", "0", 0)
	eq(t, "v3 original", m+"/"+w, "original/0")
	// 读出不是 0：照写（只读文件写失败即 error），说明去重只跳过读出相同的项
	m, _ = run("1", "0", 0)
	eq(t, "v3 original differs", m, "error")
	// 放行（曲线没有合法档位；有档位时任何温度都封顶）：读出已是 WTR=1、force_active=0，不写
	m, w = run("1", "0", 1, "x:1")
	eq(t, "v3 bypass", m+"/"+w, "bypass/1")

	// 读不到时照写
	f := newFx(t, "")
	f.w(pUSB, "0")
	e := f.start()
	e.unplug = true
	os.Remove(f.p(pWTR))
	if !e.chargeOriginal(true) {
		t.Error("missing WTR must be written (created) like shell")
	}
	eq(t, "created", f.r(pWTR), "0")
	// 接电时照常每轮写
	g := newFx(t, "")
	ge := g.start()
	ge.Tick()
	ge.cfg.ChargeEnable = 0
	os.Chmod(g.p(pWTR), 0o444)
	ge.Tick()
	eq(t, "plugged writes", ge.chMode, "error")
}

// 变化 3：CPU 机身曲线降温回差。升温立即进档；降温要低于档阈值减回差才放宽；回差 0 等于 v2。
func TestRuntimeHysteresis(t *testing.T) {
	run := func(hyst int64, bodies ...int64) string {
		f, e := seg(t)
		f.setConf(e, map[string]int64{"ENABLE": 1, "RUNTIME_ENABLE": 1, "RUNTIME_WITHDRAW": 0, "RUNTIME_HYST": hyst})
		e.cfg.RuntimeCurve = "420:0/0 460:2000 500:1000" // 每档温度是上界：<=42 不限，<=46 s1，更热 s2
		e.state = "ARMED"
		var o []string
		for _, b := range bodies {
			e.body = b
			e.runtimeStep()
			o = append(o, fmt.Sprintf("%d:s%s@%d", b, f.r(f.cd0), e.rtHystTh))
		}
		return strings.Join(o, " ")
	}
	eq(t, "hyst 20", run(20, 470, 460, 441, 440, 439, 420, 401, 400, 399, 421), "470:s2@500 460:s2@500 441:s2@500 440:s1@460 439:s1@460 420:s1@460 401:s1@460 400:s0@420 399:s0@420 421:s1@460")
	eq(t, "hyst 0", run(0, 470, 460, 441, 420, 300), "470:s2@500 460:s1@460 441:s1@460 420:s0@420 300:s0@420")

	// 记忆在曲线文本变化、交还、功能关闭时清零
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 1, "RUNTIME_ENABLE": 1, "RUNTIME_WITHDRAW": 570, "RUNTIME_HYST": 20})
	e.cfg.RuntimeCurve, e.state = "420:0/0 460:2000 500:1000", "ARMED"
	e.body = 470
	e.runtimeStep()
	e.cfg.RuntimeCurve = "420:0/0 460:2000 500:1000 " // 文本变化
	e.body = 450
	e.runtimeStep()
	eq(t, "curve change", fmt.Sprintf("s%s@%d", f.r(f.cd0), e.rtHystTh), "s1@460")
	e.body = 470
	e.runtimeStep()
	e.body = 600
	e.runtimeStep()
	eq(t, "withdrawn", fmt.Sprintf("%s@%d", e.rtDesc, e.rtHystTh), "withdrawn@0")
	e.body = 470
	e.runtimeStep()
	e.cfg.RuntimeEnable = 0
	e.runtimeStep()
	eq(t, "disabled", fmt.Sprintf("%s@%d", e.rtDesc, e.rtHystTh), "off@0")
	// 电池保险丝整机退让撤曲线时清零
	e.cfg.RuntimeEnable, e.body = 1, 470
	e.runtimeStep()
	e.cfg.FuseCPUKeep, e.t, e.cp, e.state = 0, i64(490), nil, "ARMED"
	e.fuseStep()
	eq(t, "fuse", fmt.Sprintf("%s@%d", e.rtDesc, e.rtHystTh), "fuse@0")
}

// 变化 3：GPU 曲线降温回差，写进 state 的 gpu_hyst_th；交还与关闭时清零
func TestGPUHysteresis(t *testing.T) {
	f, e := gpuSeg(t)
	e.cfg.GPUHyst = 20
	e.cfg.GPUCurve = "420:0 460:1100000000 500:578000000"
	e.tabG0 = []int64{1200000000, 1100000000, 578000000}
	e.state = "ARMED"
	var o []string
	for _, b := range []int64{470, 445, 440, 399} {
		e.body = b
		e.gpuStep()
		o = append(o, fmt.Sprintf("%d:s%s@%d", b, f.r(f.cdg), e.gpuHystTh))
	}
	eq(t, "gpu hyst", strings.Join(o, " "), "470:s2@500 445:s2@500 440:s1@460 399:s0@420")
	e.body = 470
	e.gpuStep()
	e.cfg.GPUWithdraw, e.body = 500, 520
	e.gpuStep()
	eq(t, "withdrawn", fmt.Sprintf("%s@%d", e.gpuDesc, e.gpuHystTh), "withdrawn@0")
	contains(t, f.log(), "gpu: withdrawn (body=520 >= 500)")
	contains(t, f.log(), "gpu: withdrawn body=520")
	e.cfg.GPUWithdraw, e.body = 0, 470
	e.gpuStep()
	e.cfg.GPUEnable = 0
	e.gpuStep()
	eq(t, "disabled", fmt.Sprintf("%s/%s@%d/%s", e.gpuDesc, boolStr(e.gpuActive), e.gpuHystTh, f.r(f.cdg)), "off/0@0/0")
	contains(t, f.log(), "gpu: disabled")
}

// 整轮：回差字段进 state.txt 末尾两项
func TestHystStateKeys(t *testing.T) {
	f := newFx(t, "GPU_ENABLE=1\nGPU_CURVE=300:578000000\nRUNTIME_CURVE=300:2000\n")
	f.body = 350
	e := f.start()
	e.Tick()
	m := f.state()
	eq(t, "keys", m["rt_hyst_th"]+"/"+m["gpu_hyst_th"], "300/300")
}

// CPU、GPU 曲线每档温度是上界：比首档凉按首档、恰好等于归该档、高于末档仍按末档，直到交还温度
func TestUpperBoundCurves(t *testing.T) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 1, "RUNTIME_ENABLE": 1, "RUNTIME_WITHDRAW": 600, "RUNTIME_HYST": 0})
	e.cfg.RuntimeCurve = "420:2000 460:1000"
	e.state = "ARMED"
	var o []string
	for _, b := range []int64{300, 420, 421, 460, 470, 599, 600} {
		e.body = b
		e.runtimeStep()
		o = append(o, fmt.Sprintf("%d:%s", b, e.rtDesc))
	}
	eq(t, "cpu upper", strings.Join(o, " "), "300:p0:2000 p6:follow 420:p0:2000 p6:follow 421:p0:1000 p6:follow 460:p0:1000 p6:follow 470:p0:1000 p6:follow 599:p0:1000 p6:follow 600:withdrawn")

	g, ge := gpuSeg(t)
	ge.cfg.GPUHyst, ge.cfg.GPUWithdraw = 0, 0
	ge.cfg.GPUCurve = "420:0 460:1100000000 500:578000000"
	ge.tabG0 = []int64{1200000000, 1100000000, 578000000}
	ge.state = "ARMED"
	o = nil
	for _, b := range []int64{300, 420, 421, 460, 461, 700} {
		ge.body = b
		ge.gpuStep()
		o = append(o, fmt.Sprintf("%d:%s/s%s", b, ge.gpuDesc, g.r(g.cdg)))
	}
	eq(t, "gpu upper", strings.Join(o, " "), "300:nolimit/s0 420:nolimit/s0 421:cap 1100000000(s1)/s1 460:cap 1100000000(s1)/s1 461:cap 578000000(s2)/s2 700:cap 578000000(s2)/s2")
}
