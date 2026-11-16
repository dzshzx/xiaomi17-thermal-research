// Command xtctool holds the repository's offline research and WebUI tools as
// subcommands. None of them is shipped with the module. Run it from inside
// the repository checkout:
//
//	go -C tools run ./cmd/xtctool <subcommand> [arguments]
//
// Started by go run, it first returns to the directory in $PWD (the shell's
// directory; go -C does not change it), so relative paths mean what they
// mean where the command was typed. A built binary uses its working
// directory as is.
//
// Subcommands (side effects are registered in scripts/README.md):
//
//	codec            decode a thermal profile directory with the pinned-ELF codec
//	gpu-profile      profile candidate without the dedicated GPU monitors
//	dyntj-strip      module thermal payload without dynamic_ttj (--strip-gpu, --strip-charge)
//	perf-audit       audit captured Perf XML snapshots
//	perf-ui-cap      narrow UI-hint candidate of perfboostselection.xml
//	quickcharge-gate replay the quick-charge temperature gate
//	quickcharge-baa  replay the BAA updater and the gate
//	load-thermal     summarize lmh_step.sh step directories
//	webui-mock       build the offline WebUI mock page
//	webui-agent      operate a WebUI page over the DevTools protocol
//	webui-vd         background virtual display on the phone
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

// returnToCaller changes back to $PWD when this is a go run build.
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
