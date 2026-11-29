package engine

// 移植自 scripts/safety_cases/cases_01.py 的主循环分段用例：shell 测试截取 run.sh 的 ① ② ②b ③ ⑤ 段，
// 先给全局变量赋值再执行该段；这里同样在启动段之后直接设置字段，再调用对应的步骤函数。
// 每个用例注释里标原用例名。配置类用例（load_conf、安装器）归 conf 包，ctl 用例归 ctl 包。

import (
	"fmt"
	"testing"
)

// seg 启动引擎并把状态调成 shell 分段测试的起点：shell 测试样本里 RT_REL=0（run_core.sh 的全局初值），
// 曲线回差置 0（v2 没有回差）。
func seg(t *testing.T) (*fx, *Engine) {
	f := newFx(t, "")
	e := f.start()
	e.rtRel = false
	e.cfg.RuntimeHyst, e.cfg.GPUHyst = 0, 0
	e.cfg.RuntimeTrigger = 51000
	e.tabF0 = []int64{3000, 2000, 1000}
	e.tabF6 = []int64{3000, 2000, 1000}
	return f, e
}

func (f *fx) chOut() string { return "WTR=" + f.r(pWTR) + " CH_MODE=" + f.e.chMode }

// 总开关关闭后的第二轮
func TestCaseDisabledSecondRound(t *testing.T) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 0, "CHARGE_ENABLE": 1})
	e.state, e.chMode, e.rtActive, e.boostActive = "ARMED", "limit:5000", true, false
	e.chargeStep()
	e.stateMachine()
	e.chargeStep()
	eq(t, "out", "WTR="+f.r(pWTR)+" mode="+e.state, "WTR=0 mode=IDLE")
}

// 充电曲线关闭
func TestCaseChargeDisabled(t *testing.T) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 1, "CHARGE_ENABLE": 0})
	e.state, e.chMode = "ARMED", "limit:5000"
	e.chargeStep()
	eq(t, "out", f.chOut(), "WTR=0 CH_MODE=original")
}

// 退出清理
func TestCaseExitCleanup(t *testing.T) {
	f, e := seg(t)
	f.w(pWTR, "1")
	e.cleanup()
	eq(t, "WTR", f.r(pWTR), "0")
}

// 热端回原厂后REASSERT；对照：回原厂且未运行REASSERT
func TestCaseHotBandOriginal(t *testing.T) {
	for _, withState := range []bool{true, false} {
		f, e := seg(t)
		f.w(pWTR, "1")
		e.state, e.chMode, e.t = "ARMED", "bypass", i64(560)
		e.cfg.ChargeCurve = "550:0"
		e.chargeStep()
		if withState {
			e.stateMachine()
		}
		eq(t, "out", f.chOut(), "WTR=0 CH_MODE=original")
	}
}

func gpuSeg(t *testing.T) (*fx, *Engine) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 1, "GPU_ENABLE": 1, "GPU_WITHDRAW": 0})
	e.tabG0 = []int64{1200000000, 578000000}
	return f, e
}

// tdie跳闸保留GPU；对照：ARMED时GPU保留
func TestCaseGPUKeptOnTdie(t *testing.T) {
	for _, st := range []string{"TRIPPED", "ARMED"} {
		f, e := gpuSeg(t)
		e.state, e.tripSrc = st, "tdie"
		e.gpuActive, e.gpuDesc, e.gpuLast = true, "cap", "cap"
		f.body = 400
		e.body = 400
		e.cfg.GPUCurve = "300:578000000"
		f.w(f.cdg, "1")
		e.gpuStep()
		eq(t, st, fmt.Sprintf("GPU_ACTIVE=%s GPU_DESC=%s", boolStr(e.gpuActive), e.gpuDesc), "GPU_ACTIVE=1 GPU_DESC=cap 578000000(s1)")
	}
}

// GPU零值档
func TestCaseGPUZeroBand(t *testing.T) {
	f, e := gpuSeg(t)
	e.state, e.gpuActive, e.gpuDesc, e.gpuLast = "ARMED", true, "cap", "cap"
	e.body = 560
	e.cfg.GPUCurve = "200:1200000000 500:1100000000 550:0"
	e.tabG0 = []int64{1200000000, 1100000000, 578000000}
	f.w(f.cdg, "2")
	e.gpuStep()
	eq(t, "GPU_STATE", f.r(f.cdg), "0")
}

// 投票台账缺失
func TestCaseVoteMissing(t *testing.T) {
	f, e := seg(t)
	e.state, e.chMode, e.t = "ARMED", "bypass", i64(460)
	e.cfg.ChargeCurve, e.cfg.ChargeClamp = "450:5000", 0
	removeAll(f.p("/dev/ksm_wnuw"))
	e.vote = ""
	f.w(pWTR, "1")
	e.chargeStep()
	eq(t, "out", f.chOut(), "WTR=0 CH_MODE=original")
	contains(t, f.log(), "charge: votable 不可用，恢复原厂")
}

// 限流成功
func TestCaseLimitOK(t *testing.T) {
	f, e := seg(t)
	e.state, e.chMode, e.t = "ARMED", "bypass", i64(460)
	e.cfg.ChargeCurve, e.cfg.ChargeClamp = "450:5000", 0
	e.chargeStep()
	eq(t, "out", fmt.Sprintf("WTR=%s MODE=%s FORCE=%s ACTIVE=%s", f.r(pWTR), e.chMode, f.r(f.vote+"/force_val"), f.r(f.vote+"/force_active")),
		"WTR=0 MODE=limit:5000 FORCE=5000 ACTIVE=1")
}

// 限流写失败
func TestCaseLimitWriteFail(t *testing.T) {
	f, e := seg(t)
	e.state, e.chMode, e.t = "ARMED", "bypass", i64(460)
	e.cfg.ChargeCurve, e.cfg.ChargeClamp = "450:5000", 0
	f.breakNode(f.vote + "/force_val")
	f.w(pWTR, "1")
	e.chargeStep()
	eq(t, "out", f.chOut(), "WTR=0 CH_MODE=original")
	contains(t, f.log(), "charge: limit failed; restoring original")
}

// 电池读数缺失恢复原厂
func TestCaseBattMissing(t *testing.T) {
	f, e := seg(t)
	e.state, e.chMode, e.t = "ARMED", "bypass", nil
	f.w(pWTR, "1")
	e.chargeStep()
	eq(t, "out", f.chOut(), "WTR=0 CH_MODE=original")
}

// 启动转入 ARMED 不提前放行
func TestCaseArmNoEarlyBypass(t *testing.T) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 1, "CHARGE_ENABLE": 0})
	e.state, e.chMode = "IDLE", "original"
	e.stateMachine()
	eq(t, "out", "WTR="+f.r(pWTR)+" mode="+e.state, "WTR=0 mode=ARMED")
}

// 台账晚挂载恢复限流
func TestCaseVoteLateMount(t *testing.T) {
	f, e := seg(t)
	e.state, e.chMode, e.t = "ARMED", "bypass", i64(460)
	e.cfg.ChargeCurve, e.cfg.ChargeClamp = "450:5000", 0
	e.vote = ""
	e.chargeStep()
	eq(t, "out", f.chOut(), "WTR=0 CH_MODE=limit:5000")
}

// 电池跳闸撤回GPU（shell 用例未设 FUSE_CPU_KEEP，RT_ALLOW 段按 !=1 判为整机退让）
func TestCaseGPUWithdrawnOnBattTrip(t *testing.T) {
	_, e := gpuSeg(t)
	e.cfg.FuseCPUKeep = 0
	e.state, e.tripSrc, e.gpuActive, e.gpuDesc, e.gpuLast = "TRIPPED", "batt", true, "cap", "cap"
	e.gpuStep()
	eq(t, "out", fmt.Sprintf("GPU_ACTIVE=%s GPU_DESC=%s", boolStr(e.gpuActive), e.gpuDesc), "GPU_ACTIVE=0 GPU_DESC=off")
}

// 充电曲线没有合法档位时放行；有档位时比首档还凉也按首档封顶（每档温度是上界）
func TestCaseBypass(t *testing.T) {
	f, e := seg(t)
	e.state, e.chMode, e.t = "ARMED", "original", i64(350)
	e.cfg.ChargeCurve = "x:5000"
	e.chargeStep()
	eq(t, "无合法档位放行", f.chOut(), "WTR=1 CH_MODE=bypass")
	f, e = seg(t)
	e.state, e.chMode, e.t = "ARMED", "original", i64(350)
	e.cfg.ChargeCurve, e.cfg.ChargeClamp = "450:5000", 0
	e.chargeStep()
	eq(t, "低于首档按首档", f.chOut(), "WTR=0 CH_MODE=limit:5000")
}

// 充电选档：温度 <= 某档温度即用该档，恰好等于归该档；高于末档仍用末档
func TestCaseChargeUpperBound(t *testing.T) {
	_, e := chHystSeg(t, "350:6000 410:6000 430:6000 450:5000 470:4000")
	o := ""
	for _, T := range []int64{200, 350, 351, 450, 451, 470, 471, 600} {
		e.chBandSet = false // 只看选档，不带回差记录
		e.t = i64(T)
		e.chargeStep()
		o += fmt.Sprintf(" %d:%s", T, e.chMode)
	}
	eq(t, "上界选档", o[1:], "200:limit:6000 350:limit:6000 351:limit:6000 450:limit:5000 451:limit:4000 470:limit:4000 471:limit:4000 600:limit:4000")
}

func chHystSeg(t *testing.T, crv string) (*fx, *Engine) {
	f, e := seg(t)
	e.state, e.chMode = "ARMED", "bypass"
	e.cfg.ChargeCurve, e.cfg.ChargeClamp, e.cfg.ChargeHyst = crv, 0, 10
	return f, e
}

// 充电回差：越过台阶后回落不立即放宽
func TestCaseChargeHystHold(t *testing.T) {
	f, e := chHystSeg(t, "430:15000 440:8000")
	e.t = i64(441)
	e.chargeStep()
	e.t = i64(429) // 已低于 43°C，但未低于 43°C 减回差
	e.chargeStep()
	a := f.r(f.vote + "/force_val")
	e.t = i64(421)
	e.chargeStep()
	b := f.r(f.vote + "/force_val")
	e.t = i64(420)
	e.chargeStep()
	eq(t, "out", fmt.Sprintf("a=%s b=%s c=%s MODE=%s", a, b, f.r(f.vote+"/force_val"), e.chMode), "a=8000 b=8000 c=15000 MODE=limit:15000")
}

// 充电回差：升温立即收紧
func TestCaseChargeHystRise(t *testing.T) {
	f, e := chHystSeg(t, "430:15000 440:8000")
	e.t = i64(430)
	e.chargeStep()
	a := f.r(f.vote + "/force_val")
	e.t = i64(431)
	e.chargeStep()
	eq(t, "F", a+" "+f.r(f.vote+"/force_val"), "15000 8000")
}

// 充电回差跨过不止一档：回落时最多保持当前档，不因 T+回差 落进更高档而收得更紧
func TestCaseChargeHystClamp(t *testing.T) {
	f, e := chHystSeg(t, "430:15000 440:8000 450:5000")
	e.cfg.ChargeHyst = 30
	e.t = i64(435)
	e.chargeStep()
	e.t = i64(425)
	e.chargeStep()
	eq(t, "out", f.r(f.vote+"/force_val")+" MODE="+e.chMode, "8000 MODE=limit:8000")
}

// 单档曲线：任何温度都按这一档封顶，不再放行
func TestCaseChargeHystBypass(t *testing.T) {
	f, e := chHystSeg(t, "430:15000")
	e.t = i64(431)
	e.chargeStep()
	e.t = i64(425)
	e.chargeStep()
	a := e.chMode
	e.t = i64(300)
	e.chargeStep()
	eq(t, "out", a+" "+e.chMode+" WTR="+f.r(pWTR), "limit:15000 limit:15000 WTR=0")
}

// 恢复失败不报原厂成功
func TestCaseRestoreFailError(t *testing.T) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 0, "CHARGE_ENABLE": 1})
	e.state, e.chMode, e.t, e.boostActive = "ARMED", "bypass", i64(350), false
	f.breakNode(pWTR)
	e.chargeStep()
	e.stateMachine()
	eq(t, "CH_MODE", e.chMode, "error")
	contains(t, f.log(), "charge: restore failed")
}

// R4：交还原厂 CPU 限频时 cpu_nolimit_temp 未确认归零，不得记为已交还；下一轮继续撤。
func rtw(t *testing.T) (*fx, *Engine) {
	f, e := seg(t)
	f.setConf(e, map[string]int64{"ENABLE": 1, "RUNTIME_ENABLE": 1, "RUNTIME_WITHDRAW": 570})
	e.state, e.tripSrc = "ARMED", ""
	e.cfg.RuntimeCurve = "460:1000"
	e.rtActive, e.rtLast, e.body = false, "", 470
	e.runtimeStep()
	return f, e
}

func (f *fx) rte() string {
	return fmt.Sprintf("rt=%s desc=%s nl=%s", boolStr(f.e.rtActive), f.e.rtDesc, f.r(pNL))
}

func TestCaseRTWithdraw(t *testing.T) {
	// 交还原厂正常对照
	f, e := rtw(t)
	e.body = 600
	e.runtimeStep()
	eq(t, "交还原厂正常对照", f.rte(), "rt=0 desc=withdrawn nl=0")

	// 交还写失败不记已交还
	f, e = rtw(t)
	f.breakNode(pNL)
	e.body = 600
	e.runtimeStep()
	eq(t, "交还写失败不记已交还", f.rte(), "rt=0 desc=release_error nl=")
	contains(t, f.log(), "runtime: release not confirmed (nolimit=); will retry")

	// 交还写失败恢复后重试成功
	f, e = rtw(t)
	f.breakNode(pNL)
	e.body = 600
	e.runtimeStep()
	f.fixNode(pNL, "51000")
	e.runtimeStep()
	eq(t, "交还写失败恢复后重试成功", f.rte(), "rt=0 desc=withdrawn nl=0")

	// 关闭运行曲线时写失败后重试
	f, e = rtw(t)
	f.breakNode(pNL)
	e.cfg.RuntimeEnable = 0
	e.runtimeStep()
	a := e.rtDesc
	f.fixNode(pNL, "51000")
	e.runtimeStep()
	eq(t, "关闭运行曲线时写失败后重试", a+" "+f.rte(), "release_error rt=0 desc=off nl=0")

	// 持续失败保持待重试
	f, e = rtw(t)
	f.breakNode(pNL)
	e.body = 600
	e.runtimeStep()
	e.runtimeStep()
	e.runtimeStep()
	eq(t, "持续失败保持待重试", e.rtDesc, "release_error")
	if n := countLines(f.log(), "runtime: release not confirmed"); n != 1 {
		t.Errorf("release not confirmed logged %d times, want 1", n)
	}
}

// N1：交还未确认时只重试 cpu_nolimit_temp，不再反复清零冷却设备（原厂在两轮之间重新限频要保留）
func TestCaseRTRetryKeepsStock(t *testing.T) {
	n1 := func(f *fx) string {
		return fmt.Sprintf("pending=%s desc=%s c0=%s c1=%s", boolStr(f.e.rtRel), f.e.rtDesc, f.r(f.cd0), f.r(f.cd1))
	}
	sys2 := func(f *fx) { f.w(f.cd0, "2"); f.w(f.cd1, "2") }
	for name, prep := range map[string]func(f *fx, e *Engine){
		"过热交还":    func(f *fx, e *Engine) { e.body = 600 },
		"关闭CPU曲线": func(f *fx, e *Engine) { e.cfg.RuntimeEnable = 0 },
		"电池保险丝":   func(f *fx, e *Engine) { e.state, e.tripSrc, e.cfg.FuseCPUKeep = "TRIPPED", "batt", 0 },
	} {
		f, e := rtw(t)
		f.breakNode(pNL)
		prep(f, e)
		e.runtimeStep()
		sys2(f)
		e.runtimeStep()
		e.runtimeStep()
		eq(t, "交还重试不清零原厂限频（"+name+"）", n1(f), "pending=1 desc=release_error c0=2 c1=2")
	}
	// 首次交还仍清零一次
	f, e := rtw(t)
	f.breakNode(pNL)
	e.body = 600
	e.runtimeStep()
	eq(t, "首次交还仍清零一次", n1(f), "pending=1 desc=release_error c0=0 c1=0")
	// 交还重试恢复后重新接管可再写上限
	f, e = rtw(t)
	f.breakNode(pNL)
	e.body = 600
	e.runtimeStep()
	f.fixNode(pNL, "51000")
	e.body = 470
	e.runtimeStep()
	eq(t, "交还重试恢复后重新接管可再写上限", fmt.Sprintf("rt=%s pending=%s c0=%s nl=%s", boolStr(e.rtActive), boolStr(e.rtRel), f.r(f.cd0), f.r(pNL)),
		"rt=1 pending=0 c0=2 nl=51000")
}

// N5：曲线零值末档进入原厂后保留档位记录，降温按回差放宽
func TestCaseChargeZeroBand(t *testing.T) {
	run := func(crv string) string {
		f, e := seg(t)
		_ = f
		f.setConf(e, map[string]int64{"ENABLE": 1, "CHARGE_ENABLE": 1, "CHARGE_CLAMP": 0, "FUSE_TEMP": 485, "TDIE_FUSE": 1250, "CHARGE_HYST": 10})
		e.cfg.ChargeCurve = crv
		e.state, e.tripSrc, e.cp, e.chMode = "ARMED", "", i64(400), "x"
		o := ""
		for _, T := range []int64{460, 450, 441, 440} {
			e.t = i64(T)
			e.fuseStep()
			e.chargeStep()
			o += fmt.Sprintf(" %d:%s", T, e.chMode)
		}
		return o[1:]
	}
	eq(t, "零值末档保留回差", run("400:8000 450:5000 480:0"), "460:original 450:original 441:original 440:limit:5000")
	eq(t, "非零末档回差对照", run("400:8000 450:5000 480:3000"), "460:limit:3000 450:limit:3000 441:limit:3000 440:limit:5000")

	// 关闭充电温控仍清档位
	f, e := seg(t)
	_ = f
	e.cfg.ChargeCurve, e.cfg.ChargeClamp, e.cfg.ChargeHyst = "400:8000 450:5000 480:0", 0, 10
	e.state, e.t = "ARMED", i64(460)
	e.chargeStep()
	e.cfg.ChargeEnable = 0
	e.chargeStep()
	e.cfg.ChargeEnable = 1
	e.t = i64(450)
	e.chargeStep()
	eq(t, "关闭充电温控仍清档位", e.chMode, "limit:5000")
}
