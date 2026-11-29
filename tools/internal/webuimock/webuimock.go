// Package webuimock 构建离线 WebUI 模拟页：在模块页面中注入模拟的 KernelSU 桥接，
// 以便在普通浏览器中查看与操作面板。
//
// 设计原因：WebUI 依赖 KernelSU 注入的 `window.ksu`，而普通浏览器没有真实数据。
// `ksu.exec` 采用回调形式：`ksu.exec(cmd, optsJson, cbName)`，通过
// `window[cbName] = (errno, stdout, stderr)` 回传结果。
//
// 页面仅调用四条命令：`snapshot`（一次获取全部状态、配置、哈希与频点表）、
// `apply KEY=VALUE ...`（原子多键写入）、`defaults`（内置默认值）与 `log N`。
// 模拟桥接在内存中维护 `snapshot` 的 `meta`/`st`/`cf`/`fq` 分组；`apply` 会实际改写
// `cf` 并更新 `meta.conf_sha`（也可选延迟更新 `st.conf_sha`，用于模拟「已保存、尚未生效」）。
//
// 该模拟页仅覆盖已知路径。真实桥接的注入时机、安全区变量、深浅色模式与触控仍需在真实模块页面验收。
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
)

// mock 为注入的桥接脚本；`__OUT__` 将替换为采集到的输出内容。
//
//go:embed mock.html
var mock string

// Usage 为命令帮助文本。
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

// readText 按通用换行规范读取 UTF-8 文本文件。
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

// inlineAssets 按页面引入顺序将样式表与 `<script src>` 内联进页面，使输出目录只需包含单个文件。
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

func captured(work string) (map[string]string, error) {
	out := map[string]string{}
	for _, k := range keys {
		text, err := readText(filepath.Join(work, k+".txt"))
		if errors.Is(err, os.ErrNotExist) {
			text, err = "", nil
		}
		if err != nil {
			return nil, err
		}
		out[k] = text
	}
	return out, nil
}

// Run 在 OUT_DIR 中生成 index.html 与 dark.html。
// 用法：`webui-mock WORK OUT_DIR [PAGE]`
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
