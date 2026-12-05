package engine

import (
	"strconv"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/body"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/conf"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/layer"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/nodes"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// Tick 执行主循环一轮（不含开头的等待）；返回 true 表示应退出（模块目录消失，已做过清理）。
func (e *Engine) Tick() bool {
	e.resetTickCache()
	e.inTick = true
	defer func() {
		e.inTick = false
		e.resetTickCache()
	}()
	e.checkConf()
	e.trimLog()
	if !nodes.IsFile(e.env.ModFile("module.prop")) {
		e.miss++
		if e.miss >= 3 {
			e.cleanup()
			e.l.Sync(false, "")
			e.log("module dir gone; restored; exit")
			return true
		}
	} else {
		e.miss = 0
	}
	e.readInputs()
	e.fuseStep()
	e.boostStep()
	e.layerStep()
	e.runtimeStep()
	e.gpuStep()
	e.chargeStep()
	e.writeState()
	e.stateMachine()
	return false
}

func (e *Engine) resetTickCache() {
	e.tickVoteChecked, e.tickVoteOK = false, false
	e.tickStatus, e.tickStatusSet = nil, false
	e.tickBoost, e.tickBoostSet = "", false
	e.l.ResetTickCache()
}

// checkConf：配置文件 mtime 变化就重载。v3 用完整 ModTime 比较（v2 只比秒，同一秒内两次保存会漏掉第二次）。
func (e *Engine) checkConf() {
	mt, found := e.confStat()
	if found == e.confFound && mt.Equal(e.confMT) {
		return
	}
	e.confMT, e.confFound = mt, found
	e.cfg = conf.Load(e.confPath)
	e.confSHA = shaOf(e.confPath)
	e.layerWantReset = true
	c := &e.cfg
	e.Logf("config reloaded: RT=%d CH=%d TJ=%d/%d", c.RuntimeEnable, c.ChargeEnable, c.TJLayer, c.TJTarget)
}

// readInputs 读电池温度、CP 温度（v3 未接电时跳过）与七个机身传感器，算体感温度。
func (e *Engine) readInputs() {
	e.t = nodes.ReadTempOpt(e.env.Sys(paths.BattTemp))
	usb, usbOK := nodes.ReadValue(e.env.Sys(paths.USBOnline))
	e.usb = usb
	wl, _ := nodes.ReadValue(e.env.Sys(paths.WLOnline))
	// 接电：有线或无线任一 online 为 1；usb 节点读不到时按接电处理，CP 保险丝不能因为读不到而失效
	online := !usbOK || strings.TrimSpace(usb) == "1" || strings.TrimSpace(wl) == "1"
	e.unplug = !online
	// 未接电时 cp_master 三个节点每读一次内核报一次错；CP 保险丝已因 tdie 跳闸时继续读，否则拔线后无法恢复
	e.cpRead = !(e.unplug && !(e.state == "TRIPPED" && e.tripSrc == "tdie"))
	e.cp = nil
	if e.cpRead {
		e.cp = nodes.ReadTempOpt(e.env.Sys(paths.CPTdie))
	}
	zs := []string{e.zPA1, e.zCT, e.zPA2, e.zQT, e.zWT, e.zBT, e.zCU}
	for i, z := range zs {
		e.sensors[i] = nodes.ReadTempOpt(z)
	}
	s := e.sensors
	r := e.bodyCalc(body.Sensors{PA1: s[0], CT: s[1], PA2: s[2], QT: s[3], WT: s[4], BT: s[5], CU: s[6]})
	e.body = r.Body
	e.dirs = [5]int64{r.F, r.B, r.L, r.R, r.T}
}

// fuseStep 是 ① 保险丝（最高优先级）。两个来源语义完全不同：
//
//	batt -> 恢复充电；FUSE_CPU_KEEP=0 时另撤 CPU/GPU 曲线
//	tdie -> 充电泵(CP)热了：只撤充电。tdie 由充电加热，与 CPU 温度无关；连带撤掉 CPU 曲线会把 CPU
//	        从"模块曲线"打回更严的工厂表（实测 1.3~1.7GHz），既无助保护 CP，也让"充电时跑高负载"不可能。
//
// 本块在 TRIPPED 期间也要继续评估——否则"先 tdie 触发、随后电池真热"这一路径会被漏掉，CPU 曲线将无人收回。
func (e *Engine) fuseStep() {
	c := &e.cfg
	if c.Enable != 1 {
		return
	}
	tripped, tsrc := "", ""
	if e.t != nil && *e.t >= c.FuseTemp {
		tripped, tsrc = "batt "+optStr(e.t)+">="+itoa(c.FuseTemp), "batt"
	}
	if tripped == "" && e.cp != nil && *e.cp >= c.TdieFuse {
		tripped, tsrc = "tdie "+optStr(e.cp)+">="+itoa(c.TdieFuse), "tdie"
	}
	switch {
	case tsrc == "batt" && c.FuseCPUKeep == 1:
		// 电池热但用户选择只交还充电：CPU/GPU 曲线保留（与 tdie 路径相同），避免被原厂表压到约 1GHz
		if e.tripSrc != "batt" {
			e.chargeOriginal(e.unplug)
			e.trip(tripped, "batt")
			e.log("fuse trip: " + tripped + "; charge only (cpu/gpu curve kept, FUSE_CPU_KEEP=1)")
		}
	case tsrc == "batt":
		// 电池真热：整机退让（含由 tdie 升级为 batt 的情形）
		if e.tripSrc != "batt" {
			// 只撤本模块持有的：CPU 曲线生效中才交还并清零冷却设备一次，交还未确认时只撤豁免；
			// 已交还、关闭或刚启动时冷却设备归原厂，最热的时候更不能把原厂限频清掉。GPU 同理
			if e.rtActive || e.rtRel {
				e.rtRelease("fuse")
			} else {
				e.rtDesc = "fuse"
			}
			e.clearRTHyst()
			if e.gpuActive && e.cdGPU != "" {
				nodes.Write(e.cdGPU+"/cur_state", "0")
			}
			e.gpuActive = false
			e.clearGPUHyst()
			if e.gpuDesc != "off" {
				e.gpuDesc, e.gpuLast = "off", "off"
			}
			e.chargeOriginal(e.unplug)
			e.trip(tripped, "batt")
			e.log("fuse trip: " + tripped + "; runtime curve off, charge restored")
		}
	case tsrc == "tdie" && e.state != "TRIPPED":
		// 充电泵热：只撤充电，CPU/GPU 曲线保留（由体感曲线自己管）
		e.chargeOriginal(e.unplug)
		e.trip(tripped, "tdie")
		e.log("fuse trip: " + tripped + "; charge only (cpu/gpu curve kept)")
	}
}

func (e *Engine) trip(reason, src string) {
	e.state, e.hold, e.tripReason, e.tripSrc = "TRIPPED", 0, reason, src
}

// boostStep 是 ①b boost 开关（独立项，不并入曲线；与保险丝无关——关闭 boost 本身更保守）。
func (e *Engine) boostStep() {
	c := &e.cfg
	bf := e.env.Sys(paths.Boost)
	switch {
	case c.Enable == 1 && c.BoostEnable == 0:
		e.boostEnforceOff(bf)
		e.boostActive = true
	case e.boostActive:
		e.boostWrite(bf, "1", true)
		e.boostActive = false
		e.log("boost: restored")
	case c.Enable == 1:
		// BOOST_ENABLE=1 的语义是「保持系统默认（boost 启用）」，但默认值可能被外部工具改掉且没有任何一方还原
		// （实测：某性能工具只在 powersave 档写 boost=0，无档位恢复它），所以必须主动校核。读到空值时不动作。
		raw, ok := nodes.ReadValue(bf)
		if !ok {
			return
		}
		e.tickBoost, e.tickBoostSet = raw, true
		bv := cleanBoost(raw)
		if bv != "" && bv != "1" {
			e.boostWrite(bf, "1", false)
			nowRaw, _ := nodes.ReadValue(bf)
			e.tickBoost, e.tickBoostSet = nowRaw, true
			if now := cleanBoost(nowRaw); now != "1" {
				// 写后读取核对：写不进（如被设为只读）时如实记录，同一读数只记一次
				if e.boostWarn != "fail:"+bv {
					e.log("boost: 改回 1 失败（读回 " + or(now, "?") + "，节点可能被设为只读）")
					e.boostWarn = "fail:" + bv
				}
			} else if e.boostWarn != bv {
				e.log("boost: corrected " + bv + " -> 1 (外部改动且无人还原)")
				e.boostWarn = bv
			}
		} else {
			e.boostWarn = ""
		}
	}
}

// boostEnforceOff 是 BOOST_ENABLE=0 时的一轮：读到不是 0 就关闭并读取核对。
func (e *Engine) boostEnforceOff(bf string) {
	// 节点不存在或读不到时不动作；写不进时每轮重试但只记一次日志
	raw, ok := nodes.ReadValue(bf)
	if !ok {
		return
	}
	e.tickBoost, e.tickBoostSet = raw, true
	bv := cleanBoost(raw)
	if bv != "" && bv != "0" {
		e.boostWrite(bf, "0", false)
		// 写后读取核对：节点被外部设为只读时如实记录，不把尝试当成功
		nowRaw, _ := nodes.ReadValue(bf)
		e.tickBoost, e.tickBoostSet = nowRaw, true
		if now := cleanBoost(nowRaw); now != "0" {
			if e.boostWarn != "disable-failed" {
				e.log("boost: 关闭失败（读回 " + or(now, "?") + "，节点可能被设为只读）")
			}
			e.boostWarn = "disable-failed"
		} else {
			if e.boostWarn != "disable" {
				e.log("boost: disabled (Prime 上限降至 4396800)")
			}
			e.boostWarn = "disable"
		}
	} else if bv == "0" {
		e.boostWarn = ""
	}
}

func cleanBoost(v string) string {
	if !strings.ContainsAny(v, " \r\n") {
		return v
	}
	return strings.NewReplacer(" ", "", "\r", "", "\n", "").Replace(v)
}

// boostWrite 写入 boost 节点（0 关闭 Prime 核最高两档 4608000/4512000；1 恢复）。
func (e *Engine) boostWrite(bf, val string, checkExists bool) {
	if checkExists && !nodes.Exists(bf) {
		return
	}
	nodes.Write(bf, val)
	e.tickBoostSet = false
}

// layerStep 是 ①c 配置层与芯片温度阈值。文件校验较重：只在期望变化、配置重载或每 300 秒复核；阈值与保险每轮评估。
// v3 先 tj_step 再 layer_tick：保险丝触发当轮先把芯片阈值回 95000，再做可能阻塞约 10 秒的服务重启
// （docs/daemon-v3.md 第 1 项）。
func (e *Engine) layerStep() {
	c := &e.cfg
	want := c.Enable == 1 && c.TJLayer == 1
	if want && (nodes.Exists(e.env.ModFile("disable")) || nodes.Exists(e.env.ModFile("remove"))) {
		want = false
	}
	set := ""
	if want {
		// 保险丝期间换回保留原厂段的载荷：电池保险丝整机退让（FUSE_CPU_KEEP=0）时模块撤销 GPU 曲线，不能让 GPU 无人限制；
		// 任一保险丝触发时充电已交还系统，原厂按机身温度压充电的段也要在场
		lg := c.GPUStockOff == 1 && !e.batteryFuseOff()
		lc := c.CHGStockOff == 1 && e.state != "TRIPPED" && e.chargeHeldBack() == ""
		set = "nogpu-nochg"
		switch {
		case !lg && !lc:
			set = "base"
		case lg && !lc:
			set = "nogpu"
		case !lg && lc:
			set = "nochg"
		}
	}
	in := layer.TJInputs{Enable: c.Enable == 1, Tripped: e.state == "TRIPPED", TripSrc: e.tripSrc}
	e.tjStep(in)
	if e.layerWantReset {
		e.layerWantReset = false
		e.l.ResetWant() // 配置重载时清空 LAYER_WANT：下一次 layer_tick 立即同步
	}
	e.layerTick(want, set)
}

// stateMachine 是 ⑤ 状态机。
func (e *Engine) stateMachine() {
	c := &e.cfg
	switch e.state {
	case "IDLE":
		if c.Enable == 1 {
			e.state, e.tripReason = "ARMED", ""
			e.log("armed")
		}
	case "ARMED":
		if c.Enable != 1 {
			if e.rtActive {
				e.rtRelease("off")
			}
			e.state = "IDLE"
			if e.boostActive {
				e.boostWrite(e.env.Sys(paths.Boost), "1", true)
				e.boostActive = false
			}
			e.log("disabled")
			// 充电动作统一由上方曲线分支每轮校核；不得绕过模式重写 WTR。
		}
	case "TRIPPED":
		// 只等【触发它】的那个条件回落：batt 触发等电池凉（REARM_TEMP），tdie 触发等充电泵凉（TDIE_REARM）。
		// tdie 触发不看电池：充电时电池常驻 44~46°C，等电池回落会让 tdie 回落后仍无法 re-arm。
		// 同时要求低于对应上限：上限设得不高于恢复温度时，不能"恢复→立即再触发"反复跳闸
		cool := false
		if c.RearmEnable == 1 {
			cpOK := e.cp != nil && *e.cp <= c.TdieRearm && *e.cp < c.TdieFuse
			if e.tripSrc == "tdie" {
				cool = cpOK
			} else if e.t != nil && *e.t <= c.RearmTemp && *e.t < c.FuseTemp {
				cool = e.cp == nil || cpOK
			}
		}
		if cool {
			e.hold += 2
			if int64(e.hold) >= c.RearmHold {
				e.state, e.hold, e.tripReason = "ARMED", 0, "re-armed"
				e.Logf("re-arm: src=%s batt=%s tdie=%s held %ds", or(e.tripSrc, "batt"), optStr(e.t), optStr(e.cp), c.RearmHold)
				e.tripSrc = ""
			}
		} else {
			e.hold = 0
		}
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
