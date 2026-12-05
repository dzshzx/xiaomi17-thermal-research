package engine

import (
	"fmt"
	"strconv"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/curve"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/nodes"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// setCPUState 写两簇冷却设备 state；两簇都写入且读取一致才返回 true。
func (e *Engine) setCPUState(s0, s6 int) bool {
	ok := true
	for _, p := range []struct {
		dir string
		v   int
	}{{e.cdL0, s0}, {e.cdL1, s6}} {
		if p.dir == "" || !nodes.WriteCheck(p.dir+"/cur_state", strconv.Itoa(p.v)) {
			ok = false
		}
	}
	return ok
}

func (e *Engine) nolimitOn() {
	nodes.Write(e.env.Sys(paths.NoLimit), strconv.FormatInt(e.cfg.RuntimeTrigger, 10))
}

// nolimitOff 读出为 0 才算撤销；节点不存在视为无需撤销。
func (e *Engine) nolimitOff() bool {
	nl := e.env.Sys(paths.NoLimit)
	if !nodes.Exists(nl) {
		return true
	}
	nodes.Write(nl, "0")
	v, _ := nodes.ReadValue(nl)
	return v == "0"
}

// runtimeRelease 撤销运行曲线，交还原厂；以 cpu_nolimit_temp 读出 0 为准。
// 冷却设备尽力归零一次即可：交还后由原厂接管，不能为了读取一致反复重写。
func (e *Engine) runtimeRelease() bool {
	ok := e.nolimitOff()
	e.setCPUState(0, 0)
	return ok
}

// rtRelease：desc 为交还成功后的 RT_DESC。首次交还撤豁免并把两簇冷却设备归零一次；之后的重试只撤豁免——
// 冷却设备此时归原厂所有，原厂在两轮之间重新写入的限频不能被清掉。
func (e *Engine) rtRelease(desc string) bool {
	var ok bool
	if e.rtRel {
		ok = e.nolimitOff()
	} else {
		ok = e.runtimeRelease()
	}
	if ok {
		e.rtActive, e.rtDesc, e.rtRel = false, desc, false
		return true
	}
	e.rtActive, e.rtRel = false, true
	if e.rtDesc != "release_error" {
		v, _ := nodes.ReadValue(e.env.Sys(paths.NoLimit))
		e.Logf("runtime: release not confirmed (nolimit=%s); will retry", v)
	}
	e.rtDesc = "release_error"
	return false
}

// tjCurveEval 等价于 tj_curve_eval：回差记忆（TJCTh）由 layer 持有。
func (e *Engine) tjCurveEval(t *int64) (curve.RT, bool) { return e.l.TJCurveEval(t) }

// upperEval 是 CPU/GPU 曲线选档：每档温度是该档的上界（curve.UpperIndex），比首档凉按首档、高于末档仍按末档，
// 降温回差见 curve.UpperHyst。返回档下标，曲线没有合法档位时为 -1；mem 记所在档的温度，曲线文本变化时清零。
func upperEval(t, hyst int64, mem *int64, memCurve *string, crv string, ths []int64) int {
	if *memCurve != crv {
		*mem, *memCurve = 0, crv
	}
	k := curve.UpperHyst(t, hyst, *mem, ths)
	if k < 0 {
		*mem = 0
		return -1
	}
	*mem = ths[k]
	return k
}

func (e *Engine) clearRTHyst()  { e.rtHystTh = 0 }
func (e *Engine) clearGPUHyst() { e.gpuHystTh = 0 }

// cpuStates 把一档运行曲线换成两簇 state：V0 为 0 时 0；V6 空则跟随性能核同档位，为 0 时 0。
func (e *Engine) cpuStates(r curve.RT) (int, int) {
	s0 := 0
	if r.V0 != 0 {
		s0 = curve.StateOfFreq(r.V0, e.tabF0)
	}
	s6 := s0
	if r.V6Set {
		s6 = 0
		if r.V6 != 0 {
			s6 = curve.StateOfFreq(r.V6, e.tabF6)
		}
	}
	return s0, s6
}

func v6Text(r curve.RT) string {
	if !r.V6Set {
		return "follow"
	}
	return strconv.FormatInt(r.V6, 10)
}

// rtAllowed 是 RT_ALLOW：CPU 曲线只在功能关闭或电池保险丝且 FUSE_CPU_KEEP=0 时放手；
// tdie 过热不影响 CPU 曲线（否则 CPU 被打回工厂表，实测 1.3–1.7GHz）。
func (e *Engine) rtAllowed() bool {
	if e.cfg.Enable != 1 {
		return false
	}
	return !e.batteryFuseOff()
}

// batteryFuseOff：电池保险丝跳闸且选择整机退让。
func (e *Engine) batteryFuseOff() bool {
	return e.state == "TRIPPED" && e.tripSrc == "batt" && e.cfg.FuseCPUKeep != 1
}

// runtimeStep 是主循环 ② 运行侧曲线。
func (e *Engine) runtimeStep() {
	c := &e.cfg
	body := e.body
	if c.Enable == 1 && c.RuntimeEnable == 1 && e.rtAllowed() {
		// 过热交还原厂优先：cpu_nolimit_temp 是全局节点，交还必然同时影响两簇
		if c.RuntimeWithdraw > 0 && body >= c.RuntimeWithdraw {
			e.clearRTHyst()
			if e.rtActive || e.rtRel {
				if e.rtRelease("withdrawn") {
					e.Logf("runtime: withdrawn (body=%d >= %d)", body, c.RuntimeWithdraw)
				}
			} else if e.rtDesc == "error" {
				e.rtDesc = "withdrawn"
			}
		} else {
			e.runtimeCurve(body)
		}
		e.rtLast = e.rtDesc
		return
	}
	e.clearRTHyst()
	if e.rtActive || e.rtRel {
		rd := "off"
		if e.batteryFuseOff() {
			rd = "fuse"
		}
		if e.rtRelease(rd) {
			e.Logf("runtime: disabled (%s)", rd)
		}
		e.rtLast = e.rtDesc
	} else if e.rtDesc == "error" {
		e.rtDesc = "off"
		e.rtLast = e.rtDesc
	}
}

func (e *Engine) readCPUMax() *int64 {
	if e.cpuMax != nil {
		return e.cpuMax()
	}
	if v, ok := e.l.ConsumeTickCPU(); ok {
		return v
	}
	return e.l.CPUMax()
}

func (e *Engine) rtCurve(raw string) ([]curve.RT, []int64) {
	if e.rtCurveRaw != raw || (raw != "" && e.rtCurveEnts == nil) {
		e.rtCurveRaw = raw
		e.rtCurveEnts = curve.RTSorted(raw)
		ths := make([]int64, len(e.rtCurveEnts))
		for i, en := range e.rtCurveEnts {
			ths[i] = en.Th
		}
		e.rtCurveThs = ths
	}
	return e.rtCurveEnts, e.rtCurveThs
}

func (e *Engine) gpuCurve(raw string) ([]curve.Entry, []int64) {
	if e.gpuCurveRaw != raw || (raw != "" && e.gpuCurveEnts == nil) {
		e.gpuCurveRaw = raw
		e.gpuCurveEnts = curve.Sorted(raw)
		ths := make([]int64, len(e.gpuCurveEnts))
		for i, en := range e.gpuCurveEnts {
			ths[i] = en.Th
		}
		e.gpuCurveThs = ths
	}
	return e.gpuCurveEnts, e.gpuCurveThs
}

// runtimeCurve：芯片温度曲线（实验项）与机身曲线各自算出档位，每簇取较严（state 更大）的那个。
func (e *Engine) runtimeCurve(body int64) {
	tjcpu := e.readCPUMax()
	e.l.TJCPU = tjcpu
	tst, tst6, tjcDesc := 0, 0, ""
	if r, ok := e.tjCurveEval(tjcpu); ok {
		tst, tst6 = e.cpuStates(r)
		tjcDesc = fmt.Sprintf(" tj:%d/%s@%d", r.V0, v6Text(r), e.l.TJCTh)
	}
	tjTail := ""
	if tjcDesc != "" {
		tjTail = " tjcpu=" + optStr(tjcpu) + tjcDesc
	}
	ents, ths := e.rtCurve(e.cfg.RuntimeCurve)
	k := upperEval(body, e.cfg.RuntimeHyst, &e.rtHystTh, &e.rtHystCurve, e.cfg.RuntimeCurve, ths)
	st, st6 := tst, tst6
	desc := "nolimit" + tjcDesc
	capped := k >= 0 && !(ents[k].V0 == 0 && ents[k].V6Set && ents[k].V6 == 0)
	var r curve.RT
	if capped {
		r = ents[k]
		s0, s6 := e.cpuStates(r)
		st, st6 = max(s0, tst), max(s6, tst6)
		desc = fmt.Sprintf("p0:%d p6:%s%s", r.V0, v6Text(r), tjcDesc)
	}
	// 先写上限并读取核对，再放宽原厂表；任一簇失败则撤豁免，下一轮重试
	if e.setCPUState(st, st6) {
		e.nolimitOn()
		e.rtActive, e.rtRel, e.rtDesc = true, false, desc
		if e.rtDesc != e.rtLast {
			if capped {
				e.Logf("runtime: cap p0=%d(s%d) p6=%s(s%d) body=%d%s", r.V0, st, v6Text(r), st6, body, tjTail)
			} else {
				tail := ""
				if tjcDesc != "" {
					tail = fmt.Sprintf("%s s%d/s%d", tjTail, tst, tst6)
				}
				e.Logf("runtime: nolimit no-cap (body=%d)%s", body, tail)
			}
		}
		return
	}
	e.rtRelease("error")
	if e.rtDesc == "error" && e.rtDesc != e.rtLast {
		if capped {
			e.Logf("runtime: cap write s%d/s%d not confirmed (l0=%s l1=%s); stock limits kept", st, st6, or(e.cdL0, "MISSING"), or(e.cdL1, "MISSING"))
		} else {
			e.Logf("runtime: cap reset not confirmed (l0=%s l1=%s); stock limits kept", or(e.cdL0, "MISSING"), or(e.cdL1, "MISSING"))
		}
	}
}

// gpuStep 是主循环 ②b GPU 上限曲线（独立项，默认关闭；与 CPU 曲线互不影响）。
// GPU 上限 = 冷却设备 type=gpu 与 type=kgsl 取较严者，state 就是频率档位序号（0=满频）。
// 原厂会按体感与场景反复改写，所以每轮都要重写。
func (e *Engine) gpuStep() {
	c := &e.cfg
	body := e.body
	if c.Enable == 1 && c.GPUEnable == 1 && e.rtAllowed() && e.cdGPU != "" {
		cur := e.cdGPU + "/cur_state"
		if c.GPUWithdraw > 0 && body >= c.GPUWithdraw {
			e.clearGPUHyst()
			if e.gpuDesc != "withdrawn" {
				// 只在本模块持有时归零一次；之后 GPU 冷却设备归原厂
				if e.gpuActive {
					nodes.Write(cur, "0")
				}
				e.gpuDesc = "withdrawn"
				e.Logf("gpu: withdrawn (body=%d >= %d)", body, c.GPUWithdraw)
			}
			e.gpuActive = false
		} else {
			ents, ths := e.gpuCurve(c.GPUCurve)
			// 0 档 = 不限（写 state0），desc 与曲线无档位时相同
			if k := upperEval(body, c.GPUHyst, &e.gpuHystTh, &e.gpuHystCurve, c.GPUCurve, ths); k >= 0 && ents[k].V != 0 {
				val := ents[k].V
				gs := curve.StateOfFreq(val, e.tabG0)
				nodes.Write(cur, strconv.Itoa(gs))
				e.gpuActive = true
				e.gpuDesc = fmt.Sprintf("cap %d(s%d)", val, gs)
			} else {
				nodes.Write(cur, "0")
				e.gpuActive = true
				e.gpuDesc = "nolimit"
			}
		}
		if e.gpuDesc != e.gpuLast {
			e.Logf("gpu: %s body=%d", e.gpuDesc, body)
			e.gpuLast = e.gpuDesc
		}
		return
	}
	e.clearGPUHyst()
	if e.gpuActive {
		if e.cdGPU != "" {
			nodes.Write(e.cdGPU+"/cur_state", "0")
		}
		e.gpuActive = false
		e.gpuDesc, e.gpuLast = "off", "off"
		e.log("gpu: disabled")
	}
}
