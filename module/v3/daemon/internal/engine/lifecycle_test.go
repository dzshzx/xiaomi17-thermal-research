package engine

// 启动段、单实例锁、主循环整轮、state.txt、日志与退出路径。

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/conf"
)

func (f *fx) lockDir() string { return filepath.Join(f.data, "daemon.lock") }

func (f *fx) fakeProc(pid int, argv ...string) {
	d := f.p("/proc/" + strconv.Itoa(pid))
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "cmdline"), []byte(strings.Join(argv, "\x00")+"\x00"), 0o644)
}

// M-1：过期的锁里的 PID 恰好分给了新守护自己时，按过期的锁接管而不是自认另一实例退出（test_safety.py「过期的锁PID为自己时接管」）
func TestLockPidIsSelf(t *testing.T) {
	f := newFx(t, "")
	os.MkdirAll(f.lockDir(), 0o755)
	os.WriteFile(filepath.Join(f.lockDir(), "pid"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644)
	f.fakeProc(os.Getpid(), filepath.Join(f.mod, "xtcd"))
	f.start()
	eq(t, "lock pid", readTrim(filepath.Join(f.lockDir(), "pid")), strconv.Itoa(os.Getpid()))
	eq(t, "engine.pid", readTrim(filepath.Join(f.data, "engine.pid")), strconv.Itoa(os.Getpid()))
	if strings.Contains(f.log(), "another instance") {
		t.Error("must not treat own pid as another instance")
	}
}

// 另一实例存活：/proc/<pid>/cmdline 的 argv[0] 是模块目录下的 xtcd → 退出码 0，不动锁
func TestLockAnotherInstance(t *testing.T) {
	f := newFx(t, "")
	os.MkdirAll(f.lockDir(), 0o755)
	os.WriteFile(filepath.Join(f.lockDir(), "pid"), []byte("4242\n"), 0o644)
	f.fakeProc(4242, filepath.Join(f.mod, "xtcd"))
	if rc := f.e.Start(); rc != startOther {
		t.Fatalf("Start = %d", rc)
	}
	contains(t, f.log(), "[run] another instance alive (pid=4242); exit")
	eq(t, "lock kept", readTrim(filepath.Join(f.lockDir(), "pid")), "4242")
	// Run 把它映射为退出码 0
	o := f.e.o
	if rc := Run(o); rc != 0 {
		t.Errorf("Run = %d", rc)
	}
}

// 过期的锁：PID 存在但不是本模块守护（含 ctl 子命令）→ 记日志并接管
func TestLockStale(t *testing.T) {
	for _, argv := range [][]string{{"/system/bin/sh"}, {"MOD/xtcd", "ctl", "status"}} {
		f := newFx(t, "")
		os.MkdirAll(f.lockDir(), 0o755)
		os.WriteFile(filepath.Join(f.lockDir(), "pid"), []byte("4243\n"), 0o644)
		if argv[0] == "MOD/xtcd" {
			argv[0] = filepath.Join(f.mod, "xtcd")
		}
		f.fakeProc(4243, argv...)
		f.start()
		contains(t, f.log(), "[run] stale lock (pid=4243 is not the xtcd daemon); taking over")
		eq(t, "lock pid", readTrim(filepath.Join(f.lockDir(), "pid")), strconv.Itoa(os.Getpid()))
	}
	// 锁里的 PID 已不存在：静默接管；pid 文件为空时等待（测试模式不睡）后接管
	for _, pid := range []string{"4244", ""} {
		f := newFx(t, "")
		os.MkdirAll(f.lockDir(), 0o755)
		os.WriteFile(filepath.Join(f.lockDir(), "pid"), []byte(pid), 0o644)
		f.start()
		if strings.Contains(f.log(), "lock") {
			t.Errorf("pid=%q: unexpected lock log:\n%s", pid, f.log())
		}
	}
}

// 启动：配置缺失时写出模块的 config.default.conf、启动日志、discover、清理废弃文件
func TestStartupLogs(t *testing.T) {
	f := newFx(t, "")
	f.mw("run.sh", "x")
	f.mw("run_core.sh", "x")
	os.MkdirAll(filepath.Join(f.mod, "run_layer.sh"), 0o755) // 目录：rm -f 删不掉，不算清理
	f.start()
	b, _ := os.ReadFile(filepath.Join(f.data, "config.conf"))
	eq(t, "default conf", string(b), string(moduleDefaultConf(t)))
	// 写出的默认文件与没有配置文件时按内置默认生效的值逐项相同
	eq(t, "default values", strings.Join(f.e.cfg.Values(), "\n"), strings.Join(conf.Load(filepath.Join(f.data, "missing.conf")).Values(), "\n"))
	lg := f.log()
	for _, s := range []string{
		"[run] start v3.0.0: ENABLE=1 RT=1/51000 CH=1/1",
		"[run]   RT_CURVE=420:0/0 460:3187200/4262400 500:2745600/3859200 540:2227200/3129600 570:1900800/2880000 (withdraw>=570)",
		"[run]   CH_CURVE=400:18400 450:8000 480:5000",
		"[run]   FUSE=480/850 rearm=1/430/120s",
		"[run]   BOOST_ENABLE=1",
		"[run]   GPU_ENABLE=0 curve='none' withdraw>=0",
		"[run] discover: pa1=" + f.p("/sys/class/thermal/thermal_zone0/temp"),
		" l0=" + f.p("/sys/class/thermal/cooling_device10") + " l1=" + f.p("/sys/class/thermal/cooling_device11"),
		" gpu=" + f.p("/sys/class/thermal/cooling_device12") + " vote=" + f.p(f.vote) + " missing=0",
		"[run] clean:cleaned: run.sh run_core.sh\n",
	} {
		contains(t, lg, s)
	}
	if !regexp.MustCompile(`(?m)^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d \[run\] start `).MatchString(lg) {
		t.Errorf("timestamp format:\n%s", lg)
	}
	if strings.Contains(lg, "WARN") {
		t.Error("no WARN expected")
	}
	if _, err := os.Stat(filepath.Join(f.mod, "run.sh")); err == nil {
		t.Error("run.sh not removed")
	}
	if len(f.e.tabF0) != 3 || f.e.tabG0[2] != 578000000 {
		t.Errorf("tables %v %v", f.e.tabF0, f.e.tabG0)
	}
}

// 模块目录里没有 config.default.conf：不写配置文件，按内置默认启动；之后写入的配置照常热重载
func TestStartupWithoutModuleDefaultConf(t *testing.T) {
	f := newFx(t, "")
	os.Remove(filepath.Join(f.mod, defaultConfName))
	e := f.start()
	p := filepath.Join(f.data, "config.conf")
	if _, err := os.Stat(p); err == nil {
		t.Fatal("config.conf must not be written without the module default")
	}
	contains(t, f.log(), "[run] start v3.0.0: ENABLE=1 RT=1/51000 CH=1/1")
	e.Tick()
	eq(t, "conf_sha missing", f.state()["conf_sha"], "")
	os.WriteFile(p, []byte("RUNTIME_ENABLE=0\n"), 0o644)
	e.Tick()
	contains(t, f.log(), "[run] config reloaded: RT=0 CH=1")
	eq(t, "conf_sha", f.state()["conf_sha"], shaOf(p))
}

// 节点缺失降级运行；GPU 退化到 type=kgsl；标定表缺失回退 sysfs 可用频率（降序）
func TestStartupDegraded(t *testing.T) {
	f := newFx(t, "")
	os.RemoveAll(f.p("/sys/class/thermal/thermal_zone3"))
	f.w("/sys/class/thermal/cooling_device12/type", "kgsl")
	os.Remove(filepath.Join(f.mod, "freq_table.conf"))
	os.Remove(filepath.Join(f.mod, "module.prop"))
	f.w("/sys/devices/system/cpu/cpufreq/policy0/scaling_available_frequencies", "1000 3000 2000")
	f.start()
	lg := f.log()
	contains(t, lg, " qt= wt=")
	contains(t, lg, "missing=1")
	contains(t, lg, "[run] WARN: 部分节点缺失，降级运行")
	contains(t, lg, "gpu="+f.p("/sys/class/thermal/cooling_device12"))
	contains(t, lg, "start unknown: ")
	if len(f.e.tabF0) != 3 || f.e.tabF0[0] != 3000 || len(f.e.tabF6) != 0 {
		t.Errorf("fallback tables %v %v", f.e.tabF0, f.e.tabF6)
	}
	// 台账缺失也写 MISSING
	g := newFx(t, "")
	os.RemoveAll(g.p("/dev/ksm_wnuw"))
	g.start()
	contains(t, g.log(), " vote=MISSING missing=0")
}

// WTR 节点等不到：FATAL、撤豁免、删锁、退出码 1，没有退出行
func TestStartupFatal(t *testing.T) {
	f := newFx(t, "")
	os.Remove(f.p(pWTR))
	f.w(pNL, "51000")
	if rc := f.e.Start(); rc != startFatal {
		t.Fatalf("Start = %d", rc)
	}
	contains(t, f.log(), "[run] FATAL: "+f.p(pWTR)+" 不存在，退出")
	eq(t, "nl", f.r(pNL), "0")
	if _, err := os.Stat(f.lockDir()); err == nil {
		t.Error("lock not removed")
	}
	if strings.Contains(f.log(), "exit: restore attempted") {
		t.Error("FATAL path must not write the trap exit line")
	}
}

// 模块目录消失：连续 3 轮没有 module.prop → cleanup、Sync(false)、日志、Tick 返回 true
func TestModuleDirGone(t *testing.T) {
	f := newFx(t, "")
	e := f.start()
	e.Tick()
	os.Remove(filepath.Join(f.mod, "module.prop"))
	for i := 0; i < 2; i++ {
		if e.Tick() {
			t.Fatal("exit before 3 misses")
		}
	}
	f.w(pBoost, "0")
	if !e.Tick() {
		t.Fatal("expected exit on 3rd miss")
	}
	contains(t, f.log(), "[run] module dir gone; restored; exit")
	eq(t, "boost restored by cleanup", f.r(pBoost), "1")
	// module.prop 回来则计数清零
	g := newFx(t, "")
	ge := g.start()
	os.Remove(filepath.Join(g.mod, "module.prop"))
	ge.Tick()
	ge.Tick()
	g.mw("module.prop", "version=x\n")
	ge.Tick()
	os.Remove(filepath.Join(g.mod, "module.prop"))
	for i := 0; i < 2; i++ {
		if ge.Tick() {
			t.Error("miss counter must reset")
			break
		}
	}
}

func shaOf(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// 管道内容只能读一次，第二次读取会得到空文件，稳定复现两次读取内容不一致。
func TestReloadHashesLoadedBytes(t *testing.T) {
	f := newFx(t, "")
	e := f.start()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	const raw = "ENABLE=0\n"
	if _, err := w.WriteString(raw); err != nil {
		w.Close()
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	e.confPath = fmt.Sprintf("/proc/self/fd/%d", r.Fd())
	e.confFound = false
	e.checkConf()
	if e.cfg.Enable != 0 {
		t.Fatal("未加载管道内的配置")
	}
	eq(t, "生效配置的哈希", e.confSHA, fmt.Sprintf("%x", sha256.Sum256([]byte(raw))))
}

// 配置热重载：mtime 变化（含同一秒内的亚秒变化，v3 改进）→ 重新加载、重算 conf_sha、要求配置层下一轮同步
func TestConfigReload(t *testing.T) {
	f := newFx(t, "ENABLE=1\n")
	e := f.start()
	e.l.Env.LayerDst = t.TempDir()
	e.layerTick = e.l.Tick
	p := filepath.Join(f.data, "config.conf")
	base := time.Date(2026, 10, 30, 12, 0, 0, 100e6, time.Local)
	os.Chtimes(p, base, base)
	e.Tick() // 时间被改过：重载一次
	contains(t, f.log(), "[run] config reloaded: RT=1 CH=1 TJ=1/105000")
	n0 := countLines(f.log(), "config reloaded")
	e.Tick()
	if countLines(f.log(), "config reloaded") != n0 {
		t.Fatal("reloaded without change")
	}
	eq(t, "首次同步", e.l.State, "skip:no_payload")
	e.l.State = "off" // 载荷选择不变，只有重载触发立即复核才会恢复状态
	os.WriteFile(p, []byte("RUNTIME_ENABLE=0\nTJ_TARGET=100000\n"), 0o644)
	sub := base.Add(500 * time.Millisecond) // 同一秒内：v2 按秒比较会漏掉
	os.Chtimes(p, sub, sub)
	e.Tick()
	contains(t, f.log(), "[run] config reloaded: RT=0 CH=1 TJ=1/100000")
	eq(t, "conf_sha", f.state()["conf_sha"], shaOf(p))
	eq(t, "重载后立即同步", e.l.State, "skip:no_payload")
	// 配置文件被删：回默认并清空哈希
	os.Remove(p)
	e.Tick()
	eq(t, "conf_sha missing", f.state()["conf_sha"], "")
	eq(t, "rt_enable", f.state()["rt_enable"], "1")
}

// 日志超过 131072 字节时只保留最后 400 行
func TestLogTrim(t *testing.T) {
	f := newFx(t, "")
	e := f.start()
	var sb strings.Builder
	for i := 0; i < 2000; i++ {
		sb.WriteString("2026-10-30 00:00:00 [run] filler line " + strconv.Itoa(i) + " ................................................................\n")
	}
	os.WriteFile(filepath.Join(f.data, "engine.log"), []byte(sb.String()), 0o644)
	e.logDirty = true
	e.Tick()
	lg := f.log()
	lines := strings.Split(strings.TrimSuffix(lg, "\n"), "\n")
	if !strings.Contains(lines[0], "filler line 1600 ") {
		t.Errorf("first kept line = %q", lines[0])
	}
	// 修剪后本轮又写了若干行（armed 等），总数为 400 加本轮新增
	if len(lines) < 400 || len(lines) > 410 {
		t.Errorf("lines = %d", len(lines))
	}
	if _, err := os.Stat(filepath.Join(f.data, "engine.log.tmp")); err == nil {
		t.Error("tmp left behind")
	}
	eq(t, "tail", string(tailLines([]byte("a\nb\nc"), 2)), "b\nc")
	eq(t, "tail short", string(tailLines([]byte("a\n"), 2)), "a\n")
}

// state.txt：按 stateKeys 顺序一行一项；值格式与 shell 相同
func TestStateFile(t *testing.T) {
	f := newFx(t, "")
	f.useRealBody = true
	f.w("/sys/class/thermal/thermal_zone4/temp", "abc") // wifi_therm 无效：sensors 里留空，体感按 35000 兜底
	e := f.start()
	e.Tick()
	b, err := os.ReadFile(filepath.Join(f.data, "state.txt"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) != len(stateKeys) {
		t.Fatalf("lines = %d want %d", len(lines), len(stateKeys))
	}
	for i, k := range stateKeys {
		if !strings.HasPrefix(lines[i], k+"=") {
			t.Errorf("line %d = %q want key %s", i, lines[i], k)
		}
	}
	m := f.state()
	if !regexp.MustCompile(`^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d$`).MatchString(m["ts"]) {
		t.Errorf("ts = %q", m["ts"])
	}
	if _, err := strconv.ParseInt(m["ts_epoch"], 10, 64); err != nil {
		t.Errorf("ts_epoch = %q", m["ts_epoch"])
	}
	want := map[string]string{
		"mode": "IDLE", "body": "339", "dirs": "F:337 B:339 L:334 R:334 T:334",
		"sensors":   "pa1:35000 ct:35000 pa2:35000 qt:35000 wt: bt:35000 cu:35000",
		"rt_enable": "1", "rt_active": "1", "rt_desc": "nolimit", "trip_src": "", "nolimit": "51000",
		"cdev0": "0", "cdev1": "0", "gpu_enable": "0", "gpu_active": "0", "gpu_desc": "off", "gpu_cdev": "0",
		"gpu_max": "1200000000", "p0_max": "3628800", "ch_enable": "1", "ch_mode": "original", "ch_band": "",
		"batt": "350", "tdie": "400", "usb": "1", "ch_effective": "DEBUG_FORCE_CLIENT v=5000",
		"usb_uv": "9000000", "bat_ua": "-1000", "cp_vbus": "9000", "cp_ibus": "1000", "wtr": "0", "wctrl": "0",
		"conf_sha": shaOf(filepath.Join(f.data, "config.conf")), "boost_enable": "1", "boost": "1", "sconfig": "0",
		"trip": "", "layer": "off", "layer_set": "", "layer_reload": "0", "gpu_stock_off": "1", "chg_stock_off": "1",
		"fuse_cpu_keep": "1", "tj_cpu": "", "tjc_th": "0", "tj_layer": "1", "tj_target": "105000", "tj_state": "off",
		"tj_sensor": "fault", "tj_max": "", "tj_guard": "107000", "dyntj": "95000", "hwtrip": "", "gpu_trip": "",
		"nolimit_bind": "1", "trip_bad": "0", "trip_fixes": "0", "rt_hyst_th": "420", "gpu_hyst_th": "0",
	}
	for k, v := range want {
		eq(t, k, m[k], v)
	}
	// 首轮 IDLE -> ARMED；第二轮 ARMED 且 T<=首档：按首档封顶
	e.Tick()
	m = f.state()
	eq(t, "mode2", m["mode"], "ARMED")
	eq(t, "ch_mode2", m["ch_mode"], "limit:18400")
	eq(t, "ch_band2", m["ch_band"], "1")
	contains(t, f.log(), "[run] armed")
	contains(t, f.log(), "[run] charge: limit:18400 (batt=350)")
	// nolimit_bind 每 15 轮重查
	f.w("/proc/mounts", "")
	for i := 0; i < 13; i++ { // 上次重查后已过 1 轮，再 13 轮仍用缓存
		e.Tick()
	}
	eq(t, "bind cached", f.state()["nolimit_bind"], "1")
	e.Tick()
	eq(t, "bind requery", f.state()["nolimit_bind"], "0")
}

// Run：MaxTicks 跑满走 cleanup、删锁、写无时间戳的退出行，退出码 0
func TestRunMaxTicks(t *testing.T) {
	f := newFx(t, "")
	o := f.e.o
	o.MaxTicks = 3
	f.w(pWTR, "1")
	if rc := Run(o); rc != 0 {
		t.Fatalf("Run = %d", rc)
	}
	lg := f.log()
	if !strings.HasSuffix(lg, "\n[run] exit: restore attempted\n") {
		t.Errorf("exit line:\n%s", lg)
	}
	if _, err := os.Stat(f.lockDir()); err == nil {
		t.Error("lock left")
	}
	eq(t, "nl", f.r(pNL), "0")
	eq(t, "boost", f.r(pBoost), "1")
	eq(t, "wtr", f.r(pWTR), "0")
	// 运行曲线生效过：两簇冷却设备归零（RT_ACTIVE=1 时 cleanup 才清）
	eq(t, "c0", f.r(f.cd0), "0")
}

// Run 等待中收到信号：走 trap 路径
func TestRunSignal(t *testing.T) {
	f := newFx(t, "")
	e := f.start()
	sigc := make(chan os.Signal, 1)
	sigc <- os.Interrupt
	if !e.wait(sigc) {
		t.Fatal("wait must report signal")
	}
	e.o.TickMS = 50
	sigc <- os.Interrupt
	if !e.wait(sigc) {
		t.Fatal("timed wait must report signal")
	}
	if e.wait(sigc) {
		t.Fatal("timer path must return false")
	}
}

func TestWriteStateThrottle(t *testing.T) {
	f := newFx(t, "")
	e := f.start()
	e.o.TickMS = 2000
	cur := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	e.now = func() time.Time { return cur }

	e.writeState()
	eq(t, "initial ts_epoch", f.state()["ts_epoch"], itoa(cur.Unix()))

	// 2 秒后核心状态未变：跳过写入文件
	cur = cur.Add(2 * time.Second)
	e.writeState()
	eq(t, "throttled ts_epoch", f.state()["ts_epoch"], itoa(cur.Add(-2*time.Second).Unix()))

	// 满 10 秒心跳：触发写入文件
	cur = cur.Add(8 * time.Second)
	e.writeState()
	eq(t, "heartbeat ts_epoch", f.state()["ts_epoch"], itoa(cur.Unix()))

	// 核心状态（如 confSHA）变化：2 秒后也立即写入文件
	cur = cur.Add(2 * time.Second)
	e.confSHA = "new-sha"
	e.writeState()
	eq(t, "state change ts_epoch", f.state()["ts_epoch"], itoa(cur.Unix()))
}

func TestExclusiveStart(t *testing.T) {
	f := newFx(t, "")
	e := f.start()
	other := New(e.o)
	if rc := other.Start(); rc != startOther {
		t.Fatalf("第二实例启动结果 %d", rc)
	}
	e.Stop()
	if rc := other.Start(); rc != startOK {
		t.Fatalf("正常交接失败 %d", rc)
	}
	other.Stop()
}

func TestRetryUnreadableConfig(t *testing.T) {
	f := newFx(t, "ENABLE=0\n")
	e := f.start()
	p := e.confPath
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	e.l.Env.LayerDst = t.TempDir()
	e.layerTick = e.l.Tick
	e.Tick()
	eq(t, "首次失读切回默认", e.l.State, "skip:no_payload")
	e.l.State = "off"
	e.Tick()
	eq(t, "连续失读不再强制同步", e.l.State, "off")
	if n := countLines(f.log(), "config reloaded"); n != 1 {
		t.Fatalf("连续读取失败重载了 %d 次", n)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("ENABLE=0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	e.Tick()
	if n := countLines(f.log(), "config reloaded"); n != 2 {
		t.Fatalf("读取恢复后累计重载 %d 次", n)
	}
	if e.cfg.Enable != 0 || e.confSHA == "" {
		t.Fatal("同一修改时间的配置未重试")
	}
}

func TestStartPIDWriteFailed(t *testing.T) {
	f := newFx(t, "")
	if err := os.Mkdir(f.e.pidPath, 0700); err != nil {
		t.Fatal(err)
	}
	if rc := f.e.Start(); rc != startFatal {
		t.Fatalf("PID 写失败时返回 %d", rc)
	}
	if err := os.Remove(f.e.pidPath); err != nil {
		t.Fatal(err)
	}
	f.start()
}

func TestLockPathOccupied(t *testing.T) {
	f := newFx(t, "")
	if err := os.WriteFile(f.lockDir(), []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	if rc := f.e.Start(); rc != startFatal || readTrim(f.lockDir()) != "occupied" {
		t.Fatalf("锁目录被其他文件占用，启动结果 %d", rc)
	}
}
