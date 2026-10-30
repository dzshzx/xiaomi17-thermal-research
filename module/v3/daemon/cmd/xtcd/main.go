// xtcd 是 Xiaomi 17 温控模块 v3 的守护进程与命令入口（纯 Go 静态二进制，arm64）。
//
//	xtcd                 以守护方式运行（service.sh 用 setsid 拉起）
//	xtcd ctl <命令> ...  运行时调参与状态查询（ctl.sh 转发到这里）
//	xtcd defaults        打印内置默认配置（等同 ctl defaults）
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Android 没有 /usr/share/zoneinfo，时区表随二进制内嵌（约 450KB）

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/ctl"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/engine"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

func main() {
	runtime.GOMAXPROCS(1)
	env := paths.FromEnv(selfDir())
	args := os.Args[1:]
	switch {
	case len(args) == 0 || args[0] == "daemon":
		initTZ()
		os.Exit(engine.Run(engine.Options{
			Env:       env,
			TickMS:    envInt("XTC_TICK_MS", 2000),
			MaxTicks:  envInt("XTC_MAX_TICKS", 0),
			NodeWaitS: envInt("XTC_NODE_WAIT_S", 180),
			StepDir:   os.Getenv("XTC_STEP_DIR"),
			V2Compat:  os.Getenv("XTC_V2_COMPAT") == "1",
			Stderr:    os.Stderr,
		}))
	case args[0] == "ctl":
		os.Exit(ctl.Run(env, args[1:], os.Stdout, os.Stderr))
	case args[0] == "defaults":
		os.Exit(ctl.Run(env, []string{"defaults"}, os.Stdout, os.Stderr))
	default:
		os.Stderr.WriteString("用法: xtcd [daemon] | xtcd ctl <命令> | xtcd defaults\n")
		os.Exit(1)
	}
}

// selfDir 是二进制所在目录：守护默认把它当模块目录（XTC_MODDIR 可覆盖）。
func selfDir() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.Dir(p)
}

func envInt(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return def
	}
	return n
}

// initTZ 让日志与状态文件的时间戳用手机本地时区：GOOS=linux 的 Go 在 Android 上找不到 /etc/localtime，
// time.Now 会按 UTC。未设 TZ 时从系统属性 persist.sys.timezone 取一次区名（只在启动时执行一次 getprop），
// 用内嵌时区表加载；取不到就保持原样。只在守护模式调用：ctl 子命令不打时间戳，不必每次多 fork 一个 getprop。
func initTZ() {
	if os.Getenv("TZ") != "" {
		return
	}
	if _, err := os.Stat("/etc/localtime"); err == nil {
		return
	}
	gp := "/system/bin/getprop"
	if _, err := os.Stat(gp); err != nil {
		if gp, err = exec.LookPath("getprop"); err != nil {
			return
		}
	}
	out, err := exec.Command(gp, "persist.sys.timezone").Output()
	if err != nil {
		return
	}
	name := strings.TrimSpace(string(out))
	if name == "" {
		return
	}
	if loc, err := time.LoadLocation(name); err == nil {
		time.Local = loc
	}
}
