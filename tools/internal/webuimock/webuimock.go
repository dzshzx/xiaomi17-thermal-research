// Package webuimock builds the offline WebUI mock page: the module page with
// a simulated KernelSU bridge injected, so the panel can be viewed and
// operated in an ordinary browser.
//
// Why: the WebUI depends on window.ksu, which KernelSU injects; an ordinary
// browser has no real data. ksu.exec is callback based:
// ksu.exec(cmd, optsJson, cbName) and window[cbName] = (errno, stdout, stderr).
//
// The page uses four commands only: snapshot (all state, config, hashes and
// frequency tables at once), apply KEY=VALUE ... (atomic multi-key write),
// defaults (built-in defaults) and log N. The mock keeps snapshot as the
// meta/st/cf/fq groups in memory; apply really rewrites cf and updates
// meta.conf_sha (optionally st.conf_sha later, to simulate "saved, not yet
// in effect").
//
// The mock covers known paths only. The real bridge's injection timing, the
// safe-area variables, light and dark schemes and touch need acceptance on
// the real module page.
package webuimock

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/cli"
	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

// mock is the injected bridge script; __OUT__ becomes the captured outputs.
//
//go:embed mock.html
var mock string

// Usage is the command help.
const Usage = `webui-mock：WebUI 离线模拟页，注入模拟的 KernelSU 桥接，在普通浏览器里查看与操作面板。

用法：
    # 1. 在设备上采集真实输出到 WORK 目录：
    #      for c in snapshot defaults; do sh ctl.sh $c > WORK/$c.txt; done; sh ctl.sh log 60 > WORK/log.txt
    # 2. 生成页面（默认读仓库 module/v3/webroot/index.html，同目录的样式表与脚本内联进单页）：
    go -C tools run ./cmd/xtctool webui-mock WORK OUT_DIR [PAGE]
    # 3. 用任意静态服务器打开 OUT_DIR/index.html?sc=<场景>；OUT_DIR/dark.html 强制深色。

场景 sc：live（原样）、charge（封顶中，快充芯片未工作）、bypass（放行，快充中）、guard（芯片保护中）、
trip（电池保护触发）、off（配置层关闭）、skip（检测到其他温控模块）、stale（守护 conf_sha 落后，显示待生效）、
dead（后台未运行）。
#mockcmds 记录发出的写命令，#mocktoast 记录提示文字（都不显示在版面上，role=log，留在无障碍树里），便于自动化断言。
?applyfail=1 让 apply 返回 ctl.sh 式的拒绝原因；?lag=1 让 apply 后守护哈希延迟 6 秒同步。

注意：模拟只能覆盖已知路径。真实桥接的注入时机、安全区变量、深浅色与触控都要在真机页面验收。`

var (
	keys     = []string{"snapshot", "defaults", "log"}
	styleRE  = regexp.MustCompile(`<link rel="stylesheet" href="([^"]+)">`)
	scriptRE = regexp.MustCompile(`<script src="([^"]+)"></script>`)
)

// readText reads a UTF-8 text file with universal newlines.
func readText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) {
		return "", fmt.Errorf("%s: not UTF-8 text", path)
	}
	return strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\r", "\n"), nil
}

// inlineAssets inlines the stylesheets and <script src> the page links, in
// order, so the output directory needs one file only.
func inlineAssets(page string) (string, error) {
	base := filepath.Dir(page)
	html, err := readText(page)
	if err != nil {
		return "", err
	}
	var ferr error
	inline := func(re *regexp.Regexp, open, close string) func(string) string {
		return func(m string) string {
			text, err := readText(filepath.Join(base, re.FindStringSubmatch(m)[1]))
			if err != nil && ferr == nil {
				ferr = err
			}
			return open + text + close
		}
	}
	html = styleRE.ReplaceAllStringFunc(html, inline(styleRE, "<style>\n", "</style>"))
	html = scriptRE.ReplaceAllStringFunc(html, inline(scriptRE, "<script>\n", "</script>"))
	return html, ferr
}

func captured(work string) (*pycompat.Obj, error) {
	out := pycompat.NewObj()
	for _, k := range keys {
		text, err := readText(filepath.Join(work, k+".txt"))
		if errors.Is(err, os.ErrNotExist) {
			text, err = "", nil
		}
		if err != nil {
			return nil, err
		}
		out.Set(k, text)
	}
	return out, nil
}

// Run builds index.html and dark.html in OUT_DIR.
// Usage: webui-mock WORK OUT_DIR [PAGE]
func Run(args []string, stdout io.Writer) error {
	if len(args) < 2 {
		return fmt.Errorf("%w\n%s", cli.ErrUsage, Usage)
	}
	work, outDir := args[0], args[1]
	page := ""
	if len(args) > 2 {
		page = args[2]
	} else {
		p, err := cli.FindUp(filepath.Join("module", "v3", "webroot", "index.html"))
		if err != nil {
			return err
		}
		page = p
	}
	out, err := captured(work)
	if err != nil {
		return err
	}
	html, err := inlineAssets(page)
	if err != nil {
		return err
	}
	html = strings.Replace(html, "</style>", "*{transition:none!important;animation:none!important}</style>", 1)
	outJSON, err := json.Marshal(out)
	if err != nil {
		return err
	}
	html = strings.Replace(html, "<body>", "<body>"+strings.ReplaceAll(mock, "__OUT__", string(outJSON)), 1)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outDir, "index.html"), []byte(html), 0o644); err != nil {
		return err
	}
	dark := strings.ReplaceAll(html, "@media (prefers-color-scheme:dark)", "@media all")
	if err := os.WriteFile(filepath.Join(outDir, "dark.html"), []byte(dark), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "written", outDir, utf8.RuneCountInString(html))
	return nil
}
