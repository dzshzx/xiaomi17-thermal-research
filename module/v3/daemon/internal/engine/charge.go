package engine

import (
	"os"
	"strconv"
	"strings"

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

// writeUnlessEq 是 v3 未接电去重：dedup 为真且读回已等于目标值时不写；读不到时照写。
func writeUnlessEq(path, v string, dedup bool) error {
	if dedup {
		if cur, ok := nodes.ReadValue(path); ok && cur == v {
			return nil
		}
	}
	return nodes.Write(path, v)
}

// chargeBypass 放行：撤销全部热控投票并清 force。v3 未接电时读回不同才写（docs/daemon-v3.md 第 2 项）。
func (e *Engine) chargeBypass() bool {
	dedup := e.unplug
	if fa := e.voteFile("force_active"); fa != "" && nodes.Exists(fa) {
		if writeUnlessEq(fa, "0", dedup) != nil {
			return false
		}
	}
	return writeUnlessEq(e.env.Sys(paths.WTR), "1", dedup) == nil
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
	if nodes.Write(e.env.Sys(paths.WTR), "0") != nil || nodes.Write(fv, s) != nil || nodes.Write(fa, "1") != nil {
		return false
	}
	if v, _ := nodes.ReadValue(fa); v != "1" {
		return false
	}
	if v, _ := nodes.ReadValue(fv); v != s {
		return false
	}
	e.voteWarned = false
	return true
}

// chargeOriginal 回原厂；两项均尝试，不能因前一项失败漏掉另一项。
// dedup 为真时（v3 未接电）读回已是 0 的项不再写；退出清理一律照写。
func (e *Engine) chargeOriginal(dedup bool) bool {
	ok := true
	if fa := e.voteFile("force_active"); fa != "" && nodes.Exists(fa) {
		if writeUnlessEq(fa, "0", dedup) != nil {
			ok = false
		}
	}
	if writeUnlessEq(e.env.Sys(paths.WTR), "0", dedup) != nil {
		ok = false
	}
	return ok
}

// adapterVote 等价于 adapter_vote_v：充电器（adapter）投票启用（en=1）时返回其上限 mA，可能为 0；
// 未启用、找不到或格式不对时返回 false，此时不钳位。取 status 中第一行以 "curr_max: adapter:" 开头者；
// en=、v= 各取该行最后一次出现后紧跟的数字。
func (e *Engine) adapterVote() (int64, bool) {
	line := ""
	for _, ln := range e.statusLines() {
		if strings.HasPrefix(ln, "curr_max: adapter:") {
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

// voteEffective 等价于 vote_effective：status 里第一条含 effective= 的行，取最后一个 effective= 之后的内容。
func (e *Engine) voteEffective() string {
	for _, ln := range e.statusLines() {
		if i := strings.LastIndex(ln, "effective="); i >= 0 {
			return ln[i+len("effective="):]
		}
	}
	return ""
}

// statusLines 按 shell 的 read 循环拆行（最后一行没有换行也算）。
func (e *Engine) statusLines() []string {
	p := e.voteFile("status")
	if p == "" {
		return nil
	}
	b, err := os.ReadFile(p)
	if err != nil || len(b) == 0 {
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

// chargeStep 是主循环 ③ 充电侧曲线。台账可能晚挂载或失效；未就绪不允许保持强制限流/放行状态。
func (e *Engine) chargeStep() {
	c := &e.cfg
	if e.vote == "" || !nodes.Readable(e.voteFile("status")) || !nodes.Exists(e.voteFile("force_active")) {
		e.findVote()
	}
	next, keep := "original", false
	if c.Enable == 1 && c.ChargeEnable == 1 && e.state == "ARMED" && e.t != nil {
		t := *e.t
		// 回差：目标档比当前档更松（温度回落）时，按 T+CHARGE_HYST 再判一次，取两者中更紧的
		b, _ := curve.Band(t, c.ChargeCurve)
		if c.ChargeCurve == e.chBandCurve && e.chBandSet && b < e.chBand {
			b2, _ := curve.Band(t+c.ChargeHyst, c.ChargeCurve)
			if b2 >= e.chBand {
				b2 = e.chBand
			}
			if b2 > b {
				b = b2
			}
		}
		e.chBand, e.chBandSet, e.chBandCurve = b, true, c.ChargeCurve
		if b > 0 {
			cval, _ := curve.BandValue(b, c.ChargeCurve)
			// 零值档是曲线本身要求交还原厂：保留档位记录，降温时照样按回差放宽
			if cval == 0 {
				keep = true
			} else {
				lim := cval
				if c.ChargeClamp == 1 {
					if av, ok := e.adapterVote(); ok && lim > av {
						lim = av
					}
				}
				if lim == 0 {
					// 充电器明确要求 0：不强制（force_val=0 语义未标定），交给系统；档位记录保留以便按回差恢复
					keep = true
					if e.chMode != "original" {
						e.log("charge: adapter vote 0; handing back to stock")
					}
				} else if e.chargeLimit(lim) {
					next = "limit:" + strconv.FormatInt(lim, 10)
				} else {
					e.log("charge: limit failed; restoring original")
				}
			}
		} else if e.vote != "" && nodes.Readable(e.voteFile("status")) {
			if e.chargeBypass() {
				next = "bypass"
			}
		}
	}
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
}

func optStr(p *int64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatInt(*p, 10)
}
