package ctl

import (
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/procs"
)

// TestMain 让测试二进制兼作假守护：restart 的真实进程用例把它复制成临时模块目录下的 xtcd，
// 带 XTC_CTL_FAKE_DAEMON=1 启动时只写 engine.pid 与锁然后睡眠，不碰任何节点。
func TestMain(m *testing.M) {
	if os.Getenv("XTC_CTL_FAKE_DAEMON") == "1" {
		fakeDaemon()
		return
	}
	os.Exit(m.Run())
}

func fakeDaemon() {
	data := os.Getenv("XTC_DATA")
	if data == "" || !strings.Contains(data, os.TempDir()) {
		os.Exit(3) // 只在测试临时目录里运行
	}
	if _, err := os.Stat(filepath.Join(data, "ignore_term")); err == nil {
		signal.Ignore(syscall.SIGTERM)
	}
	pid := strconv.Itoa(os.Getpid())
	os.Mkdir(filepath.Join(data, "daemon.lock"), 0o755)
	os.WriteFile(filepath.Join(data, "daemon.lock", "pid"), []byte(pid+"\n"), 0o644)
	os.WriteFile(filepath.Join(data, "engine.pid"), []byte(pid+"\n"), 0o644)
	time.Sleep(30 * time.Second) // 兜底：测试漏收时自己退出
	os.Exit(0)
}

// ---- 假 /proc 用例：信号、启动与等待全部换成假实现，不向任何真实进程发信号 ----

const fakeBase = 900000000 // 远超内核 pid_max，误发也只会得到 ESRCH

type fakeProcs struct {
	t          *testing.T
	e          paths.Env
	ignoreTerm map[int]bool
	stuck      map[int]bool
	sent       []string
	started    int
	onSettle   func() // 强杀后等待 2 秒期间发生的事
}

func newFakeProcs(t *testing.T, e paths.Env) *fakeProcs {
	f := &fakeProcs{t: t, e: e, ignoreTerm: map[int]bool{}, stuck: map[int]bool{}}
	oldSig, oldStart, oldSleep := signal_, startBin, sleep
	t.Cleanup(func() { signal_, startBin, sleep = oldSig, oldStart, oldSleep })
	signal_ = func(pid int, sig syscall.Signal) error {
		if pid < fakeBase {
			t.Fatalf("向非假进程 %d 发信号", pid)
		}
		f.sent = append(f.sent, strconv.Itoa(pid)+":"+sig.String())
		if sig == syscall.SIGTERM && f.ignoreTerm[pid] || sig == syscall.SIGKILL && f.stuck[pid] {
			return nil
		}
		return os.RemoveAll(filepath.Join(e.Sys(paths.Proc), strconv.Itoa(pid)))
	}
	sleep = func(d time.Duration) {
		if d == 2*second && f.onSettle != nil {
			f.onSettle()
			f.onSettle = nil
		}
	}
	startBin = func(e paths.Env, bin string) {
		f.started++
		pid := fakeBase + 100 + f.started
		f.add(pid)
		write(t, e.DataFile("engine.pid"), strconv.Itoa(pid)+"\n")
		write(t, e.DataFile("daemon.lock/pid"), strconv.Itoa(pid)+"\n")
	}
	return f
}

// add 在假 /proc 里放一个命令行为模块目录下 xtcd 的进程。
func (f *fakeProcs) add(pid int) {
	write(f.t, filepath.Join(f.e.Sys(paths.Proc), strconv.Itoa(pid), "cmdline"), f.e.ModFile("xtcd")+"\x00")
}

// addV2 放一个冻结的 v2 shell 守护（/system/bin/sh <模块目录>/run.sh）：从 v2 原地升级时旧守护仍在运行。
func (f *fakeProcs) addV2(pid int) {
	write(f.t, filepath.Join(f.e.Sys(paths.Proc), strconv.Itoa(pid), "cmdline"), "/system/bin/sh\x00"+f.e.ModFile("run.sh")+"\x00")
}

// relaxedNodes 造出守护被强杀后残留的放宽：nolimit、充电投票、WTR、boost 与芯片阈值。
func relaxedNodes(t *testing.T, e paths.Env, layer string) {
	write(t, e.Sys(paths.NoLimit), "51000\n")
	write(t, e.Sys(paths.DynTJ), "105000\n")
	write(t, e.Sys("/dev/a/b/business-votable/curr_max/force_active"), "1\n")
	write(t, e.Sys(paths.WTR), "1\n")
	write(t, e.Sys(paths.Boost), "0\n")
	write(t, e.DataFile("state.txt"), "mode=ARMED\nlayer="+layer+"\n")
}

func nodeSummary(t *testing.T, e paths.Env) string {
	r := func(p string) string { return strings.TrimSpace(read(t, p)) }
	return "nl=" + r(e.Sys(paths.NoLimit)) + " dtj=" + r(e.Sys(paths.DynTJ)) + " fa=" + r(e.Sys("/dev/a/b/business-votable/curr_max/force_active")) +
		" wtr=" + r(e.Sys(paths.WTR)) + " boost=" + r(e.Sys(paths.Boost))
}

// 原用例「强杀后撤销残留放宽」
func TestRestoreStock(t *testing.T) {
	e := fixture(t)
	relaxedNodes(t, e, "active")
	restoreStock(e)
	if got := nodeSummary(t, e); got != "nl=0 dtj=95000 fa=0 wtr=0 boost=1" {
		t.Fatal(got)
	}
	e = fixture(t)
	relaxedNodes(t, e, "error:copy")
	restoreStock(e)
	if got := nodeSummary(t, e); got != "nl=0 dtj=95000 fa=0 wtr=0 boost=1" {
		t.Fatal(got)
	}
}

// 原用例「强杀后未接管时不动阈值」
func TestRestoreStockLeavesThresholdWhenNotOwned(t *testing.T) {
	e := fixture(t)
	write(t, e.DataFile("state.txt"), "layer=off\n")
	write(t, e.Sys(paths.DynTJ), "1095095\n")
	restoreStock(e)
	if got := strings.TrimSpace(read(t, e.Sys(paths.DynTJ))); got != "1095095" {
		t.Fatal(got)
	}
	// 节点不存在时不创建（[ -e ] 判断）
	if _, err := os.Stat(e.Sys(paths.NoLimit)); err == nil {
		t.Fatal("不应创建 nolimit")
	}
}

// 原用例「ctl restart 找不到守护脚本返回失败」：v3 找的是 xtcd
func TestRestartMissingBinary(t *testing.T) {
	e := fixture(t)
	newFakeProcs(t, e)
	e.ModDir = e.ModDir + ".nomod"
	o, _, rc := run(e, "restart")
	if rc != 1 || o != "xtcd 不存在\n" {
		t.Fatalf("rc=%d out=%q", rc, o)
	}
}

func fakeRestartFixture(t *testing.T) (paths.Env, *fakeProcs) {
	e := fixture(t)
	f := newFakeProcs(t, e)
	write(t, e.ModFile("xtcd"), "")
	relaxedNodes(t, e, "active")
	f.add(fakeBase + 1)
	f.ignoreTerm[fakeBase+1] = true
	write(t, e.DataFile("engine.pid"), strconv.Itoa(fakeBase+1)+"\n")
	write(t, e.DataFile("daemon.lock/pid"), strconv.Itoa(fakeBase+1)+"\n")
	return e, f
}

// test_safety.py「对照：restart 强杀后撤销放宽并接管陈旧锁」
func TestRestartForceKillRestoresAndStarts(t *testing.T) {
	e, f := fakeRestartFixture(t)
	o, _, rc := run(e, "restart")
	want := "存在未响应 TERM 的守护，已强制结束\n已撤销被强制结束的守护可能留下的放宽\nrestarted pid=900000101\n"
	if rc != 0 || o != want || nodeSummary(t, e) != "nl=0 dtj=95000 fa=0 wtr=0 boost=1" || f.started != 1 {
		t.Fatalf("rc=%d out=%q nodes=%s started=%d", rc, o, nodeSummary(t, e), f.started)
	}
	if strings.Join(f.sent, ",") != "900000001:terminated,900000001:killed" {
		t.Fatal(f.sent)
	}
}

// test_safety.py「restart 强杀后另一次重启已起守护：不撤销、不并存」
func TestRestartConcurrentRestartWins(t *testing.T) {
	e, f := fakeRestartFixture(t)
	f.onSettle = func() {
		f.add(fakeBase + 2)
		write(t, e.DataFile("daemon.lock/pid"), strconv.Itoa(fakeBase+2)+"\n")
	}
	o, _, rc := run(e, "restart")
	want := "存在未响应 TERM 的守护，已强制结束\n另一次重启已启动守护，未撤销放宽、未另起实例\nrestarted pid=900000002\n"
	if rc != 0 || o != want || nodeSummary(t, e) != "nl=51000 dtj=105000 fa=1 wtr=1 boost=0" || f.started != 0 {
		t.Fatalf("rc=%d out=%q nodes=%s started=%d", rc, o, nodeSummary(t, e), f.started)
	}
}

// test_safety.py「restart 强杀后旧守护仍未结束：照样撤销放宽、不起新实例」
func TestRestartStuckAfterKill(t *testing.T) {
	e, f := fakeRestartFixture(t)
	f.stuck[fakeBase+1] = true
	o, _, rc := run(e, "restart")
	want := "存在未响应 TERM 的守护，已强制结束\n已撤销被强制结束的守护可能留下的放宽\n强制结束失败：守护 pid=900000001 仍未结束；已撤销放宽，未启动新守护\n"
	if rc != 1 || o != want || nodeSummary(t, e) != "nl=0 dtj=95000 fa=0 wtr=0 boost=1" || f.started != 0 {
		t.Fatalf("rc=%d out=%q nodes=%s started=%d", rc, o, nodeSummary(t, e), f.started)
	}
}

// test_safety.py「restart 强杀后只剩不持锁的同名进程：按无新守护撤销并启动」
func TestRestartOrphanWithoutLock(t *testing.T) {
	e, f := fakeRestartFixture(t)
	f.onSettle = func() { f.add(fakeBase + 5) } // 命令行相同、不持锁
	o, _, rc := run(e, "restart")
	want := "存在未响应 TERM 的守护，已强制结束\n已撤销被强制结束的守护可能留下的放宽\nrestarted pid=900000101\n"
	if rc != 0 || o != want || nodeSummary(t, e) != "nl=0 dtj=95000 fa=0 wtr=0 boost=1" || f.started != 1 {
		t.Fatalf("rc=%d out=%q nodes=%s started=%d", rc, o, nodeSummary(t, e), f.started)
	}
}

// 多个实例全部 TERM；全部响应时不强杀、不撤销
func TestRestartMultipleInstances(t *testing.T) {
	e := fixture(t)
	f := newFakeProcs(t, e)
	write(t, e.ModFile("xtcd"), "")
	relaxedNodes(t, e, "active")
	f.add(fakeBase + 1)
	f.add(fakeBase + 2)
	o, _, rc := run(e, "restart")
	if rc != 0 || o != "检测到 2 个守护实例，已全部结束\nrestarted pid=900000101\n" || nodeSummary(t, e) != "nl=51000 dtj=105000 fa=1 wtr=1 boost=0" {
		t.Fatalf("rc=%d out=%q", rc, o)
	}
}

// 起不来：15 次等待后报失败
func TestRestartDaemonNeverAppears(t *testing.T) {
	e := fixture(t)
	f := newFakeProcs(t, e)
	write(t, e.ModFile("xtcd"), "")
	startBin = func(paths.Env, string) { f.started++ }
	o, _, rc := run(e, "restart")
	if rc != 1 || o != "restart 失败：守护未起来\n" || f.started != 1 {
		t.Fatalf("rc=%d out=%q", rc, o)
	}
}

// alive 与 snapshot 的守护识别：engine.pid 指向非守护进程时回退扫描；ctl 子命令不算守护
func TestFindDaemon(t *testing.T) {
	e := fixture(t)
	f := newFakeProcs(t, e)
	write(t, filepath.Join(e.Sys(paths.Proc), "7", "cmdline"), e.ModFile("xtcd")+"\x00ctl\x00alive\x00")
	write(t, e.DataFile("engine.pid"), "7\n")
	if o, _, _ := run(e, "alive"); o != "dead\n" {
		t.Fatal(o)
	}
	f.add(fakeBase + 9)
	if o, _, _ := run(e, "alive"); o != "alive pid=900000009\n" {
		t.Fatal(o)
	}
	o, _, _ := run(e, "snapshot")
	if !strings.HasPrefix(o, "meta.alive=1\nmeta.pid=900000009\n") {
		t.Fatal(o)
	}
}

// ---- 真实进程用例：XTC_MODDIR 指向临时目录，假 sysroot 里 proc 链到真实 /proc，
// 只会匹配 argv[0] 等于临时路径的进程；/sys 仍是假目录 ----

func realFixture(t *testing.T) (paths.Env, string) {
	t.Helper()
	e := fixture(t)
	os.RemoveAll(e.Sys(paths.Proc))
	if err := os.Symlink("/proc", e.Sys(paths.Proc)); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := e.ModFile("xtcd")
	src, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(bin, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatal(err)
	}
	dst.Close()
	t.Setenv("XTC_CTL_FAKE_DAEMON", "1")
	oldSecond := second
	second = 50 * time.Millisecond
	t.Cleanup(func() {
		second = oldSecond
		// 只结束 argv[0] 为本测试临时 xtcd 的进程，并回收（restart 起的进程是本测试进程的子进程）
		for _, p := range procs.DaemonPIDs(e) {
			syscall.Kill(p, syscall.SIGKILL)
			var ws syscall.WaitStatus
			syscall.Wait4(p, &ws, 0, nil)
		}
	})
	return e, bin
}

// startOld 起一个旧守护并等它写好 engine.pid。
func startOld(t *testing.T, e paths.Env, bin string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "XTC_DATA="+e.Data)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		cmd.Process.Kill()
		<-done
	})
	for i := 0; i < 200; i++ {
		if b, _ := os.ReadFile(e.DataFile("engine.pid")); strings.TrimSpace(string(b)) == strconv.Itoa(cmd.Process.Pid) {
			return cmd
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("旧守护没写 engine.pid")
	return nil
}

func TestRestartRealProcessTerm(t *testing.T) {
	e, bin := realFixture(t)
	old := startOld(t, e, bin)
	if o, _, _ := run(e, "alive"); o != "alive pid="+strconv.Itoa(old.Process.Pid)+"\n" {
		t.Fatalf("alive: %q", o)
	}
	o, _, rc := run(e, "restart")
	ps := procs.DaemonPIDs(e)
	if rc != 0 || len(ps) != 1 || ps[0] == old.Process.Pid || o != "restarted pid="+strconv.Itoa(ps[0])+"\n" {
		t.Fatalf("rc=%d out=%q pids=%v old=%d", rc, o, ps, old.Process.Pid)
	}
}

func TestRestartRealProcessForceKill(t *testing.T) {
	e, bin := realFixture(t)
	write(t, e.DataFile("ignore_term"), "")
	relaxedNodes(t, e, "active")
	old := startOld(t, e, bin)
	o, _, rc := run(e, "restart")
	ps := procs.DaemonPIDs(e)
	if rc != 0 || len(ps) != 1 || ps[0] == old.Process.Pid ||
		o != "存在未响应 TERM 的守护，已强制结束\n已撤销被强制结束的守护可能留下的放宽\nrestarted pid="+strconv.Itoa(ps[0])+"\n" ||
		nodeSummary(t, e) != "nl=0 dtj=95000 fa=0 wtr=0 boost=1" {
		t.Fatalf("rc=%d out=%q pids=%v nodes=%s", rc, o, ps, nodeSummary(t, e))
	}
}

// 从 v2 原地升级：模块目录里的 run.sh 已被 deploy_inplace.sh 删掉，但旧 shell 守护还在跑并持有锁。
// restart 必须先给它发 TERM（它走自己的退出清理），再起 xtcd；否则新旧两个守护会同时写节点。
func TestRestartStopsV2ShellDaemon(t *testing.T) {
	e := fixture(t)
	f := newFakeProcs(t, e)
	write(t, e.ModFile("xtcd"), "")
	old := fakeBase + 11
	f.addV2(old)
	write(t, e.DataFile("daemon.lock/pid"), strconv.Itoa(old)+"\n")
	write(t, e.DataFile("engine.pid"), strconv.Itoa(old)+"\n")
	var out strings.Builder
	if rc := Run(e, []string{"restart"}, &out, &out); rc != 0 {
		t.Fatalf("rc=%d out=%s", rc, out.String())
	}
	if want := strconv.Itoa(old) + ":terminated"; len(f.sent) == 0 || f.sent[0] != want {
		t.Fatalf("v2 守护没有先收到 TERM: sent=%v out=%s", f.sent, out.String())
	}
	if !strings.Contains(out.String(), "restarted pid=") || strings.Contains(out.String(), "强制") {
		t.Fatalf("应 TERM 后正常起新守护: %s", out.String())
	}
	if ps := procs.DaemonPIDs(e); len(ps) != 1 || ps[0] == old {
		t.Fatalf("旧守护仍在或新守护没起: %v", ps)
	}
}
