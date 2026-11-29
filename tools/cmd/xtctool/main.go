// Command xtctool 收录仓库的离线研究与 WebUI 工具子命令，均不随模块包发布。请在仓库工作区根目录内运行：
//
//	`go -C tools run ./cmd/xtctool <subcommand> [arguments]`
//
// 通过 `go run` 启动时，它会先切回 `$PWD`（即调用方 shell 所在目录；`go -C` 不会改变 `$PWD`），
// 因此相对路径始终按输入命令时的目录解析；直接运行编译后的二进制时则保持当前工作目录不变。
//
// 子命令列表（带副作用的命令均已登记在 `scripts/README.md`）：
//
//	`codec`            使用指定版本厂商 ELF 的编解码器离线解码温控配置目录
//	`gpu-profile`      生成移除独立 GPU 监控段的候选配置目录
//	`dyntj-strip`      生成移除 `dynamic_ttj` 段的模块温控载荷（支持 `--strip-gpu`、`--strip-charge`）
//	`perf-audit`       离线审计采集到的 Perf XML 快照
//	`perf-ui-cap`      生成精简版 `perfboostselection.xml` 的 UI-hint 候选文件
//	`quickcharge-gate` 离线回放快充温度门槛判断逻辑
//	`quickcharge-baa`  离线回放 BAA 更新器与温度门槛判断逻辑
//	`load-thermal`     汇总 `lmh_step.sh` 步进输出目录
//	`webui-mock`       构建离线 WebUI 模拟页面
//	`webui-agent`      通过 DevTools 协议操作 WebUI 页面
//	`webui-vd`         在手机后台虚拟屏幕上运行模块页面
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/cli"
	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/loadthermal"
	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/perfaudit"
	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/quickcharge"
	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/thermalcfg"
	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/webuiagent"
	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/webuimock"
	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/webuivd"
)

var subcommands = map[string]func([]string, io.Writer) error{
	"codec":            thermalcfg.RunCodec,
	"gpu-profile":      thermalcfg.RunGPUProfile,
	"dyntj-strip":      thermalcfg.RunDynTJ,
	"perf-audit":       perfaudit.RunAudit,
	"perf-ui-cap":      perfaudit.RunUICap,
	"quickcharge-gate": quickcharge.RunGate,
	"quickcharge-baa":  quickcharge.RunBAA,
	"load-thermal":     loadthermal.Run,
	"webui-mock":       webuimock.Run,
	"webui-agent":      webuiagent.Run,
	"webui-vd":         webuivd.Run,
}

func usage() string {
	names := make([]string, 0, len(subcommands))
	for n := range subcommands {
		names = append(names, n)
	}
	sort.Strings(names)
	s := "usage: xtctool <subcommand> [arguments]\nsubcommands:"
	for _, n := range names {
		s += " " + n
	}
	return s
}

// returnToCaller 在通过 `go run` 编译运行的情况下将工作目录切回 `$PWD`。
func returnToCaller() {
	exe, err := os.Executable()
	pwd := os.Getenv("PWD")
	if err != nil || !strings.Contains(exe, string(filepath.Separator)+"go-build") || !filepath.IsAbs(pwd) {
		return
	}
	if fi, err := os.Stat(pwd); err == nil && fi.IsDir() {
		_ = os.Chdir(pwd)
	}
}

func main() {
	returnToCaller()
	if len(os.Args) < 2 || subcommands[os.Args[1]] == nil {
		fmt.Fprintln(os.Stderr, usage())
		os.Exit(2)
	}
	name := os.Args[1]
	err := subcommands[name](os.Args[2:], os.Stdout)
	var help cli.HelpError
	switch {
	case err == nil:
	case errors.As(err, &help):
		fmt.Println(help.Text)
	case errors.Is(err, cli.ErrUsage):
		fmt.Fprintln(os.Stderr, name+": "+err.Error())
		os.Exit(2)
	default:
		fmt.Fprintln(os.Stderr, name+": "+err.Error())
		os.Exit(1)
	}
}
