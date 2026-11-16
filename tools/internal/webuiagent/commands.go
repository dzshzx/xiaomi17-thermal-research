package webuiagent

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/page"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/cli"
)

// Usage is the command help.
const Usage = `webui-agent：WebUI 自动化，经 Chrome DevTools 协议读页面的无障碍树，按「角色 + 名字」操作控件、读文字、截图。

给 agent 与验收脚本用。页面的无障碍约定见 docs/module-v2-webui.md「无障碍与自动化」：
能点的都是 button / switch / tab / slider / spinbutton，名字全页不重复；main 的 aria-busy 为 false 表示页面已填好。

连接目标（--endpoint）：
    tcp:127.0.0.1:9222                无头 Chromium（chrome-headless-shell --remote-debugging-port=9222 ...）
    unix:@webview_devtools_remote_PID 手机上真实的模块页面（管理器里打开 WebView 调试后出现的抽象套接字）
    webview                           自动在 /proc/net/unix 里找 webview_devtools_remote_*（真实页面，需 root）
--match 文本：有多个页面时按网址或标题里的文字选一个；仍有多个时取正在显示的那个（退到后台的页面被系统暂停），都不在显示就取第一个。

命令：
    targets                       列出可连接的页面
    tree [--all]                  打印无障碍树（默认略去没有名字的容器）
    click 角色 名字 [--contains]   点击（先滚到可见处，再发真实的鼠标按下与抬起）
    set 角色 名字 值               给输入框或滑块设值并触发 input / change
    text 角色 名字 [--contains]    打印该节点的名字、值、状态与它里面的文字
    wait                          等 main 的 aria-busy 变为 false
    audit                         核对当前画面的无障碍约定：可操作的节点都有名字，同一角色下不重名；不通过时列出问题并以 1 退出
    shot 文件.png [--full]         截图（--full 截整页）
    key 键名                       按一下键盘（Escape、Enter、Tab、ArrowRight 等），发给当前有焦点的元素
    eval 表达式                    在页面里执行 JS 并打印结果
    viewport 宽 高 [倍率]          按手机尺寸模拟视口（CSS 像素；倍率默认 2），只对本次连接有效，配合 script 使用
    scheme light|dark             模拟浅色或深色模式，只对本次连接有效，配合 script 使用
    goto 网址                      打开另一个网址（模拟页用 ?sc= 切换场景）并等页面就绪
    script                        从标准输入逐行读上面的命令（一行一条命令，引号规则同 shell，# 开头为注释；不展开 $ 与反引号，; | & < > ( ) 要放进引号），在同一个连接里依次执行，遇错即停

副作用：click / set / key / eval 会真的操作页面；连的是真实模块页面时，开关与保存会真的写配置。只读命令是
targets、tree、text、wait、audit、shot。本命令不启动浏览器，也不碰模块文件。`

// ==================== audit ====================

var (
	interactiveRoles = []string{"button", "switch", "tab", "slider", "spinbutton", "textbox", "checkbox", "radio", "link", "combobox"}
	namedRoles       = append(slices.Clone(interactiveRoles), "dialog", "alertdialog", "tabpanel", "img", "meter")
)

func domID(n Node) string {
	if n.DOM == 0 {
		return "未知"
	}
	return strconv.FormatInt(n.DOM, 10)
}

// audit returns the number of interactive nodes and the problems. It sees
// the current screen only: while a dialog is open the background is inert
// and not in the tree.
func audit(nodes []Node) (int, []string) {
	var problems, order []string
	seen := map[[2]string]int{}
	count := 0
	for _, n := range nodes {
		if slices.Contains(namedRoles, n.Role) && strings.TrimSpace(n.Name) == "" {
			problems = append(problems, n.Role+" 没有名字（DOM 节点 "+domID(n)+"）")
		}
		if !slices.Contains(interactiveRoles, n.Role) {
			continue
		}
		count++
		k := [2]string{n.Role, n.Name}
		if seen[k] == 0 {
			order = append(order, n.Role+"\x00"+n.Name)
		}
		seen[k]++
	}
	for _, rn := range order {
		role, name, _ := strings.Cut(rn, "\x00")
		if c := seen[[2]string{role, name}]; c > 1 && strings.TrimSpace(name) != "" {
			problems = append(problems, role+" 「"+name+"」有 "+strconv.Itoa(c)+" 个")
		}
	}
	return count, problems
}

// ==================== output ====================

// text is a decoded value as describe prints it: a string as is, anything
// else as JSON.
func text(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func describe(n Node) string {
	s := n.Role + " 「" + n.Name + "」"
	if n.Value != "" && n.Value != nil {
		s += " 值=" + text(n.Value)
	}
	if vt, ok := n.ValueText.(string); ok && vt != "" {
		s += " 读数=" + vt
	} else if !ok && isSet(n.ValueText) {
		s += " 读数=" + text(n.ValueText)
	}
	if n.Desc != "" {
		s += " 说明=" + n.Desc
	}
	for _, k := range stateProps {
		v, ok := n.State[k]
		switch {
		case !ok:
		case v == true || v == "true":
			s += " " + k
		default:
			s += " " + k + "=" + text(v)
		}
	}
	return s
}

func children(nodes []Node) map[string][]Node {
	kids := map[string][]Node{}
	for _, n := range nodes {
		kids[n.Parent] = append(kids[n.Parent], n)
	}
	return kids
}

// innerText is the text of every StaticText under top, in tree order,
// joined with spaces.
func innerText(nodes []Node, top Node) string {
	kids := children(nodes)
	var out []string
	var walk func(Node)
	walk = func(n Node) {
		if n.Role == "StaticText" {
			if t := strings.TrimSpace(n.Name); t != "" {
				out = append(out, t)
			}
		}
		for _, c := range kids[n.ID] {
			walk(c)
		}
	}
	walk(top)
	return strings.Join(out, " ")
}

// printTree prints the tree indented. By default it leaves out containers
// without a name and StaticText already contained in the name above.
func printTree(w io.Writer, nodes []Node, all bool) {
	kids := children(nodes)
	ids := map[string]bool{}
	for _, n := range nodes {
		ids[n.ID] = true
	}
	hidden := func(n Node, above string) bool {
		if n.Role == "StaticText" {
			return strings.Contains(above, strings.TrimSpace(n.Name))
		}
		return slices.Contains([]string{"generic", "none", "GenericContainer"}, n.Role) && n.Name == ""
	}
	var walk func(Node, int, string)
	walk = func(n Node, depth int, above string) {
		if all || !hidden(n, above) {
			fmt.Fprintln(w, strings.Repeat("  ", depth)+describe(n))
			depth++
		}
		next := n.Name
		if next == "" {
			next = above
		}
		for _, c := range kids[n.ID] {
			walk(c, depth, next)
		}
	}
	for _, n := range nodes {
		if !ids[n.Parent] {
			walk(n, 0, "")
		}
	}
}

// ==================== command line ====================

type options struct {
	endpoint, match     string
	contains, all, full bool
}

func parseArgs(argv []string) (options, []string) {
	o := options{endpoint: "tcp:127.0.0.1:9222"}
	var rest []string
	for i := 0; i < len(argv); i++ {
		switch a := argv[i]; a {
		case "--endpoint", "--match":
			v := ""
			if i+1 < len(argv) {
				i++
				v = argv[i]
			}
			if a == "--endpoint" {
				o.endpoint = v
			} else {
				o.match = v
			}
		case "--contains":
			o.contains = true
		case "--all":
			o.all = true
		case "--full":
			o.full = true
		default:
			rest = append(rest, a)
		}
	}
	return o, rest
}

func need(rest []string, n int, usage string) ([]string, error) {
	if len(rest) < n+1 {
		return nil, agentErr("用法：" + usage)
	}
	return rest[1 : n+1], nil
}

type env struct {
	p   *Page
	o   options
	out io.Writer
	in  io.Reader
}

type command func(e env, rest []string) error

var commands map[string]command

func init() {
	commands = map[string]command{
		"tree": cmdTree, "click": cmdClick, "set": cmdSet, "text": cmdText, "wait": cmdWait, "audit": cmdAudit,
		"shot": cmdShot, "eval": cmdEval, "viewport": cmdViewport, "scheme": cmdScheme, "goto": cmdGoto, "key": cmdKey,
		"script": cmdScript,
	}
}

func cmdTree(e env, _ []string) error {
	nodes, err := e.p.nodes()
	if err == nil {
		printTree(e.out, nodes, e.o.all)
	}
	return err
}

func cmdClick(e env, rest []string) error {
	a, err := need(rest, 2, "click 角色 名字")
	if err != nil {
		return err
	}
	n, err := e.p.click(a[0], a[1], e.o.contains)
	if err == nil {
		fmt.Fprintln(e.out, "已点击 "+describe(n))
	}
	return err
}

func cmdSet(e env, rest []string) error {
	a, err := need(rest, 3, "set 角色 名字 值")
	if err != nil {
		return err
	}
	if err := e.p.setValue(a[0], a[1], a[2]); err != nil {
		return err
	}
	n, err := e.p.find(a[0], a[1], false, nil)
	if err == nil {
		fmt.Fprintln(e.out, "已设值 "+describe(n))
	}
	return err
}

func cmdText(e env, rest []string) error {
	a, err := need(rest, 2, "text 角色 名字")
	if err != nil {
		return err
	}
	nodes, err := e.p.nodes()
	if err != nil {
		return err
	}
	n, err := e.p.find(a[0], a[1], e.o.contains, nodes)
	if err != nil {
		return err
	}
	line := describe(n)
	if inner := innerText(nodes, n); inner != "" && inner != n.Name {
		line += " 内容=" + inner
	}
	fmt.Fprintln(e.out, line)
	return nil
}

func cmdWait(e env, _ []string) error {
	if err := e.p.waitIdle(20 * time.Second); err != nil {
		return err
	}
	fmt.Fprintln(e.out, "页面已就绪")
	return nil
}

func cmdAudit(e env, _ []string) error {
	nodes, err := e.p.nodes()
	if err != nil {
		return err
	}
	count, problems := audit(nodes)
	if len(problems) > 0 {
		return agentErr("无障碍核对不通过：\n  " + strings.Join(problems, "\n  "))
	}
	fmt.Fprintln(e.out, "无障碍核对通过："+strconv.Itoa(count)+" 个可操作节点都有名字且不重名")
	return nil
}

func cmdShot(e env, rest []string) error {
	a, err := need(rest, 1, "shot 文件.png")
	if err != nil {
		return err
	}
	if err := e.p.screenshot(a[0], e.o.full); err != nil {
		return err
	}
	fmt.Fprintln(e.out, "已截图 "+a[0])
	return nil
}

func cmdEval(e env, rest []string) error {
	a, err := need(rest, 1, "eval 表达式")
	if err != nil {
		return err
	}
	v, err := e.p.evaluate(a[0])
	if err != nil {
		return err
	}
	if v == nil {
		v = json.RawMessage("null")
	}
	return cli.WriteJSON(e.out, v, "")
}

func cmdViewport(e env, rest []string) error {
	a, err := need(rest, 2, "viewport 宽 高 [倍率]")
	if err != nil {
		return err
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(a[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(a[1]))
	scale, err3 := 2.0, error(nil)
	if len(rest) > 3 {
		scale, err3 = strconv.ParseFloat(strings.TrimSpace(rest[3]), 64)
	}
	if err := errors.Join(err1, err2, err3); err != nil {
		return err
	}
	if err := e.p.s.call(emulation.CommandSetDeviceMetricsOverride, map[string]any{"width": w, "height": h, "deviceScaleFactor": scale, "mobile": true}, nil); err != nil {
		return err
	}
	fmt.Fprintln(e.out, "视口 "+a[0]+"×"+a[1])
	return nil
}

func cmdScheme(e env, rest []string) error {
	a, err := need(rest, 1, "scheme light|dark")
	if err != nil {
		return err
	}
	if err := e.p.s.call(emulation.CommandSetEmulatedMedia, map[string]any{"features": []any{map[string]any{"name": "prefers-color-scheme", "value": a[0]}}}, nil); err != nil {
		return err
	}
	fmt.Fprintln(e.out, "配色 "+a[0])
	return nil
}

func cmdGoto(e env, rest []string) error {
	a, err := need(rest, 1, "goto 网址")
	if err != nil {
		return err
	}
	if err := e.p.s.call(page.CommandNavigate, map[string]any{"url": a[0]}, nil); err != nil {
		return err
	}
	time.Sleep(300 * time.Millisecond)
	if err := e.p.waitIdle(20 * time.Second); err != nil {
		return err
	}
	fmt.Fprintln(e.out, "已打开 "+a[0])
	return nil
}

func cmdKey(e env, rest []string) error {
	a, err := need(rest, 1, "key 键名")
	if err != nil {
		return err
	}
	for _, kind := range []string{"keyDown", "keyUp"} {
		if err := e.p.s.call(input.CommandDispatchKeyEvent, map[string]any{"type": kind, "key": a[0], "code": a[0]}, nil); err != nil {
			return err
		}
	}
	fmt.Fprintln(e.out, "已按键 "+a[0])
	return nil
}

func cmdScript(e env, _ []string) error {
	r := bufio.NewReader(e.in)
	for {
		line, rerr := r.ReadString('\n')
		if line != "" {
			if err := scriptLine(e, line); err != nil {
				return err
			}
		}
		if rerr == io.EOF {
			return nil
		} else if rerr != nil {
			return rerr
		}
	}
}

func scriptLine(e env, line string) error {
	words, err := splitWords(line)
	if err != nil {
		return err
	}
	if len(words) == 0 {
		return nil
	}
	lo, rest := parseArgs(words)
	if len(rest) > 0 && rest[0] == "script" {
		return agentErr("script 里不能再嵌套 script")
	}
	fmt.Fprintln(e.out, "> "+strings.TrimSpace(line))
	o := e.o
	o.contains, o.all, o.full = lo.contains, lo.all, lo.full
	return runCommand(env{e.p, o, e.out, e.in}, rest)
}

func runCommand(e env, rest []string) error {
	if len(rest) == 0 {
		return agentErr("不认识的命令：")
	}
	fn := commands[rest[0]]
	if fn == nil {
		return agentErr("不认识的命令：" + rest[0])
	}
	return fn(e, rest)
}

// Run runs one webui-agent command line.
func Run(args []string, stdout io.Writer) error {
	o, rest := parseArgs(args)
	if len(rest) == 0 {
		return fmt.Errorf("%w\n%s", cli.ErrUsage, Usage)
	}
	if rest[0] == "-h" || rest[0] == "--help" {
		return cli.Help(Usage)
	}
	if rest[0] == "targets" {
		e, err := parseEndpoint(o.endpoint)
		if err != nil {
			return err
		}
		ts, err := listTargets(e)
		if err != nil {
			return err
		}
		for _, t := range ts {
			fmt.Fprintln(stdout, t.Title+"  "+t.URL)
		}
		return nil
	}
	p, err := openPage(o.endpoint, o.match)
	if err != nil {
		return err
	}
	defer p.close()
	return runCommand(env{p, o, stdout, os.Stdin}, rest)
}
