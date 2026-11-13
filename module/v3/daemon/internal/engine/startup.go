package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/conf"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/curve"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/nodes"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/procs"
)

// obsoleteFiles 是 clean.sh 的废弃清单（v3 起守护启动时按同一清单在进程内清理）；只增不减。
var obsoleteFiles = []string{"status.sh", "run.sh", "run_core.sh", "run_layer.sh", "webroot/style.css", "webroot/ui.js"}

// defaultConfText 是 run_core.sh 在配置文件缺失时写出的内容（逐字节照搬，保证 conf_sha 与 shell 一致）。
const defaultConfText = `# xiaomi17_charge_thermal v2.0 配置（温度 0.1°C；改完自动重载，无需重启）
ENABLE=1
RUNTIME_ENABLE=1
RUNTIME_TRIGGER=51000
RUNTIME_CURVE=420:0/0 460:3187200/4262400 500:2745600/3859200 540:2227200/3129600 570:1900800/2880000
RUNTIME_WITHDRAW=570
BOOST_ENABLE=1
CHARGE_ENABLE=1
CHARGE_CLAMP=1
CHARGE_CURVE=400:18400 450:8000 480:5000
FUSE_TEMP=480
TDIE_FUSE=850
TDIE_REARM=750
REARM_ENABLE=1
REARM_TEMP=430
REARM_HOLD=120
REASSERT=1
`

// Start 是 run.sh 的启动段：锁、pid、默认配置、加载、启动日志、等待节点、discover、清理废弃文件。
// 返回 startOK(0) 进入主循环；startOther(-1) 表示已有实例（进程退出码 0）；1 为启动失败。
func (e *Engine) Start() int {
	os.MkdirAll(e.env.Data, 0o755)
	if !e.acquireLock() {
		return startOther
	}
	pid := strconv.Itoa(e.pid) + "\n"
	os.WriteFile(filepath.Join(e.lockDir, "pid"), []byte(pid), 0o644)
	os.WriteFile(e.pidPath, []byte(pid), 0o644)

	e.loadTables()
	if !nodes.IsFile(e.confPath) {
		os.WriteFile(e.confPath, []byte(defaultConfText), 0o644)
	}
	// 先取 mtime 再读配置：等待节点（最长约 180 秒）期间的保存会在首轮被发现并重载
	e.confMT, e.confFound = e.confStat()
	e.cfg = conf.Load(e.confPath)
	// 已加载配置的哈希写进状态文件：WebUI 用它与文件当前哈希比较，区分「已保存」和「已生效」
	e.confSHA = shaOf(e.confPath)
	e.l.PendLoad()
	c := &e.cfg
	e.Logf("start %s: ENABLE=%d RT=%d/%d CH=%d/%d", e.version(), c.Enable, c.RuntimeEnable, c.RuntimeTrigger, c.ChargeEnable, c.ChargeClamp)
	e.Logf("  RT_CURVE=%s (withdraw>=%d)", c.RuntimeCurve, c.RuntimeWithdraw)
	e.Logf("  CH_CURVE=%s", c.ChargeCurve)
	e.Logf("  FUSE=%d/%d rearm=%d/%d/%ds", c.FuseTemp, c.TdieFuse, c.RearmEnable, c.RearmTemp, c.RearmHold)
	e.Logf("  BOOST_ENABLE=%d", c.BoostEnable)
	e.Logf("  GPU_ENABLE=%d curve='%s' withdraw>=%d", c.GPUEnable, or(c.GPUCurve, "none"), c.GPUWithdraw)

	wtr := e.env.Sys(paths.WTR)
	if e.o.TickMS > 0 {
		for i := 0; !nodes.Exists(wtr) && i < e.o.NodeWaitS/2; i++ {
			e.sleep(2 * time.Second)
		}
	}
	if !nodes.Exists(wtr) {
		e.Logf("FATAL: %s 不存在，退出", wtr)
		// 守护不运行就没有芯片过热保险与 GPU 曲线：先撤下本模块放进系统的温控文件、撤销上一实例可能残留的豁免
		e.nolimitOff()
		e.l.Sync(false, "")
		e.l.PendSave()
		os.RemoveAll(e.lockDir)
		return startFatal
	}
	if !e.discover() {
		e.log("WARN: 部分节点缺失，降级运行")
	}
	e.l.DiscoverTJ()
	e.l.LogStart()
	// 清理历史版本遗留文件（原地升级路径不经过管理器，需自行兜底）
	if c := e.cleanObsolete(); c != "" {
		e.log("clean:" + c)
	}
	return startOK
}

// acquireLock 是 mkdir 原子锁。不用扫描 /proc——两个实例几乎同时启动时，先启动者的 /proc 条目
// cmdline 可能尚未填充，会让双方都通过检查；mkdir 是原子的，不存在这个窗口。
func (e *Engine) acquireLock() bool {
	if os.Mkdir(e.lockDir, 0o755) == nil {
		return true
	}
	lpid := readTrim(filepath.Join(e.lockDir, "pid"))
	// mkdir 成功与写入 pid 之间存在窗口，稍等再判定，避免把正在获取锁的实例误判为过期的锁
	for w := 0; w < 10 && lpid == ""; w++ {
		e.sleep(time.Second)
		lpid = readTrim(filepath.Join(e.lockDir, "pid"))
	}
	// 判定锁持有者是否真的还活着：必须校验 cmdline，不能只看 /proc/$pid 是否存在。
	// 重启后 PID 会重新分配，过期的锁里的 PID 极易被新进程复用；过期的锁里的 PID 也可能恰好分给了本进程自己：
	// 那一定不是另一个实例，按过期的锁接管。
	if lpid != "" && lpid != strconv.Itoa(e.pid) {
		if n, err := strconv.Atoi(lpid); err == nil && n > 0 && procs.Exists(e.env, n) {
			if procs.IsDaemon(e.env, n) {
				e.appendLog(e.stamp() + " [run] another instance alive (pid=" + lpid + "); exit")
				return false
			}
			e.appendLog(e.stamp() + " [run] stale lock (pid=" + lpid + " is not run.sh); taking over")
		}
	}
	os.RemoveAll(e.lockDir)
	if os.Mkdir(e.lockDir, 0o755) != nil {
		e.appendLog(e.stamp() + " [run] lock contention; exit")
		return false
	}
	return true
}

// loadTables 读冷却设备标定表（单一来源，WebUI 也用它生成下拉选项）；缺失时回退 sysfs 可用频率。
func (e *Engine) loadTables() {
	f0 := tableKey(e.env.ModFile("freq_table.conf"), "F0")
	f6 := tableKey(e.env.ModFile("freq_table.conf"), "F6")
	g0 := tableKey(e.env.ModFile("gpu_freq_table.conf"), "G0")
	// 兜底：标定表缺失时用 policy 的可用频率降序（方向正确，但 p6 会退化为按频率查表）
	if f0 == "" {
		f0 = sortDesc(e.env.Sys(paths.P0Avail))
	}
	if f6 == "" {
		f6 = sortDesc(e.env.Sys(paths.P6Avail))
	}
	// 兜底：直接用 kgsl 的可用频率（本就是降序，等于 state 顺序）
	if g0 == "" {
		g0, _ = nodes.ReadValue(e.env.Sys(paths.GPUAvail))
	}
	e.tabF0, e.tabF6, e.tabG0 = curve.ParseTable(f0), curve.ParseTable(f6), curve.ParseTable(g0)
}

// tableKey 等价于 sed -n 's/^K=//p' 文件 | head -1。
func tableKey(path, key string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, ln := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(ln, key+"="); ok {
			return v
		}
	}
	return ""
}

func sortDesc(path string) string {
	v, ok := nodes.ReadValue(path)
	if !ok {
		return ""
	}
	n := curve.ParseTable(v)
	sort.Slice(n, func(i, j int) bool { return n[i] > n[j] })
	var sb strings.Builder
	for _, x := range n {
		sb.WriteString(strconv.FormatInt(x, 10) + " ")
	}
	return sb.String()
}

func (e *Engine) version() string {
	b, err := os.ReadFile(e.env.ModFile("module.prop"))
	if err == nil {
		for _, ln := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(ln, "version="); ok {
				if v != "" {
					return v
				}
				break
			}
		}
	}
	return "unknown"
}

// discover 按 type 解析节点（编号跨重启不稳定）；有缺失返回 false。votable 缺失时充电侧交还原厂，主循环重试发现。
func (e *Engine) discover() bool {
	z := func(t string) string { return nodes.FindZone(e.env, t) }
	e.zPA1, e.zCT, e.zPA2 = z("pa_therm1"), z("charger_therm"), z("pa_therm2")
	e.zQT, e.zWT, e.zBT, e.zCU = z("quiet_therm"), z("wifi_therm"), z("battery"), z("cpu_therm")
	e.cdL0, e.cdL1 = nodes.FindCdev(e.env, "cpu-cluster0"), nodes.FindCdev(e.env, "cpu-cluster1")
	// GPU：优先 type=gpu（内核 qti_devfreq_cdev），退化到 type=kgsl（专有，语义等价）
	e.cdGPU = nodes.FindCdev(e.env, "gpu")
	if e.cdGPU == "" {
		e.cdGPU = nodes.FindCdev(e.env, "kgsl")
	}
	e.vote = nodes.FindVote(e.env)
	rv := 0
	for _, x := range []string{e.zPA1, e.zCT, e.zPA2, e.zQT, e.zWT, e.zBT, e.zCU, e.cdL0} {
		if x == "" {
			rv = 1
		}
	}
	e.Logf("discover: pa1=%s ct=%s pa2=%s qt=%s wt=%s bt=%s cu=%s l0=%s l1=%s gpu=%s vote=%s missing=%d",
		e.zPA1, e.zCT, e.zPA2, e.zQT, e.zWT, e.zBT, e.zCU, e.cdL0, e.cdL1, or(e.cdGPU, "MISSING"), or(e.vote, "MISSING"), rv)
	return rv == 0
}

// cleanObsolete 等价于 clean.sh：只删清单内的文件，输出 "cleaned: a b"；没删任何文件为空。
func (e *Engine) cleanObsolete() string {
	removed := ""
	for _, f := range obsoleteFiles {
		p := e.env.ModFile(f)
		st, err := os.Lstat(p)
		if err != nil || st.IsDir() { // rm -f 删不掉目录
			continue
		}
		if os.Remove(p) == nil {
			removed += " " + f
		}
	}
	if removed == "" {
		return ""
	}
	return "cleaned:" + removed
}

// cleanup 是退出清理：冷却设备只在本模块持有时归零——已交还、未开启或从未接管时它们归原厂，不能把原厂限频清掉。
func (e *Engine) cleanup() {
	if e.rtActive {
		if e.cdL0 != "" {
			nodes.Write(e.cdL0+"/cur_state", "0")
		}
		if e.cdL1 != "" {
			nodes.Write(e.cdL1+"/cur_state", "0")
		}
		e.rtActive = false
	}
	if e.gpuActive {
		if e.cdGPU != "" {
			nodes.Write(e.cdGPU+"/cur_state", "0")
		}
		e.gpuActive = false
	}
	if nl := e.env.Sys(paths.NoLimit); nodes.Exists(nl) {
		nodes.Write(nl, "0")
	}
	e.chargeOriginal(false)
	// 退出时还原 boost，不留残留
	if b := e.env.Sys(paths.Boost); nodes.Exists(b) {
		nodes.Write(b, "1")
	}
	// 配置层文件保留，但芯片阈值回到出厂值；撤下或接管途中被结束：把未确认的恢复落盘，新实例读回补做
	e.l.ExitCleanup()
}

// Stop 是 trap 的退出路径：cleanup、删锁、写无时间戳的退出行。
func (e *Engine) Stop() {
	e.cleanup()
	os.RemoveAll(e.lockDir)
	e.appendLog("[run] exit: restore attempted")
}

// confStat 返回配置文件 mtime；文件缺失为零值。
func (e *Engine) confStat() (time.Time, bool) {
	st, err := os.Stat(e.confPath)
	if err != nil {
		return time.Time{}, false
	}
	return st.ModTime(), true
}

func shaOf(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(b), "\n")
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
