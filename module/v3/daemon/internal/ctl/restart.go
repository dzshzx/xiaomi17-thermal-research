package ctl

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/nodes"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/procs"
)

// 等待用的时间单位与钩子做成包内变量，离线测试把一秒缩短、把发信号换成假 /proc 上的操作。
var (
	second   = time.Second
	sleep    = time.Sleep
	signal_  = func(pid int, sig syscall.Signal) error { return syscall.Kill(pid, sig) }
	startBin = startDaemon
)

// findDaemon 找一个守护 PID：engine.pid 优先，过时则回退扫描（覆盖 engine.pid 未及时写入或 PID 变更）。
func findDaemon(e paths.Env) (int, bool) {
	b, _ := os.ReadFile(e.DataFile("engine.pid"))
	s := strings.TrimRight(string(b), "\n")
	if s != "" && allDigits(s) {
		if pid, err := strconv.Atoi(s); err == nil && procs.Exists(e, pid) && procs.IsDaemon(e, pid) {
			return pid, true
		}
	}
	if ps := procs.DaemonPIDs(e); len(ps) > 0 {
		return ps[0], true
	}
	return 0, false
}

// restoreStock 撤掉被 kill -9 的守护可能留下的放宽（守护被强杀时没有执行退出清理）。
// 冷却设备不碰（归属不明，新守护首轮按"交还未确认"处理豁免、按曲线重新写上限）；
// 芯片阈值按状态文件判断是否由本模块持有过。
func restoreStock(e paths.Env) {
	if p := e.Sys(paths.NoLimit); nodes.Exists(p) {
		nodes.Write(p, "0")
	}
	votes, _ := filepath.Glob(e.Sys("/dev") + "/*/*/business-votable/curr_max")
	for _, v := range votes {
		if fa := v + "/force_active"; nodes.Exists(fa) {
			nodes.Write(fa, "0")
		}
	}
	if p := e.Sys(paths.WTR); nodes.Exists(p) {
		nodes.Write(p, "0")
	}
	if p := e.Sys(paths.Boost); nodes.Exists(p) {
		nodes.Write(p, "1")
	}
	layer := propValue(e.DataFile("state.txt"), "layer")
	if layer == "active" || strings.HasPrefix(layer, "error:") {
		nodes.Write(e.Sys(paths.DynTJ), "95000")
	}
}

// startDaemon 等价于 `XTC_DATA="$DATA" setsid <守护> >/dev/null 2>&1 </dev/null &`：
// 新会话、不等待；标准输入输出留空即指向 /dev/null。
func startDaemon(e paths.Env, bin string) {
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "XTC_DATA="+e.Data, "XTC_MODDIR="+e.ModDir, "XTC_SYSROOT="+e.Sysroot)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		cmd.Process.Release()
	}
}

func containsPID(list []int, p int) bool {
	for _, q := range list {
		if q == p {
			return true
		}
	}
	return false
}

func (c *ctx) restart() int {
	e := c.e
	// 结束所有现存守护：旧版本没有单实例锁，可能残留多个，只杀 engine.pid 记录的那个会漏
	n := 0
	for _, q := range procs.DaemonPIDs(e) {
		signal_(q, syscall.SIGTERM)
		n++
	}
	if n > 1 {
		c.println("检测到 " + strconv.Itoa(n) + " 个守护实例，已全部结束")
	}
	for i := 0; i < 20 && len(procs.DaemonPIDs(e)) > 0; i++ {
		sleep(second)
	}
	killed := procs.DaemonPIDs(e)
	if len(killed) > 0 {
		for _, q := range killed {
			signal_(q, syscall.SIGKILL)
		}
		c.println("存在未响应 TERM 的守护，已强制结束")
		sleep(2 * second)
		// 等待期间可能有另一次 restart 已经起了新守护：此时撤销放宽会把它刚接管的节点改回原厂，
		// 再起一个也会与它并存。认定新守护以锁为准：锁里的 PID 仍存活、不是刚强杀的那些。
		// 只看命令行会把命令替换留下的孤儿子进程（命令行相同、不持锁）误认成新守护。
		// 强杀后不删锁：守护按 PID 与命令行认出过期的锁并接管
		left := procs.DaemonPIDs(e)
		lb, _ := os.ReadFile(e.DataFile("daemon.lock/pid"))
		lp := strings.TrimRight(string(lb), "\n")
		if lp != "" && allDigits(lp) { // 无锁或内容异常：不会与任何 PID 匹配
			for _, q := range left {
				if strconv.Itoa(q) == lp && !containsPID(killed, q) {
					c.println("另一次重启已启动守护，未撤销放宽、未另起实例")
					c.println("restarted pid=" + lp)
					return 0
				}
			}
		}
		// SIGKILL 已送达：被杀进程即使卡在内核读写里暂未结束，也不会再执行退出清理，放宽照样要撤销
		restoreStock(e)
		c.println("已撤销被强制结束的守护可能留下的放宽")
		var stuck []string
		for _, q := range left {
			if containsPID(killed, q) {
				stuck = append(stuck, strconv.Itoa(q))
			}
		}
		if len(stuck) > 0 {
			c.println("强制结束失败：守护 pid=" + strings.Join(stuck, " ") + " 仍未结束；已撤销放宽，未启动新守护")
			return 1
		}
	}
	bin := e.ModFile(paths.DaemonBinary)
	if !isFile(bin) {
		c.println("xtcd 不存在")
		return 1
	}
	startBin(e, bin)
	// 等待新守护真正起来（写 engine.pid 需要经过节点探测等步骤）
	for i := 0; i < 15; i++ {
		sleep(second)
		if _, ok := findDaemon(e); ok {
			break
		}
	}
	if p, ok := findDaemon(e); ok {
		c.println("restarted pid=" + strconv.Itoa(p))
		return 0
	}
	c.println("restart 失败：守护未起来")
	return 1
}
