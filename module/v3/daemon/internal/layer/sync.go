package layer

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/nodes"
)

// 配置层（mi_thermald 覆盖目录）。
// 四套载荷均由原厂 /odm/etc 解码后裁剪、其余字节不变，各带 manifest.txt（文件名 原厂SHA-256 载荷SHA-256）：
//
//	thermal/              只删 device=dynamic_ttj 段
//	thermal-nogpu/        另删专用 GPU monitor 段（device=gpu）；BCL 等混合保护段保留
//	thermal-nochg/        另删原厂按机身温度压充电的段；无线充电段保留
//	thermal-nogpu-nochg/  同时删 GPU 段与充电段
//
// 只在原厂文件逐一匹配、目标目录为空或只含本模块文件时写入；从不覆盖或删除他人文件。
// 应用时把各套清单合并存到数据目录，模块目录消失或卸载时仍能按哈希撤下自己的文件。
// 数据目录清单同时保留目标目录中仍存在的旧载荷条目：载荷升级（输出哈希变化）后旧文件仍认作本模块所有，
// 被新载荷覆盖或撤下后才从清单中去掉。
//
// 撤下后的恢复确认：dynamic_tj 读出 95000、mi_thermald 重启确认。任一未确认就保留待恢复，
// 调用方报 error:restore 并 30 秒重试，不能报 off/skip（文件已删、所有权已清，之后不会再有人补做）。
// 阈值回写每次重试都做；服务重启每次最多阻塞主循环约 10 秒，连续失败按重试机会退避：
// 第 n 次失败后跳过 0/1/3/7/9 次机会（间隔约 30/60/120/240/300 秒封顶），避免反复阻塞或反复重启服务。
// 接管后服务重启未确认同样记为待重启（ReloadPending），按同一退避补做；此时文件已放好、服务尚未重载。
// 待恢复标记写入 layer.pending：守护被重启（ctl restart、原地部署、崩溃）后新实例重新读取补做。
// 服务重启最长阻塞约 10 秒，期间收到 TERM 会在当前动作后退出：删除或放入服务要加载的文件之前，
// 先把"需要重启"记为待办并写入文件（tdHold），退出清理再写入一次，新实例才能补重启。
type layerState struct {
	rsDTJ  bool     // LAYER_RS_DTJ：撤下后 dynamic_tj 95000 未确认
	rsN    int      // LAYER_RS_N：服务重启连续失败次数
	rsWait int      // LAYER_RS_WAIT：还要跳过的重试机会
	fresh  []string // LAYER_FRESH：本轮新放（目标原本不存在）、服务还没加载过的文件：撤下它们不需要重启服务
	want   string   // LAYER_WANT："<0|1>:<载荷>"，空表示还没同步过
	age    int      // LAYER_AGE：距上次同步的秒数（按轮次每次加 2）
}

// holdState 是 tdHold 记下的预记之前的待重启状态（shell 的 _hold）。
type holdState struct {
	td      bool
	n, wait int
	set     bool
}

const tjFactoryS = "95000"

func (l *Layer) logf(format string, args ...any) {
	if l.Log != nil {
		l.Log.Logf(format, args...)
	}
}

// thermaldRestart 等价于 thermald_restart：setprop ctl.restart 后最多等 20 个半秒，
// mi_thermald 的 PID 列表非空且与重启前不同才算确认。
func (l *Layer) thermaldRestart() bool {
	l.tj.tickDynTJSet, l.tj.tickGTripSet = false, false
	l.tj.tripStable, l.tj.tripForce = 0, true
	old := l.Sys.ThermaldPIDs()
	_ = l.Sys.Setprop("ctl.restart", "mi_thermald")
	for w := 0; w < 20; w++ {
		l.Sys.SleepHalfSecond()
		nw := l.Sys.ThermaldPIDs()
		if len(nw) > 0 && !slices.Equal(nw, old) {
			return true
		}
	}
	return false
}

// rsTDNew 等价于 layer_rs_td_new：删掉了服务已加载的文件，需要重启。已在待重启时沿用现有退避，不清零计数。
func (l *Layer) rsTDNew() {
	if l.ReloadPending {
		return
	}
	l.ReloadPending = true
	l.lay.rsN, l.lay.rsWait = 0, 0
}

// tdTry 等价于 layer_td_try：有待重启时按退避尝试一次；没有待办或重启确认返回 true。
func (l *Layer) tdTry() bool {
	if !l.ReloadPending {
		return true
	}
	if l.lay.rsWait > 0 {
		l.lay.rsWait--
		return false
	}
	if l.thermaldRestart() {
		l.ReloadPending = false
		l.lay.rsN = 0
		return true
	}
	l.lay.rsN++
	switch l.lay.rsN {
	case 1:
		l.lay.rsWait = 0
	case 2:
		l.lay.rsWait = 1
	case 3:
		l.lay.rsWait = 3
	case 4:
		l.lay.rsWait = 7
	default:
		l.lay.rsWait = 9
	}
	l.logf("layer: mi_thermald restart not confirmed (attempt %d); next attempt in ~%ds", l.lay.rsN, (l.lay.rsWait+1)*30)
	return false
}

// restore 等价于 layer_restore。
func (l *Layer) restore() bool {
	if l.lay.rsDTJ {
		if l.DynTJWrite(TJFactory) {
			l.lay.rsDTJ = false
		} else {
			l.logf("layer: dynamic_tj %d not confirmed after revert; will retry", TJFactory)
		}
	}
	l.tdTry()
	return !l.lay.rsDTJ && !l.ReloadPending
}

func b01(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// PendSave 等价于 layer_pend_save：有待恢复就写入文件，全部确认后删除；内容不变不重写。
func (l *Layer) PendSave() {
	p := l.pendPath()
	if !l.lay.rsDTJ && !l.ReloadPending {
		if exists(p) {
			_ = l.ops().remove(p)
		}
		return
	}
	pv := "dtj=" + b01(l.lay.rsDTJ) + " td=" + b01(l.ReloadPending)
	if v, _ := nodes.ReadValue(p); v == pv {
		return
	}
	if nodes.Write(p, pv) != nil {
		l.logf("layer: cannot save pending restore to %s", p)
	}
}

// tdHold 等价于 layer_td_hold：即将改动服务已加载或要加载的文件，先记为待重启并写入文件；返回预记之前的状态。
func (l *Layer) tdHold() holdState {
	h := holdState{td: l.ReloadPending, n: l.lay.rsN, wait: l.lay.rsWait, set: true}
	l.rsTDNew()
	l.PendSave()
	return h
}

// tdUnhold 等价于 layer_td_unhold：实际没有改动服务要加载的文件，回到预记之前的状态（磁盘由下次写入更正）。
func (l *Layer) tdUnhold(h holdState) {
	l.ReloadPending, l.lay.rsN, l.lay.rsWait = h.td, h.n, h.wait
}

// PendLoad 等价于 layer_pend_load：启动时重新读取上一实例没确认的恢复，按待恢复处理，首轮同步时补做。
func (l *Layer) PendLoad() {
	p := l.pendPath()
	if !isFile(p) {
		return
	}
	pv, _ := nodes.ReadValue(p)
	if strings.Contains(pv, "dtj=1") {
		l.lay.rsDTJ = true
	}
	if strings.Contains(pv, "td=1") {
		l.ReloadPending = true
	}
	if !l.lay.rsDTJ && !l.ReloadPending {
		_ = l.ops().remove(p)
		return
	}
	l.State = "error:restore"
	l.logf("layer: pending restore from previous run (%s)", pv)
}

// out 等价于 layer_out：撤下/跳过后的目标状态；恢复未确认则报 error:restore。
func (l *Layer) out(s string) {
	if l.restore() {
		l.State = s
	} else {
		l.State = "error:restore"
	}
}

func (l *Layer) isFresh(name string) bool { return slices.Contains(l.lay.fresh, name) }

// revert 等价于 layer_revert：只删本模块的文件；阈值先回出厂（即使删除失败，放宽不能残留）；全部删净才返回 true。
func (l *Layer) revert() bool {
	l.tmpClean()
	own := l.owned()
	if len(own) > 0 {
		l.lay.rsDTJ = !l.DynTJWrite(TJFactory)
	}
	var hold holdState
	// 要删的文件里有服务已加载过的：删之前先记待重启并写入文件，删到一半被结束也不丢
	for _, n := range own {
		if !l.isFresh(n) {
			hold = l.tdHold()
			break
		}
	}
	rm, rmall := 0, 0
	for _, n := range own {
		p := l.dst(n)
		l.Sys.Chattr(p)
		if l.ops().remove(p) == nil && !exists(p) {
			rmall++
			if !l.isFresh(n) {
				rm++
			}
		}
	}
	l.lay.fresh = nil
	left := len(l.owned())
	if left == 0 {
		_ = l.ops().remove(l.manPath())
	}
	l.Set = ""
	if rmall > 0 {
		l.logf("layer: reverted %d files", rmall)
	}
	// 只有删掉服务已加载过的文件才需要重启服务（由 restore 重启并确认）；一个也没删掉就撤回预记
	if rm == 0 && hold.set {
		l.tdUnhold(hold)
	}
	if left != 0 {
		l.logf("layer: revert incomplete, %d files left; threshold set to %d, will retry", left, TJFactory)
		// 已删掉的文件不等全部删净：立即让服务重新加载回到原厂规则；未确认的留待后续重试（按退避）
		l.restore()
		return false
	}
	return true
}

// drop 等价于 layer_drop：有本模块文件就撤下；撤不净返回 false（调用方报 error:revert，不能报 off/skip）。
func (l *Layer) drop() bool {
	l.tmpClean()
	// 原先已接管：先回出厂阈值。即使所有权记录已丢、认不出自己的文件，放宽也不能残留
	if l.State == "active" || strings.HasPrefix(l.State, "error:") {
		l.lay.rsDTJ = !l.DynTJWrite(TJFactory)
	}
	if len(l.owned()) == 0 {
		return true
	}
	return l.revert()
}

// dropOut 是 shell 里反复出现的 `layer_drop || { LAYER="error:revert"; return 0; }; layer_out <状态>`。
// 返回 false 表示撤不净、已报 error:revert，调用方直接返回。
func (l *Layer) dropOut(s string) bool {
	if !l.drop() {
		l.State = "error:revert"
		return false
	}
	l.out(s)
	return true
}

// Sync 等价于 layer_sync：want 为是否要求启用，set 为载荷 base|nogpu|nochg|nogpu-nochg；
// 结果写入 State：active | off | skip:<原因> | error:<原因>。
func (l *Layer) Sync(want bool, set string) {
	if !want {
		l.dropOut("off")
		return
	}
	if set == "" {
		set = "base"
	}
	src := l.setDir(set)
	srcMan := filepath.Join(src, "manifest.txt")
	l.lay.fresh = nil
	if !isFile(srcMan) {
		l.dropOut("skip:no_payload")
		return
	}
	peer := l.Env.LayerPeer
	if st, err := os.Stat(peer); err == nil && st.IsDir() && !exists(filepath.Join(peer, "disable")) && !exists(filepath.Join(peer, "remove")) {
		l.dropOut("skip:conflict_eclipse")
		return
	}
	l.tmpClean()
	if l.State == "active" && l.Set == set && l.batchCurrent(src) {
		// 保留所有权写入文件失败处理和待重启补做，不能把校验通过当成恢复已确认。
		if !l.record() {
			if l.dropOut("skip:record_failed") {
				l.logf("layer: cannot save ownership record %s; not applying", l.manPath())
			}
			return
		}
		l.lay.rsDTJ = false
		l.tdTry()
		l.State, l.Set = "active", set
		return
	}
	c, _ := readFile(srcMan)
	lines := records(c)
	total, bad, pbad := l.checkPayload(src, lines)
	if bad != "" || pbad != "" {
		l.dropCorrupt(bad, pbad)
		return
	}
	foreign := l.foreignFiles()
	if foreign != "" {
		if l.dropOut("skip:foreign_config") {
			l.logf("layer: %s%s", l.State, foreign)
		}
		return
	}
	// 先记录所有权（含仍在目录中的旧载荷），确认写入后才放文件：中途退出、卸载都能按清单撤下
	if !l.record() {
		if !l.drop() {
			l.State = "error:revert"
			return
		}
		if l.State != "skip:record_failed" {
			l.logf("layer: cannot save ownership record %s; not applying", l.manPath())
		}
		l.out("skip:record_failed")
		return
	}
	if l.match(srcMan) == total {
		// 文件已就位：阈值由 TJStep 持有；先前没确认的服务重启在这里按退避补上，让它加载当前文件
		l.lay.rsDTJ = false
		l.tdTry()
		l.State, l.Set = "active", set
		return
	}
	l.applyPayload(set, src, srcMan, lines, total)
}

// checkPayload 逐行核对载荷清单：原厂文件与载荷文件的哈希；返回有效行数与两类不一致的文件名（各带前导空格）。
func (l *Layer) checkPayload(src string, lines []string) (int, string, string) {
	total := 0
	var bad, pbad string
	buf := make([]byte, 32*1024)
	for _, line := range lines {
		v := readVars(line, 3)
		if v[0] == "" {
			continue
		}
		total++
		if shaOfBuf(filepath.Join(l.Env.LayerOdm, v[0]), buf) != v[1] {
			bad += " " + v[0]
		}
		if shaOfBuf(filepath.Join(src, v[0]), buf) != v[2] {
			pbad += " " + v[0]
		}
	}
	return total, bad, pbad
}

// dropCorrupt 处理原厂不匹配或载荷损坏：撤下本模块文件并报 skip（撤不净时 dropOut 已报 error:revert），日志记下不一致的文件名。
func (l *Layer) dropCorrupt(bad, pbad string) {
	s := "skip:payload_corrupt"
	if bad != "" {
		s = "skip:odm_mismatch"
	}
	if !l.dropOut(s) {
		return
	}
	msg := "layer: " + l.State
	if bad != "" {
		msg += " odm:" + bad
	}
	if pbad != "" {
		msg += " payload:" + pbad
	}
	l.logf("%s", msg)
}

// foreignFiles 列出目标目录里不属于本模块的文件名（各带前导空格），没有为空。
func (l *Layer) foreignFiles() string {
	own := l.ownedSet()
	buf := make([]byte, 32*1024)
	var foreign string
	for _, n := range l.dstNames() {
		p := l.dst(n)
		if !exists(p) {
			continue
		}
		if !own[n+" "+shaOfBuf(p, buf)] {
			foreign += " " + n
		}
	}
	return foreign
}

// applyPayload 把载荷逐个放进目标目录并核对；失败时撤回，成功后记录所有权并要求服务重启加载。
func (l *Layer) applyPayload(set, src, srcMan string, lines []string, total int) {
	_ = os.MkdirAll(l.Env.LayerDst, 0o755)
	// 每个文件先写到同目录隐藏临时名、核对哈希后再改名：复制中途失败不会在正式文件名留下半截文件
	// 放入或覆盖之前先记待重启并写入文件：放到一半被结束，新实例看到文件已就位也会补重启
	cfail, mvold := false, false
	thold := l.tdHold()
	ops := l.ops()
	for _, line := range lines {
		v := readVars(line, 3)
		name := v[0]
		if name == "" {
			continue
		}
		tmp := l.dst(".xtc." + name + ".tmp")
		_ = ops.remove(tmp)
		if ops.copy(filepath.Join(src, name), tmp) == nil && shaOf(tmp) == v[2] {
			_ = os.Chmod(tmp, 0o771)
			l.Sys.Chown(tmp)
			target := l.dst(name)
			isNew := !exists(target)
			l.Sys.Chattr(target)
			if ops.rename(tmp, target) == nil {
				if isNew {
					l.lay.fresh = append(l.lay.fresh, name)
				} else {
					mvold = true
				}
			} else {
				cfail = true
			}
		} else {
			cfail = true
		}
		_ = ops.remove(tmp)
	}
	l.Sys.Restorecon(l.Env.LayerDst)
	// 下面两个撤回分支：只放了新文件（服务没加载过）就不需要重启，先撤回预记；覆盖过旧文件则保留
	if cfail || l.match(srcMan) != total {
		if !mvold {
			l.tdUnhold(thold)
		}
		if !l.revert() {
			l.State = "error:revert"
			return
		}
		l.out("skip:copy_failed")
		l.logf("layer: copy failed, reverted")
		return
	}
	if !l.record() { // 旧载荷已被覆盖：去掉不再存在的旧条目；写不进则撤回刚放的文件
		if !mvold {
			l.tdUnhold(thold)
		}
		if !l.revert() {
			l.State = "error:revert"
			return
		}
		l.out("skip:record_failed")
		l.logf("layer: cannot update ownership record; reverted")
		return
	}
	l.lay.rsDTJ = false
	l.lay.fresh = nil
	// 新放的文件要服务重启才加载：未确认时记为待重启，按退避补做（state 的 layer_reload=1）
	l.ReloadPending = true
	l.lay.rsWait = 0
	l.tdTry()
	l.State, l.Set = "active", set
	l.logf("layer: applied %d files (%s)", total, set)
}

// Tick 等价于 layer_tick，主循环每轮（2 秒）调用：期望变化、配置重载（engine 清空期望）或到期时同步。
// 到期间隔：正常 300 秒复核；撤不净、恢复未确认、服务待重载或记录写不进 30 秒（服务重启另按退避）。
// LAYER_AGE 与 shell 一样按轮次计（每次加 2），不看实际时间。
func (l *Layer) Tick(want bool, set string) {
	l.lay.age += 2
	retry := 300
	if strings.HasPrefix(l.State, "error:") || l.State == "skip:record_failed" {
		retry = 30
	}
	if l.ReloadPending {
		retry = 30
	}
	key := b01(want) + ":" + set
	if key != l.lay.want || l.lay.age >= retry {
		prev := l.State + "/" + l.Set
		l.Sync(want, set)
		l.lay.want = key
		l.lay.age = 0
		l.PendSave()
		if now := l.State + "/" + l.Set; now != prev {
			l.logf("layer: %s -> %s", prev, now)
		}
	}
}

// ResetWant 清空期望（shell 的 LAYER_WANT=""）：配置重载后下一轮强制同步。
func (l *Layer) ResetWant() { l.lay.want = "" }

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
