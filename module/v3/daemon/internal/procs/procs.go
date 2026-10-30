// Package procs 扫描 /proc 识别进程：守护实例、mi_thermald。
// 路径经 sysroot 前缀，离线测试可以用假的 /proc/<pid>/cmdline 文件模拟。
package procs

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// Cmdline 返回进程的参数列表（按 NUL 拆分，去掉末尾空项）；读不到返回 nil。
func Cmdline(e paths.Env, pid int) []string {
	b, err := os.ReadFile(filepath.Join(e.Sys(paths.Proc), strconv.Itoa(pid), "cmdline"))
	if err != nil || len(b) == 0 {
		return nil
	}
	parts := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
	return parts
}

// Exists 等价于 `[ -d /proc/<pid> ]`。
func Exists(e paths.Env, pid int) bool {
	st, err := os.Stat(filepath.Join(e.Sys(paths.Proc), strconv.Itoa(pid)))
	return err == nil && st.IsDir()
}

// IsDaemon 判断某进程是不是本模块守护：argv[0] 是模块目录下的 xtcd 且不是 ctl / defaults 等子命令；
// 或者是冻结的 v2 shell 守护（命令行里有模块目录下的 run.sh，与 v2 ctl.sh 的 daemon_pids 同一判据）。
// 不认 v2 的话，从 v2 原地升级时 restart 找不到旧守护，新旧两个守护会同时控制节点。
func IsDaemon(e paths.Env, pid int) bool {
	return isDaemonArgs(Cmdline(e, pid), e.ModFile(paths.DaemonBinary), e.ModFile(paths.V2DaemonScript))
}

func isDaemonArgs(args []string, bin, v2script string) bool {
	if len(args) == 0 {
		return false
	}
	if args[0] == bin {
		return len(args) == 1 || args[1] == "daemon"
	}
	for _, a := range args {
		if a == v2script {
			return true
		}
	}
	return false
}

// DaemonPIDs 列出全部守护实例 PID（升序），对应 ctl.sh 的 daemon_pids。
func DaemonPIDs(e paths.Env) []int {
	var out []int
	for _, pid := range allPIDs(e) {
		if IsDaemon(e, pid) {
			out = append(out, pid)
		}
	}
	return out
}

// PIDsOf 等价于 pidof <name>：按 /proc/<pid>/comm 或 argv[0] 的基名匹配，升序。
func PIDsOf(e paths.Env, name string) []int {
	var out []int
	for _, pid := range allPIDs(e) {
		dir := filepath.Join(e.Sys(paths.Proc), strconv.Itoa(pid))
		if b, err := os.ReadFile(filepath.Join(dir, "comm")); err == nil && strings.TrimSpace(string(b)) == name {
			out = append(out, pid)
			continue
		}
		if args := Cmdline(e, pid); len(args) > 0 && filepath.Base(args[0]) == name {
			out = append(out, pid)
		}
	}
	return out
}

func allPIDs(e paths.Env) []int {
	ents, err := os.ReadDir(e.Sys(paths.Proc))
	if err != nil {
		return nil
	}
	var out []int
	for _, d := range ents {
		if !d.IsDir() {
			continue
		}
		n, err := strconv.Atoi(d.Name())
		if err != nil || n <= 0 {
			continue
		}
		out = append(out, n)
	}
	// os.ReadDir 按名字排序（字典序），这里按数值排序
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
