package engine

import (
	"bytes"
	"os"
	"strconv"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/conf"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/curve"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/nodes"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// voteFile 返回台账下的文件；台账未发现时为空（shell 会拼成 /force_active 之类的根目录路径，真机上不存在，等价于缺失）。
func (e *Engine) voteFile(name string) string {
	if e.vote == "" {
		return ""
	}
	return e.vote + "/" + name
}

// findVote 等价于 find_vote_v：台账可能晚挂载或失效，结果直接放进 vote（找不到为空）。
func (e *Engine) findVote() { e.vote = nodes.FindVote(e.env) }

// refreshVote：台账未发现或已失效时重新发现（chargeStep 与 v3 的 layerStep 共用）。
// 同轮 Tick 内只探测一次；返回 status 可读且 force_active 存在。
func (e *Engine) refreshVote() bool {
	if e.inTick && e.tickVoteChecked {
		return e.tickVoteOK
	}
	ok := e.vote != "" && nodes.Readable(e.voteFile("status")) && nodes.Exists(e.voteFile("force_active"))
	if !ok {
		if e.vote != "" && nodes.Exists(e.voteFile("force_active")) {
			e.pendingForce = e.voteFile("force_active")
		}
		e.vote = ""
		if e.releasePendingForce() {
			e.findVote()
		}
		ok = e.vote != "" && nodes.Readable(e.voteFile("status")) && nodes.Exists(e.voteFile("force_active"))
	}
	if e.inTick {
		e.tickVoteChecked, e.tickVoteOK = true, ok
	}
	return ok
}

// chargeHeldBack 是 v3 的载荷选择条件（docs/daemon-v3.md 第 4 项）：模块能接管充电时返回空，
// 否则返回原因，配置层保留原厂按机身温度压充电的段（不选 nochg）。去掉原厂段的前提是模块自己在限流；
// 实测开机后台账晚约 3 分钟出现，期间若去掉原厂段，充电只剩 JEITA 与电池保险丝（2026-10-30 电池到 48.1°C）。
// 只在配置层启用且 CHG_STOCK_OFF=1、未跳闸时调用；原因变化时记一次日志。
func (e *Engine) chargeHeldBack() string {
	voteOK := e.refreshVote()
	why := ""
	switch {
	case e.cfg.ChargeEnable != 1:
		why = "充电温控关闭"
	case e.t == nil:
		why = "电池温度读不到"
	case !voteOK || !nodes.Exists(e.voteFile("force_val")):
		why = "充电台账不可用"
	}
	if why != e.chgHeld {
		if why != "" {
			e.log("layer: 保留原厂充电段（" + why + "）")
		} else {
			e.log("layer: 模块可以接管充电，按 CHG_STOCK_OFF 移除原厂充电段")
		}
	}
	e.chgHeld = why
	return why
}

// writeUnlessEq 是 v3 未接电去重：dedup 为真且读出已等于目标值时不写（wrote=false）；读不到时照写。
func writeUnlessEq(path, v string, dedup bool) (bool, error) {
	if dedup {
		if cur, ok := nodes.ReadValue(path); ok && cur == v {
			return false, nil
		}
	}
	return true, nodes.Write(path, v)
}

// chargeBypass 放行：撤销全部热控投票并清 force。v3 未接电时读出不同才写（docs/daemon-v3.md 第 2 项）。
func (e *Engine) chargeBypass() bool {
	dedup := e.unplug
	if fa := e.voteFile("force_active"); fa != "" && nodes.Exists(fa) {
		wrote, err := writeUnlessEq(fa, "0", dedup)
		if wrote {
			e.tickStatusSet = false
		}
		if err != nil {
			return false
		}
	}
	_, err := writeUnlessEq(e.env.Sys(paths.WTR), "1", dedup)
	return err == nil
}

// chargeLimit 写目标 mA；任何写失败都交还原厂，由调用方记录失败模式。
func (e *Engine) chargeLimit(lim int64) bool {
	fv, fa := e.voteFile("force_val"), e.voteFile("force_active")
	if e.vote == "" || !nodes.Exists(fv) || !nodes.Exists(fa) {
		if !e.voteWarned {
			e.log("charge: votable 不可用，恢复原厂")
			e.voteWarned = true
		}
		return false
	}
	s := strconv.FormatInt(lim, 10)
	// v3 未接电时三项也是读出不同才写：未接电写 WTR 内核每次报 charger is not online（docs/daemon-v3.md 第 6 项）；
	// 写后读取核对照旧（已由 dedup 读出相等跳过写入时不再重读），接电时照常每轮写
	dedup := e.unplug
	if _, err := writeUnlessEq(e.env.Sys(paths.WTR), "0", dedup); err != nil {
		return false
	}
	wroteFV, errFV := writeUnlessEq(fv, s, dedup)
	if wroteFV {
		e.tickStatusSet = false
	}
	if errFV != nil {
		return false
	}
	wroteFA, errFA := writeUnlessEq(fa, "1", dedup)
	if wroteFA {
		e.tickStatusSet = false
	}
	if errFA != nil {
		return false
	}
	if wroteFA {
		if v, _ := nodes.ReadValue(fa); v != "1" {
			return false
		}
	}
	if wroteFV {
		if v, _ := nodes.ReadValue(fv); v != s {
			return false
		}
	}
	e.voteWarned = false
	return true
}

// 先撤回失效台账上的强制投票，未确认时不接管另一份台账。
func (e *Engine) releasePendingForce() bool {
	if e.pendingForce == "" {
		return true
	}
	if v, ok := nodes.ReadValue(e.pendingForce); (!ok || v != "0") &&
		(!nodes.Exists(e.pendingForce) || !nodes.WriteCheck(e.pendingForce, "0")) {
		return false
	}
	e.pendingForce = ""
	e.tickStatusSet = false
	return true
}

// chargeOriginal 回原厂；两项均尝试，不能因前一项失败漏掉另一项。
// dedup 为真时（v3 未接电）读出已是 0 的项不再写；退出清理一律照写。
func (e *Engine) chargeOriginal(dedup bool) bool {
	ok := e.releasePendingForce()
	if fa := e.voteFile("force_active"); fa != "" && nodes.Exists(fa) {
		wrote, err := writeUnlessEq(fa, "0", dedup)
		if wrote {
			e.tickStatusSet = false
		}
		if err != nil {
			ok = false
		}
	}
	if _, err := writeUnlessEq(e.env.Sys(paths.WTR), "0", dedup); err != nil {
		ok = false
	}
	return ok
}

// voteOfFrom 在台账 status 行中查找名为 name 的投票："curr_max: <name>:" 开头的第一行，en=1 时返回其上限 mA（可能为 0）；
// 未启用、找不到或格式不对时返回 false，此时不钳位。en=、v= 各取该行最后一次出现后紧跟的数字。
func voteOfFrom(lines []string, name string) (int64, bool) {
	prefix := "curr_max: " + name + ":"
	line := ""
	for _, ln := range lines {
		if strings.HasPrefix(ln, prefix) {
			line = ln
			break
		}
	}
	if lastDigits(line, "en=") != "1" {
		return 0, false
	}
	v := lastDigits(line, "v=")
	if v == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// protectVotes 是首档以下才钳位的系统保护投票。force_active=1 会让台账忽略全部投票（docs/charging-voter.md）；
// 充电曲线在首档温度以下也按首档封顶，这一段由电池温度保护（JEITA，低温限流）与过流保护决定上限，所以模块尊重它们。
// 首档及以上维持既有决定：曲线值高于这些投票时以曲线为准（docs/module.md，issue #1 C1）。
var protectVotes = []string{"jeita", "sw_ocp"}

// clampLimit 把曲线值钳到充电器投票（CHARGE_CLAMP=1）；电池温度低于首档时再钳到系统保护投票。
// 返回结果与最终起作用的投票名（曲线自身为空）。
func (e *Engine) clampLimit(lim int64, belowFirst bool) (int64, string) {
	by := ""
	if e.cfg.ChargeClamp != 1 && !belowFirst {
		return lim, by
	}
	lines := e.statusLines()
	if e.cfg.ChargeClamp == 1 {
		if av, ok := voteOfFrom(lines, "adapter"); ok && lim > av {
			lim, by = av, "adapter"
		}
	}
	if belowFirst {
		for _, n := range protectVotes {
			if v, ok := voteOfFrom(lines, n); ok && lim > v {
				lim, by = v, n
			}
		}
	}
	return lim, by
}

// voteEffective 等价于 vote_effective：status 里第一条含 effective= 的行，取最后一个 effective= 之后的内容。
func (e *Engine) voteEffective() string {
	b := bytes.TrimSuffix(e.statusBytes(), []byte{'\n'})
	const key = "effective="
	for len(b) > 0 {
		var ln []byte
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			ln, b = b[:i], b[i+1:]
		} else {
			ln, b = b, nil
		}
		if i := bytes.LastIndex(ln, []byte(key)); i >= 0 {
			return string(ln[i+len(key):])
		}
	}
	return ""
}

// statusBytes 读取并缓存本轮台账 status 原始字节（写入 force_active/force_val 时清空缓存）。
func (e *Engine) statusBytes() []byte {
	p := e.voteFile("status")
	if p == "" {
		return nil
	}
	if e.inTick && e.tickStatusSet {
		return e.tickStatus
	}
	b, err := os.ReadFile(p)
	if err != nil || len(b) == 0 {
		if e.inTick {
			e.tickStatus, e.tickStatusSet = nil, true
		}
		return nil
	}
	if e.inTick {
		e.tickStatus, e.tickStatusSet = b, true
	}
	return b
}

// statusLines 按 shell 的 read 循环拆行（最后一行没有换行也算）。
func (e *Engine) statusLines() []string {
	b := e.statusBytes()
	if len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// lastDigits 取 key 最后一次出现之后紧跟的数字串（${x##*key} 再 ${x%%[!0-9]*}）；没有 key 为空。
func lastDigits(s, key string) string {
	i := strings.LastIndex(s, key)
	if i < 0 {
		return ""
	}
	r := s[i+len(key):]
	j := 0
	for j < len(r) && r[j] >= '0' && r[j] <= '9' {
		j++
	}
	return r[:j]
}

// chargeBand 选本轮的充电档并记下（档序号 1 起，曲线为空时为 0）。
func (e *Engine) chargeBand(c *conf.Config, t int64, ths []int64) int {
	// 选档：温度 <= 某档温度即用该档（每档温度是上界），高于末档仍用末档。
	// 回差：目标档比当前档更松（温度回落）时，按 T+CHARGE_HYST 再判一次，取两者中更紧的
	idx := curve.UpperIndex(t, ths)
	b := idx + 1
	if b > 0 && c.ChargeCurve == e.chBandCurve && e.chBandSet && b < e.chBand {
		b2 := curve.UpperIndex(t+c.ChargeHyst, ths) + 1
		if b2 >= e.chBand {
			b2 = e.chBand
		}
		if b2 > b {
			b = b2
		}
	}
	e.chBand, e.chBandSet, e.chBandCurve = b, true, c.ChargeCurve
	return b
}

// chargeDecide 重新发现台账并按曲线决定本轮去向：next 为 original | limit:<mA> | bypass；
// keep 为交还原厂时是否保留档位记录，failed 为限流写入是否失败。
func (e *Engine) chargeDecide() (string, bool, bool) {
	c := &e.cfg
	voteOK := e.refreshVote()
	next, keep, failed := "original", false, false
	if c.Enable == 1 && c.ChargeEnable == 1 && e.state == "ARMED" && e.t != nil {
		t := *e.t
		es, ths := e.chCurve.Get(c.ChargeCurve, curve.Sorted)
		b := e.chargeBand(c, t, ths)
		if b > 0 {
			cval := es[b-1].V
			// 零值档是曲线本身要求交还原厂：保留档位记录，降温时照样按回差放宽
			if cval == 0 {
				keep = true
			} else {
				lim, by := e.clampLimit(cval, t < es[0].Th)
				if lim == 0 {
					// 充电器或系统保护明确要求 0：不强制（force_val=0 语义未标定），交给系统；档位记录保留以便按回差恢复
					keep = true
					if e.chMode != "original" {
						e.log("charge: " + by + " vote 0; handing back to stock")
					}
				} else if e.chargeLimit(lim) {
					next = "limit:" + strconv.FormatInt(lim, 10)
				} else {
					// 连续失败只记第一次（台账晚挂载时 v2 每 2 秒一条）
					failed = true
					if !e.limitWarned {
						e.log("charge: limit failed; restoring original")
					}
				}
			}
		} else if voteOK || (e.vote != "" && nodes.Readable(e.voteFile("status"))) {
			if e.chargeBypass() {
				next = "bypass"
			}
		}
	}
	return next, keep, failed
}

// chargeStep 是主循环 ③ 充电侧曲线。台账可能晚挂载或失效；未就绪不允许保持强制限流/放行状态。
func (e *Engine) chargeStep() {
	next, keep, failed := e.chargeDecide()
	if next == "original" {
		if !keep {
			e.chBandSet = false
		}
		if !e.chargeOriginal(e.unplug) {
			next = "error"
			e.log("charge: restore failed")
		}
	}
	if e.chMode != next {
		e.Logf("charge: %s (batt=%s)", next, optStr(e.t))
	}
	e.chMode = next
	e.limitWarned = failed
}

func optStr(p *int64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatInt(*p, 10)
}
