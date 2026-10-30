package engine

// docs/daemon-v3.md「三处行为变化」与 V2Compat 开关。

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func compat(o *Options) { o.V2Compat = true }

// 变化 1：轮次顺序。v3 先 tj_step 再 layer_tick；V2Compat 恢复 v2 的 layer_tick 在前。
func TestOrderTJBeforeLayer(t *testing.T) {
	f := newFx(t, "")
	f.start().Tick()
	eq(t, "v3", strings.Join(f.ticks, ","), "tj,layer")
	g := newFx(t, "", compat)
	g.start().Tick()
	eq(t, "v2compat", strings.Join(g.ticks, ","), "layer,tj")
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
	// V2Compat：每轮照读，tdie 900 触发保险丝
	g := newFx(t, "", compat)
	g.w(pUSB, "0")
	g.w(pTdie, "900")
	ge := g.start()
	ge.Tick()
	ge.Tick()
	m = g.state()
	eq(t, "compat tdie", m["tdie"]+"|"+m["cp_vbus"]+"|"+m["cp_ibus"], "900|9000|1000")
	contains(t, g.log(), "fuse trip: tdie 900>=850; charge only (cpu/gpu curve kept)")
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

// 变化 2：未接电时充电恢复与放行读回不同才写。WTR/force_active 设为只读：写入会失败；
// 读回已是目标值时 v3 不写所以成功，V2Compat 照写所以报 error。
func TestUnpluggedChargeDedup(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root 下只读权限不生效")
	}
	run := func(compatMode bool, wtr, fa string, chargeEnable int64) (string, string) {
		var muts []func(*Options)
		if compatMode {
			muts = append(muts, compat)
		}
		f := newFx(t, "", muts...)
		f.w(pUSB, "0")
		e := f.start()
		e.Tick() // IDLE -> ARMED
		e.cfg.ChargeEnable = chargeEnable
		f.w(pWTR, wtr)
		f.w(f.vote+"/force_active", fa)
		os.Chmod(f.p(pWTR), 0o444)
		os.Chmod(f.p(f.vote+"/force_active"), 0o444)
		e.Tick()
		return e.chMode, f.r(pWTR)
	}
	// 充电温控关闭 -> original：读回已是 0，不写
	m, w := run(false, "0", "0", 0)
	eq(t, "v3 original", m+"/"+w, "original/0")
	m, w = run(true, "0", "0", 0)
	eq(t, "compat original", m+"/"+w, "error/0")
	// 读回不是 0：照写（只读文件写失败即 error），说明去重只跳过读回相同的项
	m, _ = run(false, "1", "0", 0)
	eq(t, "v3 original differs", m, "error")
	// 放行（T 低于首档）：读回已是 WTR=1、force_active=0，不写
	m, w = run(false, "1", "0", 1)
	eq(t, "v3 bypass", m+"/"+w, "bypass/1")
	// V2Compat：放行照写失败，回原厂再照写失败
	m, _ = run(true, "1", "0", 1)
	eq(t, "compat bypass", m, "error")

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
		e.cfg.RuntimeCurve = "420:2000 460:1000"
		e.state = "ARMED"
		var o []string
		for _, b := range bodies {
			e.body = b
			e.runtimeStep()
			o = append(o, fmt.Sprintf("%d:s%s@%d", b, f.r(f.cd0), e.rtHystTh))
		}
		return strings.Join(o, " ")
	}
	eq(t, "hyst 20", run(20, 470, 450, 441, 440, 439, 400, 399, 419, 421), "470:s2@460 450:s2@460 441:s2@460 440:s2@460 439:s1@420 400:s1@420 399:s0@0 419:s0@0 421:s1@420")
	eq(t, "hyst 0 = v2", run(0, 470, 450, 441, 439, 400), "470:s2@460 450:s1@420 441:s1@420 439:s1@420 400:s0@0")

	// 记忆在曲线文本变化、交还、功能关闭时清零
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 1, "RUNTIME_ENABLE": 1, "RUNTIME_WITHDRAW": 570, "RUNTIME_HYST": 20})
	e.cfg.RuntimeCurve, e.state = "420:2000 460:1000", "ARMED"
	e.body = 470
	e.runtimeStep()
	e.cfg.RuntimeCurve = "420:2000 460:1000 " // 文本变化
	e.body = 450
	e.runtimeStep()
	eq(t, "curve change", fmt.Sprintf("s%s@%d", f.r(f.cd0), e.rtHystTh), "s1@420")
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
	e.cfg.GPUCurve = "420:1100000000 460:578000000"
	e.tabG0 = []int64{1200000000, 1100000000, 578000000}
	e.state = "ARMED"
	var o []string
	for _, b := range []int64{470, 445, 439, 399} {
		e.body = b
		e.gpuStep()
		o = append(o, fmt.Sprintf("%d:s%s@%d", b, f.r(f.cdg), e.gpuHystTh))
	}
	eq(t, "gpu hyst", strings.Join(o, " "), "470:s2@460 445:s2@460 439:s1@420 399:s0@0")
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

// 整轮：回差键进 state.txt 末尾两键
func TestHystStateKeys(t *testing.T) {
	f := newFx(t, "GPU_ENABLE=1\nGPU_CURVE=300:578000000\nRUNTIME_CURVE=300:2000\n")
	f.body = 350
	e := f.start()
	e.Tick()
	m := f.state()
	eq(t, "keys", m["rt_hyst_th"]+"/"+m["gpu_hyst_th"], "300/300")
}
