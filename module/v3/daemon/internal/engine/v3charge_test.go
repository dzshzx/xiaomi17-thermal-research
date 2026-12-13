package engine

// docs/daemon-v3.md「真机验收后追加的五处变化」第 4–7 项：载荷选择看模块能否接管充电、
// 限流失败日志去重、未接电时限流路径读出不同才写、boost 写后读取核对。

import (
	"os"
	"testing"
	"time"
)

func (f *fx) dropVote() { os.RemoveAll(f.p("/dev/ksm_wnuw")) }
func (f *fx) mountVote() {
	f.w(f.vote+"/status", "curr_max: effective=DEBUG_FORCE_CLIENT v=5000")
	f.w(f.vote+"/force_active", "0")
	f.w(f.vote+"/force_val", "0")
}

const heldVote = "layer: 保留原厂充电段（充电台账不可用）"

// 第 4 项：台账不可用、充电温控关闭、电池温度读不到时不选 nochg 载荷；台账晚挂载后切回 nochg。
func TestChargeSegmentsNeedOwnership(t *testing.T) {
	f := newFx(t, "")
	f.dropVote()
	e := f.start()
	e.Tick()
	eq(t, "no vote", f.lastSet, "nogpu")
	e.Tick()
	eq(t, "no vote 2", f.lastSet, "nogpu")
	if n := countLines(f.log(), heldVote); n != 1 {
		t.Errorf("hold logged %d times, want 1:\n%s", n, f.log())
	}
	// 台账晚挂载：同一轮 layerStep 就发现，直接选 nochg
	f.mountVote()
	e.Tick()
	eq(t, "vote mounted", f.lastSet, "nogpu-nochg")
	contains(t, f.log(), "layer: 模块可以接管充电，按 CHG_STOCK_OFF 移除原厂充电段")
	// 充电温控关闭
	e.cfg.ChargeEnable = 0
	e.Tick()
	eq(t, "charge off", f.lastSet, "nogpu")
	contains(t, f.log(), "layer: 保留原厂充电段（充电温控关闭）")
	// 电池温度读不到
	e.cfg.ChargeEnable = 1
	os.Remove(f.p(pBatt))
	e.Tick()
	eq(t, "no batt", f.lastSet, "nogpu")
	contains(t, f.log(), "layer: 保留原厂充电段（电池温度读不到）")
	f.w(pBatt, "350")
	e.Tick()
	eq(t, "batt back", f.lastSet, "nogpu-nochg")

	// CHG_STOCK_OFF=0 或配置层关闭时本来就不删充电段：不记保留日志
	for _, k := range []string{"CHG_STOCK_OFF", "TJ_LAYER"} {
		g := newFx(t, "")
		g.dropVote()
		ge := g.start()
		g.setConf(ge, map[string]int64{k: 0})
		ge.Tick()
		ge.Tick()
		if countLines(g.log(), "保留原厂充电段") != 0 {
			t.Errorf("%s=0 must not log hold:\n%s", k, g.log())
		}
	}

}

// 第 5 项：限流失败连续只记一次；成功后再失败重新记一次。
func TestLimitFailedLoggedOnce(t *testing.T) {
	const msg = "charge: limit failed; restoring original"
	f := newFx(t, "")
	f.w(pBatt, "420") // 默认曲线 400:8000
	f.dropVote()
	e := f.start()
	for i := 0; i < 5; i++ { // 第 1 轮 IDLE -> ARMED，后 4 轮限流失败
		e.Tick()
	}
	if n := countLines(f.log(), msg); n != 1 {
		t.Errorf("v3 limit failed logged %d times, want 1", n)
	}
	eq(t, "mode while failing", e.chMode, "original")
	f.mountVote()
	e.Tick()
	eq(t, "limit after mount", e.chMode, "limit:8000")
	f.dropVote()
	e.Tick()
	e.Tick()
	if n := countLines(f.log(), msg); n != 2 {
		t.Errorf("new failure streak should log once more, got %d", n)
	}

}

// 第 6 项：未接电时限流路径读出相同不写（用 mtime 判断，root 下也有效）；接电照写。
func TestUnpluggedLimitDedup(t *testing.T) {
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	run := func(usb string) (*fx, *Engine) {
		f := newFx(t, "")
		f.w(pBatt, "420")
		f.w(pUSB, usb)
		e := f.start()
		e.Tick()
		e.Tick()
		eq(t, "limit usb="+usb, e.chMode, "limit:8000")
		return f, e
	}
	nodesOf := func(f *fx) []string { return []string{pWTR, f.vote + "/force_val", f.vote + "/force_active"} }
	age := func(f *fx) {
		for _, n := range nodesOf(f) {
			os.Chtimes(f.p(n), old, old)
		}
	}
	written := func(f *fx) (n int) {
		for _, p := range nodesOf(f) {
			if st, err := os.Stat(f.p(p)); err == nil && !st.ModTime().Equal(old) {
				n++
			}
		}
		return
	}
	// 未接电：三项读出已是目标值，不写
	f, e := run("0")
	age(f)
	e.Tick()
	eq(t, "unplugged mode", e.chMode, "limit:8000")
	if n := written(f); n != 0 {
		t.Errorf("unplugged limit rewrote %d nodes", n)
	}
	// 外部改掉 force_active：只补写这一项
	f.w(f.vote+"/force_active", "0")
	age(f)
	e.Tick()
	eq(t, "rewritten", f.r(f.vote+"/force_active"), "1")
	if n := written(f); n != 1 {
		t.Errorf("only force_active should be rewritten, got %d", n)
	}
	// 接电：每轮照写
	f.w(pUSB, "1")
	age(f)
	e.Tick()
	if n := written(f); n != 3 {
		t.Errorf("plugged limit should write 3 nodes, got %d", n)
	}
}

// 第 7 项：boost 写后读取核对。写不进（只读）时不再记 corrected，记一次失败；恢复可写后记 corrected。
func TestBoostReadback(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root 下只读权限不生效")
	}
	f := newFx(t, "")
	f.w(pBoost, "0")
	os.Chmod(f.p(pBoost), 0o444)
	e := f.start()
	e.Tick()
	e.Tick()
	if n := countLines(f.log(), "boost: 改回 1 失败（读回 0，节点可能被设为只读）"); n != 1 {
		t.Errorf("restore failure logged %d times, want 1:\n%s", n, f.log())
	}
	if countLines(f.log(), "boost: corrected") != 0 {
		t.Errorf("must not claim corrected:\n%s", f.log())
	}
	os.Chmod(f.p(pBoost), 0o644)
	e.Tick()
	eq(t, "writable again", f.r(pBoost), "1")
	contains(t, f.log(), "boost: corrected 0 -> 1 (外部改动且无人还原)")

	// 关闭路径
	g := newFx(t, "BOOST_ENABLE=0\n")
	os.Chmod(g.p(pBoost), 0o444)
	ge := g.start()
	ge.Tick()
	ge.Tick()
	if n := countLines(g.log(), "boost: 关闭失败（读回 1，节点可能被设为只读）"); n != 1 {
		t.Errorf("disable failure logged %d times, want 1:\n%s", n, g.log())
	}
	if countLines(g.log(), "boost: disabled") != 0 {
		t.Errorf("must not claim disabled:\n%s", g.log())
	}
}

// boost 关闭路径的日志去重：外部反复改回 1、每轮都关得掉时 disabled 只记一次；
// 写不进时当轮就记失败、之后不重复；读出 0 清掉记录，再次写不进时重新记一次。
func TestBoostDisableLogOnce(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root 下只读权限不生效")
	}
	f, e := seg(t)
	e.cfg.BoostEnable = 0
	e.boostStep()
	f.w(pBoost, "1")
	e.boostStep()
	eq(t, "re-disabled", f.r(pBoost), "0")
	if n := countLines(f.log(), "boost: disabled"); n != 1 {
		t.Errorf("disabled logged %d times, want 1:\n%s", n, f.log())
	}
	const failed = "boost: 关闭失败（读回 1，节点可能被设为只读）"
	f.w(pBoost, "1")
	os.Chmod(f.p(pBoost), 0o444)
	e.boostStep()
	if n := countLines(f.log(), failed); n != 1 {
		t.Errorf("first failure logged %d times, want 1:\n%s", n, f.log())
	}
	e.boostStep()
	e.boostStep()
	if n := countLines(f.log(), failed); n != 1 {
		t.Errorf("repeated failure logged %d times, want 1:\n%s", n, f.log())
	}
	os.Chmod(f.p(pBoost), 0o644)
	f.w(pBoost, "0")
	e.boostStep()
	f.w(pBoost, "1")
	os.Chmod(f.p(pBoost), 0o444)
	e.boostStep()
	if n := countLines(f.log(), failed); n != 2 {
		t.Errorf("failure after reset logged %d times, want 2:\n%s", n, f.log())
	}
}

func TestLostVoteStatus(t *testing.T) {
	f, e := seg(t)
	e.state, e.t = "ARMED", i64(400)
	e.chargeStep()
	fa := f.vote + "/force_active"
	eq(t, "开始限流", f.r(fa), "1")
	if err := os.Remove(f.p(f.vote + "/status")); err != nil {
		t.Fatal(err)
	}
	f.breakNode(fa)
	e.chargeStep()
	eq(t, "撤销失败", e.chMode, "error")
	if err := os.Remove(f.p(fa)); err != nil {
		t.Fatal(err)
	}
	f.w(fa, "1")
	e.chargeStep()
	eq(t, "台账仍不可读时补做撤销", f.r(fa), "0")
	eq(t, "恢复成功", e.chMode, "original")
}

func TestLostStatusAlreadyReleased(t *testing.T) {
	f, e := seg(t)
	fa := f.p(f.vote + "/force_active")
	old := time.Unix(1000, 0)
	if err := os.Chtimes(fa, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f.p(f.vote + "/status")); err != nil {
		t.Fatal(err)
	}
	if e.refreshVote() || e.pendingForce != "" {
		t.Fatal("已撤销的投票仍被标为待恢复")
	}
	if st, err := os.Stat(fa); err != nil || !st.ModTime().Equal(old) {
		t.Fatal("不应重写已为零的节点")
	}
	f.w(f.vote+"/status", "curr_max: effective=stock")
	if !e.refreshVote() {
		t.Fatal("台账恢复后未重新发现")
	}
}
