package engine

// 移植自 scripts/safety_cases/cases_02.py 的主循环分段用例（F4、M-2、M-3、W4、C1、芯片温度曲线等）。

import (
	"fmt"
	"os"
	"testing"
)

// F4：CPU 上限写失败、节点缺失或读出不符时，不得保留原厂限频豁免
func rt0(t *testing.T) (*fx, *Engine) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 1, "RUNTIME_ENABLE": 1, "RUNTIME_WITHDRAW": 0})
	e.state, e.tripSrc = "ARMED", ""
	e.cfg.RuntimeCurve = "460:1000"
	e.rtActive, e.rtLast = true, ""
	f.w(pNL, "51000")
	return f, e
}

func (f *fx) rtOut() string {
	return fmt.Sprintf("rt=%s desc=%s nl=%s c0=%s c1=%s", boolStr(f.e.rtActive), f.e.rtDesc, f.r(pNL), f.r(f.cd0), f.r(f.cd1))
}

func TestCaseCPUCapWrite(t *testing.T) {
	// CPU上限正常对照
	f, e := rt0(t)
	e.body = 470
	e.runtimeStep()
	eq(t, "CPU上限正常对照", f.rtOut(), "rt=1 desc=p0:1000 p6:follow nl=51000 c0=2 c1=2")

	cases := []struct {
		name string
		body int64
		prep func(f *fx, e *Engine)
	}{
		{"CPU上限单簇写失败撤豁免", 470, func(f *fx, e *Engine) { f.breakNode(f.cd1) }},
		{"CPU上限双簇写失败撤豁免", 470, func(f *fx, e *Engine) { f.breakNode(f.cd1); f.breakNode(f.cd0) }},
		{"CPU上限节点缺失撤豁免", 470, func(f *fx, e *Engine) { e.cdL1 = "" }},
		// shell 用 /dev/null 符号链接造「写入成功、读出不符」；这里改用只写文件（读取失败即空串），不碰真实 /dev
		{"CPU上限读回不符撤豁免", 470, func(f *fx, e *Engine) {
			if os.Getuid() == 0 {
				t.Skip("root 下权限位不生效")
			}
			os.Chmod(f.p(f.cd1), 0o200)
		}},
		{"CPU未过热放开写失败撤豁免", 300, func(f *fx, e *Engine) { f.breakNode(f.cd1) }},
	}
	for _, c := range cases {
		f, e := rt0(t)
		e.body = c.body
		c.prep(f, e)
		e.runtimeStep()
		eq(t, c.name, fmt.Sprintf("rt=%s desc=%s nl=%s", boolStr(e.rtActive), e.rtDesc, f.r(pNL)), "rt=0 desc=error nl=0")
	}

	// CPU上限故障恢复后重新接管
	f, e = rt0(t)
	e.body = 470
	f.breakNode(f.cd1)
	e.runtimeStep()
	a := boolStr(e.rtActive) + "/" + f.r(pNL)
	f.fixNode(f.cd1, "0")
	e.runtimeStep()
	eq(t, "CPU上限故障恢复后重新接管", a+" "+f.rtOut(), "0/0 rt=1 desc=p0:1000 p6:follow nl=51000 c0=2 c1=2")
	contains(t, f.log(), "runtime: cap write s2/s2 not confirmed (l0=")
}

// 第五轮 M-2：保险丝、退出清理只清零本模块持有的冷却设备
func (f *fx) cd2() { f.w(f.cd0, "2"); f.w(f.cd1, "2"); f.w(f.cdg, "2") }

func (f *fx) cdOut() string {
	return fmt.Sprintf("c0=%s c1=%s g=%s desc=%s gdesc=%s nl=%s", f.r(f.cd0), f.r(f.cd1), f.r(f.cdg), f.e.rtDesc, f.e.gpuDesc, f.r(pNL))
}

func fz(t *testing.T, keep int64) (*fx, *Engine) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 1, "FUSE_TEMP": 480, "TDIE_FUSE": 850, "FUSE_CPU_KEEP": keep})
	e.state, e.tripSrc, e.t, e.cp = "ARMED", "", i64(490), i64(400)
	return f, e
}

func TestCaseFuseOwnership(t *testing.T) {
	// 电池跳闸不清零未持有的冷却设备
	f, e := fz(t, 0)
	e.rtActive, e.rtRel, e.rtDesc, e.gpuActive, e.gpuDesc = false, false, "withdrawn", false, "withdrawn"
	f.cd2()
	e.fuseStep()
	eq(t, "电池跳闸不清零未持有的冷却设备", f.cdOut(), "c0=2 c1=2 g=2 desc=fuse gdesc=off nl=0")
	contains(t, f.log(), "fuse trip: batt 490>=480; runtime curve off, charge restored")

	// 电池跳闸交还持有的曲线
	f, e = fz(t, 0)
	e.rtActive, e.rtRel, e.rtDesc, e.gpuActive, e.gpuDesc = true, false, "nolimit", true, "cap"
	f.w(pNL, "51000")
	f.cd2()
	e.fuseStep()
	eq(t, "电池跳闸交还持有的曲线", f.cdOut(), "c0=0 c1=0 g=0 desc=fuse gdesc=off nl=0")

	// 电池跳闸时交还未确认只撤豁免
	f, e = fz(t, 0)
	e.rtActive, e.rtRel, e.rtDesc, e.gpuActive, e.gpuDesc = false, true, "release_error", false, "off"
	f.w(pNL, "51000")
	f.cd2()
	e.fuseStep()
	eq(t, "电池跳闸时交还未确认只撤豁免", f.cdOut(), "c0=2 c1=2 g=2 desc=fuse gdesc=off nl=0")

	// 电池跳闸只交还充电（FUSE_CPU_KEEP=1）
	f, e = fz(t, 1)
	e.rtActive, e.rtRel, e.rtDesc, e.gpuActive, e.gpuDesc, e.chMode = true, false, "nolimit", true, "cap", "limit:18400"
	f.w(pNL, "51000")
	f.cd2()
	f.w(pWTR, "1")
	e.fuseStep()
	eq(t, "电池跳闸只交还充电（FUSE_CPU_KEEP=1）",
		fmt.Sprintf("st=%s src=%s rt=%s %s %s g=%s gdesc=%s nl=%s wtr=%s", e.state, e.tripSrc, boolStr(e.rtActive), f.r(f.cd0), f.r(f.cd1), f.r(f.cdg), e.gpuDesc, f.r(pNL), f.r(pWTR)),
		"st=TRIPPED src=batt rt=1 2 2 g=2 gdesc=cap nl=51000 wtr=0")
	contains(t, f.log(), "fuse trip: batt 490>=480; charge only (cpu/gpu curve kept, FUSE_CPU_KEEP=1)")

	// 电池跳闸后曲线继续允许（FUSE_CPU_KEEP=1）/ 不允许（FUSE_CPU_KEEP=0）
	for keep, want := range map[int64]bool{1: true, 0: false} {
		_, e = fz(t, keep)
		e.state, e.tripSrc, e.cfg.RuntimeEnable = "TRIPPED", "batt", 0
		e.runtimeStep()
		if got := e.rtAllowed(); got != want {
			t.Errorf("FUSE_CPU_KEEP=%d allow=%v want %v", keep, got, want)
		}
	}
}

// 载荷集选择：正常 nogpu-nochg，保险丝期间换回充电段
func TestCaseLayerSetSelection(t *testing.T) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"TJ_LAYER": 1, "ENABLE": 1, "GPU_STOCK_OFF": 1, "CHG_STOCK_OFF": 1, "FUSE_CPU_KEEP": 1})
	e.t = i64(350) // v3 去掉原厂充电段要求模块能接管充电（电池温度可读、台账在），见 TestChargeSegmentsNeedOwnership
	o := ""
	for _, st := range [][2]string{{"ARMED", ""}, {"TRIPPED", "batt"}, {"TRIPPED", "tdie"}} {
		e.state, e.tripSrc = st[0], st[1]
		e.layerStep()
		o += fmt.Sprintf(" %s/%s=%s", e.state, e.tripSrc, f.lastSet)
	}
	e.cfg.FuseCPUKeep, e.state, e.tripSrc = 0, "TRIPPED", "batt"
	e.layerStep()
	o += " keep0=" + f.lastSet
	e.cfg.CHGStockOff, e.state, e.tripSrc = 0, "ARMED", ""
	e.layerStep()
	o += " chg0=" + f.lastSet
	e.cfg.GPUStockOff = 0
	e.layerStep()
	o += " both0=" + f.lastSet
	eq(t, "out", o[1:], "ARMED/=nogpu-nochg TRIPPED/batt=nogpu TRIPPED/tdie=nogpu keep0=base chg0=nogpu both0=base")
	if !f.lastWant {
		t.Error("want=1 expected with ENABLE=1 TJ_LAYER=1")
	}
	// disable / remove 标记文件存在时不要求接管
	f.mw("disable", "")
	e.layerStep()
	if f.lastWant {
		t.Error("disable marker must turn want off")
	}
}

// 退出清理不清零未持有的冷却设备 / 退出清理归零持有的冷却设备
func TestCaseCleanupOwnership(t *testing.T) {
	f, e := seg(t)
	e.rtActive, e.gpuActive, e.rtDesc, e.gpuDesc = false, false, "", ""
	f.w(pNL, "51000")
	f.cd2()
	e.cleanup()
	eq(t, "未持有", f.cdOut(), "c0=2 c1=2 g=2 desc= gdesc= nl=0")

	f, e = seg(t)
	e.rtActive, e.gpuActive, e.rtDesc, e.gpuDesc = true, true, "", ""
	f.cd2()
	e.cleanup()
	eq(t, "持有", f.cdOut(), "c0=0 c1=0 g=0 desc= gdesc= nl=0")
}

// M-3：新实例起步按"交还未确认"处理，上一实例被强杀留下的豁免要撤掉（不碰冷却设备）
func TestCaseStaleNolimitOnStart(t *testing.T) {
	m3 := func(enable, rtEnable int64, body int64) (*fx, *Engine) {
		f := newFx(t, "")
		e := f.start() // 不调用 seg：保留新实例的初值 RT_REL=1
		e.cfg.RuntimeHyst = 0
		f.w(pNL, "51000")
		e.tabF0, e.tabF6 = []int64{3000, 2000, 1000}, []int64{3000, 2000, 1000}
		e.state, e.cfg.RuntimeWithdraw, e.cfg.RuntimeCurve, e.rtLast = "ARMED", 570, "460:1000", ""
		f.cd2()
		e.cfg.Enable, e.cfg.RuntimeEnable, e.body = enable, rtEnable, body
		e.runtimeStep()
		return f, e
	}
	out := func(f *fx) string {
		return fmt.Sprintf("rt=%s pending=%s desc=%s nl=%s c0=%s", boolStr(f.e.rtActive), boolStr(f.e.rtRel), f.e.rtDesc, f.r(pNL), f.r(f.cd0))
	}
	f, _ := m3(1, 0, 300)
	eq(t, "强杀残留豁免：运行曲线关闭时撤销", out(f), "rt=0 pending=0 desc=off nl=0 c0=2")
	f, _ = m3(1, 1, 600)
	eq(t, "强杀残留豁免：交还区内撤销", out(f), "rt=0 pending=0 desc=withdrawn nl=0 c0=2")
	f, _ = m3(0, 1, 300)
	eq(t, "强杀残留豁免：总开关关闭时撤销", out(f), "rt=0 pending=0 desc=off nl=0 c0=2")
	f, _ = m3(1, 1, 470)
	eq(t, "新实例正常接管曲线", out(f), "rt=1 pending=0 desc=p0:1000 p6:follow nl=51000 c0=2")
}

// W4：上限不高于恢复温度时不能"恢复→立即再触发"
func TestCaseRearmLimits(t *testing.T) {
	run := func(src string, fuse, rearm, T int64, tdieFuse int64, cp *int64) string {
		f, e := seg(t)
		f.setConf(e, map[string]int64{"REARM_ENABLE": 1, "REARM_HOLD": 4, "TDIE_REARM": 750, "TDIE_FUSE": tdieFuse, "ENABLE": 1, "FUSE_TEMP": fuse, "REARM_TEMP": rearm})
		e.cp, e.hold, e.state, e.tripSrc, e.t = cp, 0, "TRIPPED", src, i64(T)
		e.stateMachine()
		e.stateMachine()
		e.stateMachine()
		return e.state
	}
	eq(t, "电池上限低于恢复温度时不解除", run("batt", 420, 430, 425, 850, nil), "TRIPPED")
	eq(t, "电池低于上限后照常解除", run("batt", 420, 430, 415, 850, nil), "ARMED")
	eq(t, "充电芯片上限低于恢复温度时不解除", run("tdie", 480, 430, 300, 700, i64(720)), "TRIPPED")
}

// 状态机 re-arm：tdie 触发只看 CP，hold 每轮加 2，到 REARM_HOLD 解除并写日志
func TestCaseRearmTdie(t *testing.T) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"REARM_ENABLE": 1, "REARM_HOLD": 4, "TDIE_REARM": 750, "TDIE_FUSE": 850, "FUSE_TEMP": 480, "REARM_TEMP": 430})
	e.state, e.tripSrc, e.t, e.cp = "TRIPPED", "tdie", i64(460), i64(700)
	e.stateMachine()
	eq(t, "hold", itoa(int64(e.hold)), "2")
	e.stateMachine()
	eq(t, "state", e.state+"/"+e.tripReason+"/"+e.tripSrc, "ARMED/re-armed/")
	contains(t, f.log(), "re-arm: src=tdie batt=460 tdie=700 held 4s")
	// 冷却中断时 hold 清零
	e.state, e.tripSrc, e.cp = "TRIPPED", "tdie", i64(700)
	e.stateMachine()
	e.cp = i64(800)
	e.stateMachine()
	eq(t, "hold reset", itoa(int64(e.hold)), "0")
}

// CPU写入错误在关闭曲线后不残留
func TestCaseCPUErrorClearedWhenOff(t *testing.T) {
	_, e := seg(t)
	e.cfg.Enable, e.cfg.RuntimeEnable = 1, 0
	e.state, e.rtActive, e.rtRel, e.rtDesc, e.rtLast, e.body = "ARMED", false, false, "error", "error", 300
	e.runtimeStep()
	eq(t, "desc", e.rtDesc, "off")
}

// C1 小修：充电器投票按 en 判断；en=1 v=0 交给系统，不再当作"读不到"而不钳位
func adp(t *testing.T, line string) (*fx, *Engine) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 1, "CHARGE_ENABLE": 1, "CHARGE_CLAMP": 1})
	e.state, e.chMode, e.t = "ARMED", "bypass", i64(460)
	e.cfg.ChargeCurve = "450:9000"
	f.w(f.vote+"/status", "curr_max: jeita:\t\t\ten=1 v=8136\n"+line)
	f.w(pWTR, "1")
	return f, e
}

func (f *fx) adpOut() string {
	return fmt.Sprintf("mode=%s fa=%s fv=%s wtr=%s", f.e.chMode, f.r(f.vote+"/force_active"), f.r(f.vote+"/force_val"), f.r(pWTR))
}

func TestCaseAdapterVote(t *testing.T) {
	for _, c := range []struct{ name, line, want string }{
		{"充电器投票启用时钳位", "curr_max: adapter:\t\t\ten=1 v=6000", "mode=limit:6000 fa=1 fv=6000 wtr=0"},
		{"充电器投票高于曲线不改曲线值", "curr_max: adapter:\t\t\ten=1 v=24000", "mode=limit:9000 fa=1 fv=9000 wtr=0"},
		{"充电器投票未启用不钳位", "curr_max: adapter:\t\t\ten=0 v=3000", "mode=limit:9000 fa=1 fv=9000 wtr=0"},
		{"充电器投票为0交给系统", "curr_max: adapter:\t\t\ten=1 v=0", "mode=original fa=0 fv=0 wtr=0"},
		{"充电器投票缺失按曲线", "curr_max: channel:\t\t\ten=1 v=18400", "mode=limit:9000 fa=1 fv=9000 wtr=0"},
	} {
		f, e := adp(t, c.line)
		e.chargeStep()
		eq(t, c.name, f.adpOut(), c.want)
	}
	// 系统保护投票（jeita、sw_ocp）：电池低于首档（此处 45°C）时不论 CHARGE_CLAMP 都钳位；首档及以上以曲线为准
	for _, c := range []struct {
		name, status string
		clamp        int64
		temp         int64
		want         string
	}{
		{"首档以下按电池温度保护钳位", "curr_max: jeita:\t\t\ten=1 v=6000", 0, 440, "mode=limit:6000 fa=1 fv=6000 wtr=0"},
		{"首档及以上不按电池温度保护钳位", "curr_max: jeita:\t\t\ten=1 v=6000", 0, 460, "mode=limit:9000 fa=1 fv=9000 wtr=0"},
		{"恰在首档不按电池温度保护钳位", "curr_max: jeita:\t\t\ten=1 v=6000", 0, 450, "mode=limit:9000 fa=1 fv=9000 wtr=0"},
		{"电池温度保护未启用不钳位", "curr_max: jeita:\t\t\ten=0 v=1000", 0, 440, "mode=limit:9000 fa=1 fv=9000 wtr=0"},
		{"电池温度保护为0交给系统", "curr_max: jeita:\t\t\ten=1 v=0", 0, 440, "mode=original fa=0 fv=0 wtr=0"},
		{"过流保护钳位", "curr_max: sw_ocp:\t\t\ten=1 v=3000\ncurr_max: jeita:\t\t\ten=1 v=6000", 1, 440, "mode=limit:3000 fa=1 fv=3000 wtr=0"},
		{"取充电器与保护中最小", "curr_max: adapter:\t\t\ten=1 v=5000\ncurr_max: jeita:\t\t\ten=1 v=7000", 1, 440, "mode=limit:5000 fa=1 fv=5000 wtr=0"},
	} {
		f, e := adp(t, "")
		e.cfg.ChargeClamp, e.t = c.clamp, i64(c.temp)
		f.w(f.vote+"/status", c.status)
		e.chargeStep()
		eq(t, c.name, f.adpOut(), c.want)
	}
	f0, e0 := adp(t, "")
	f0.w(f0.vote+"/status", "curr_max: jeita:\t\t\ten=1 v=0")
	e0.chMode, e0.t = "limit:9000", i64(440)
	e0.chargeStep()
	contains(t, f0.log(), "charge: jeita vote 0; handing back to stock")
	// 充电器投票为0后恢复仍按回差
	f, e := adp(t, "curr_max: adapter:\t\t\ten=1 v=0")
	e.cfg.ChargeCurve, e.cfg.ChargeHyst = "430:9000 450:5000", 10
	e.chargeStep()
	f.w(f.vote+"/status", "curr_max: adapter:\t\t\ten=1 v=24000")
	e.t = i64(425) // 先前记在第二档（t=460）；降到 42.5°C 未低于 43°C 减回差，仍按第二档
	e.chargeStep()
	eq(t, "充电器投票为0后恢复仍按回差", f.adpOut(), "mode=limit:5000 fa=1 fv=5000 wtr=0")
}

// vote_effective：第一条含 effective= 的行，取最后一个 effective= 之后的内容
func TestVoteEffective(t *testing.T) {
	f, e := seg(t)
	f.w(f.vote+"/status", "curr_max: jeita: en=1 v=8136\ncurr_max: x effective=A effective=DEBUG v=5000\neffective=later")
	eq(t, "eff", e.voteEffective(), "DEBUG v=5000")
	e.vote = ""
	eq(t, "no vote", e.voteEffective(), "")
}

// TJ_CURVE（芯片温度曲线，实验项）：与机身曲线取较严；回差；无命中不封顶
func tjc(t *testing.T) (*fx, *Engine) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 1, "RUNTIME_ENABLE": 1, "RUNTIME_WITHDRAW": 0, "TJ_CURVE_HYST": 3000})
	e.state = "ARMED"
	e.cfg.RuntimeCurve = "200:3628800/4608000"
	e.tabF0 = []int64{3628800, 3302400, 2745600}
	e.tabF6 = []int64{4608000, 3859200, 3513600, 2745600}
	e.cfg.TJCurve = "100000:3628800/3859200 103000:3302400/3513600"
	e.l.TJCTh = 0
	e.rtActive, e.rtRel, e.rtDesc, e.rtLast, e.body = false, false, "off", "off", 400
	return f, e
}

func (f *fx) tz(a, b int64) { f.cpuT = i64(max(a, b)) }

func (f *fx) c01() string { return "c0=" + f.r(f.cd0) + " c1=" + f.r(f.cd1) }

func TestCaseTJCurve(t *testing.T) {
	f, e := tjc(t)
	f.tz(95000, 90000)
	e.runtimeStep()
	eq(t, "芯片曲线：低温不封顶", fmt.Sprintf("%s desc=%s th=%d", f.c01(), e.rtDesc, e.l.TJCTh), "c0=0 c1=0 desc=p0:3628800 p6:4608000 th=0")

	f, e = tjc(t)
	e.cfg.RuntimeCurve = "200:0/0 300:3628800/4608000" // 机身在两簇都不限的档
	e.body = 150
	f.tz(100500, 0)
	e.runtimeStep()
	eq(t, "芯片曲线：机身未到档只按芯片曲线", f.c01()+" desc="+e.rtDesc, "c0=0 c1=1 desc=nolimit tj:3628800/3859200@100000")
	contains(t, f.log(), "runtime: nolimit no-cap (body=150) tjcpu=100500 tj:3628800/3859200@100000 s0/s1")

	f, e = tjc(t)
	f.tz(100500, 90000)
	e.runtimeStep()
	eq(t, "芯片曲线：100°C 第一档", fmt.Sprintf("%s th=%d", f.c01(), e.l.TJCTh), "c0=0 c1=1 th=100000")

	f, e = tjc(t)
	f.tz(99000, 103200)
	e.runtimeStep()
	eq(t, "芯片曲线：103°C 第二档（性能核触发）", fmt.Sprintf("%s th=%d", f.c01(), e.l.TJCTh), "c0=1 c1=2 th=103000")

	f, e = tjc(t)
	st := func() string { return fmt.Sprintf("%s@%d", f.r(f.cd1), e.l.TJCTh) }
	f.tz(103200, 0)
	e.runtimeStep()
	f.tz(100500, 0)
	e.runtimeStep()
	a := st()
	f.tz(99900, 0)
	e.runtimeStep()
	b := st()
	f.tz(96900, 0)
	e.runtimeStep()
	eq(t, "芯片曲线：回差内不放宽、回差外放宽", a+" "+b+" "+st(), "2@103000 1@100000 0@0")

	f, e = tjc(t)
	e.cfg.RuntimeCurve = "200:2745600/4608000"
	f.tz(100500, 0)
	e.runtimeStep()
	eq(t, "芯片曲线与机身曲线取较严", f.c01(), "c0=2 c1=1")

	f, e = tjc(t)
	e.cfg.TJCurve = ""
	f.tz(108000, 0)
	e.runtimeStep()
	eq(t, "芯片曲线为空不影响原逻辑", f.c01()+" desc="+e.rtDesc, "c0=0 c1=0 desc=p0:3628800 p6:4608000")

	f, e = tjc(t)
	f.cpuT = nil
	e.runtimeStep()
	eq(t, "芯片曲线传感器缺失不封顶", fmt.Sprintf("%s th=%d", f.c01(), e.l.TJCTh), "c0=0 c1=0 th=0")
}

// boost 校核：BOOST_ENABLE=1 时外部改成 0 要改回并只记一次；BOOST_ENABLE=0 关闭并在恢复时写回 1
func TestCaseBoost(t *testing.T) {
	f, e := seg(t)
	f.w(pBoost, "0")
	e.boostStep()
	e.boostStep()
	eq(t, "corrected", f.r(pBoost), "1")
	if n := countLines(f.log(), "boost: corrected 0 -> 1 (外部改动且无人还原)"); n != 1 {
		t.Errorf("corrected logged %d times", n)
	}
	e.cfg.BoostEnable = 0
	e.boostStep()
	eq(t, "disabled", f.r(pBoost)+boolStr(e.boostActive), "01")
	contains(t, f.log(), "boost: disabled (Prime 上限降至 4396800)")
	e.cfg.BoostEnable = 1
	e.boostStep()
	eq(t, "restored", f.r(pBoost)+boolStr(e.boostActive), "10")
	contains(t, f.log(), "boost: restored")
	// 状态机 ARMED -> IDLE（总开关关闭）时同样还原 boost
	e.cfg.BoostEnable = 0
	e.boostStep()
	e.state, e.cfg.Enable = "ARMED", 0
	e.stateMachine()
	eq(t, "disabled by ENABLE=0", e.state+f.r(pBoost), "IDLE1")
}

// 保险丝来源升级：先 tdie 触发、随后电池真热，必须升级为 batt 并收回 CPU 曲线（FUSE_CPU_KEEP=0）
func TestCaseFuseUpgrade(t *testing.T) {
	f, e := fz(t, 0)
	e.t, e.cp = i64(400), i64(900)
	e.rtActive = true
	f.w(pNL, "51000")
	e.fuseStep()
	eq(t, "tdie", e.state+"/"+e.tripSrc+"/"+boolStr(e.rtActive), "TRIPPED/tdie/1")
	contains(t, f.log(), "fuse trip: tdie 900>=850; charge only (cpu/gpu curve kept)")
	// tdie 已跳闸时同一来源不重复触发
	e.fuseStep()
	if n := countLines(f.log(), "fuse trip: tdie"); n != 1 {
		t.Errorf("tdie trip logged %d times", n)
	}
	e.t = i64(490)
	e.fuseStep()
	eq(t, "batt", e.state+"/"+e.tripSrc+"/"+boolStr(e.rtActive)+"/"+e.rtDesc+"/"+f.r(pNL), "TRIPPED/batt/0/fuse/0")
}
