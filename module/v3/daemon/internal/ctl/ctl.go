// Package ctl 实现 `xtcd ctl <命令>`：WebUI、终端与 action.sh 的共用入口，
// 对应 shell 版 ctl.sh 的全部命令（status、snapshot、apply、defaults、list、get、set、各开关、
// freqs、log、alive、version、restart、clean）。命令集、用法文本、输出文案与退出码逐字照抄
// module/v2/ctl.sh：WebUI 与 scripts/test_webui_units.js 按这些文案判断成功失败。
package ctl

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/conf"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

const usageText = `用法: sh ctl.sh <命令>
  status                  打印实时状态
  snapshot                一次打印守护存活、版本、状态、生效配置、配置哈希与频率表（WebUI 用）
  apply KEY=VALUE ...     校验后一次写入多项配置；任一项非法则整批不写（WebUI 用）
  defaults                打印内置默认值（与守护 load_conf 同源）
  list                    打印当前配置
  get <KEY>               读取单项配置
  set <KEY> <VALUE>       写入单项配置
  rt-on | rt-off          开关运行温控曲线
  ch-on | ch-off          开关充电温控曲线
  rt-curve "T:F ..."      设置运行曲线
  ch-curve "T:I ..."      设置充电曲线
  fuse <BATT> [TDIE]      设置保险丝(0.1°C)
  enable <0|1>            总开关
  freqs                   列出运行曲线可选频率档位(Hz)
  freqs6                 列出 Prime 核可选频率档位(Hz)
  boost-on | boost-off   开关系统 boost（独立省电项）
  boostfreqs              列出 boost 专用频率(Hz)
  gpu-on | gpu-off        开关 GPU 上限曲线（默认关闭）
  gpu-curve "T:F ..."      设置 GPU 曲线（温度:频率Hz，0.1°C）
  gpfreqs                 列出 GPU 可选频率档位(Hz)
  tj-on | tj-off          开关配置层与芯片温度阈值（off = 交还原厂）
  gpu-stock-off | gpu-stock-on  移除 / 保留原厂 GPU 限频段（需配置层启用）
  tj-target <m°C>         芯片温度阈值，80000..105000
  tj-guard <m°C>          独立 Tj 保险阈值（须高于目标，<=115000）
  clean                   清理历史版本遗留文件
  log [N]                 查看日志尾部
  alive                   守护存活检查
  version                 打印模块版本（来自 module.prop）
  restart                 重启守护
`

// 简单开关命令：配置项、值、成功文案。set_kv 失败时与 shell 的 `set_kv ... && echo` 一样不出文案、退出码 1。
var toggles = map[string][3]string{
	"rt-on":         {"RUNTIME_ENABLE", "1", "OK 运行温控已开启"},
	"rt-off":        {"RUNTIME_ENABLE", "0", "OK 运行温控已关闭"},
	"ch-on":         {"CHARGE_ENABLE", "1", "OK 充电温控已开启"},
	"ch-off":        {"CHARGE_ENABLE", "0", "OK 充电温控已关闭"},
	"boost-on":      {"BOOST_ENABLE", "1", "OK boost 已启用（保持系统默认）"},
	"boost-off":     {"BOOST_ENABLE", "0", "OK boost 已关闭（守护 2 秒内生效）"},
	"gpu-on":        {"GPU_ENABLE", "1", "OK GPU 曲线已启用"},
	"gpu-off":       {"GPU_ENABLE", "0", "OK GPU 曲线已关闭"},
	"tj-on":         {"TJ_LAYER", "1", "OK 配置层与芯片温度阈值已启用"},
	"tj-off":        {"TJ_LAYER", "0", "OK 已交还原厂（守护下一轮撤下配置层）"},
	"gpu-stock-off": {"GPU_STOCK_OFF", "1", "OK 原厂 GPU 限频将被移除（守护下一轮切换配置层）"},
	"gpu-stock-on":  {"GPU_STOCK_OFF", "0", "OK 原厂 GPU 限频将恢复（守护下一轮切换配置层）"},
}

// 曲线命令：配置项、字符集是否允许 /、非法文案、成功文案前缀。
// 运行曲线是双簇格式 温度:性能核[/Prime核]，校验必须允许 /。
var curveCmds = map[string]struct {
	key, bad, ok string
	slash        bool
}{
	"rt-curve":  {"RUNTIME_CURVE", "曲线格式非法（应为 数字:数字 或 数字:数字/数字，空格分隔）", "OK 运行曲线=", true},
	"ch-curve":  {"CHARGE_CURVE", "曲线格式非法（应为 数字:数字，空格分隔）", "OK 充电曲线=", false},
	"gpu-curve": {"GPU_CURVE", "曲线格式非法（应为 数字:数字，空格分隔）", "OK GPU 曲线=", false},
}

// Run 执行一条命令；返回退出码。
func Run(e paths.Env, args []string, stdout, stderr io.Writer) int {
	c := &ctx{e: e, out: stdout, errw: stderr}
	cmd := ""
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	arg := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	if t, ok := toggles[cmd]; ok {
		return c.setAndSay(t[0], t[1], t[2])
	}
	if cc, ok := curveCmds[cmd]; ok {
		v := arg(0)
		if v == "" {
			return c.usage(1)
		}
		if !onlyChars(v, cc.slash) {
			c.println(cc.bad)
			return 1
		}
		return c.setAndSay(cc.key, v, cc.ok+v)
	}
	switch cmd {
	case "status":
		return c.status()
	case "snapshot":
		c.snapshot()
		return 0
	case "apply":
		if msg, ok := c.setKVMulti(args); !ok {
			c.println(msg)
			return 1
		}
		c.println("OK " + strconv.Itoa(len(args)) + " 项已写入")
		return 0
	case "defaults":
		for _, k := range conf.Keys {
			v, _ := conf.Default(k)
			c.println(k + "=" + v)
		}
		return 0
	case "list":
		if b, err := os.ReadFile(c.confFile()); err == nil {
			c.out.Write(b)
		} else {
			c.println("no config")
		}
		return 0
	case "get":
		// 与守护 load_conf 同一规则：# 开头的行跳过，配置项名两侧空白忽略；值剥掉行尾 # 注释、只去首尾空白
		// （值内部的空格要保留，曲线串靠空格分隔）；空值等同缺项、不覆盖前面的值，同名多处取最后一个非空值。
		// 否则用户把覆盖值写在默认模板的空配置项（如 "FUSE_TEMP="）上方时，守护按覆盖值运行，这里却读出空
		if arg(0) == "" {
			return c.usage(1)
		}
		if v := c.confGet(arg(0)); v != "" {
			c.println(v)
		}
		return 0
	case "set":
		k, v := arg(0), arg(1)
		return c.set(k, v)
	case "enable":
		if v := arg(0); v != "0" && v != "1" {
			c.println("用法: enable <0|1>")
			return 1
		}
		return c.setAndSay("ENABLE", arg(0), "OK ENABLE="+arg(0))
	case "fuse":
		return c.fuse(arg(0), arg(1))
	case "log":
		return c.log(arg(0))
	case "freqs":
		c.printWords(c.freqs0())
		return 0
	case "freqs6":
		c.printWords(c.freqs6())
		return 0
	case "boostfreqs":
		return c.printBoostFreqs()
	case "gpfreqs":
		c.printWords(c.gpuFreqs())
		return 0
	case "tj-target", "tj-guard":
		return c.tjValue(cmd, arg(0))
	case "clean":
		if out := clean(c.e.ModDir); out != "" {
			c.println("已清理:" + out)
		} else {
			c.println("无遗留文件")
		}
		return 0
	case "version":
		return c.version()
	case "alive":
		return c.alive()
	case "restart":
		return c.restart()
	case "", "-h", "--help", "help":
		return c.usage(0)
	}
	c.println("未知命令: " + cmd)
	return c.usage(1)
}

type ctx struct {
	e    paths.Env
	out  io.Writer
	errw io.Writer
}

func (c *ctx) println(s string)    { fmt.Fprintln(c.out, s) }
func (c *ctx) confFile() string    { return c.e.DataFile("config.conf") }
func (c *ctx) stateFile() string   { return c.e.DataFile("state.txt") }
func (c *ctx) usage(rc int) int    { io.WriteString(c.out, usageText); return rc }
func (c *ctx) printWords(s string) { c.printFields(strings.Fields(s)) }
func (c *ctx) printFields(fs []string) {
	for _, f := range fs {
		c.println(f)
	}
}

// setAndSay 等价于 `set_kv K V && echo "<文案>"`：失败时不出文案，退出码 1。
func (c *ctx) setAndSay(k, v, msg string) int {
	if !c.setKV(k, v) {
		return 1
	}
	c.println(msg)
	return 0
}

func (c *ctx) fuse(batt, tdie string) int {
	if batt == "" {
		return c.usage(1)
	}
	for _, x := range []string{batt, tdie} {
		if !allDigits(x) {
			fmt.Fprintln(c.errw, "数值非法（0.1°C 整数）")
			return 1
		}
	}
	if !c.setKV("FUSE_TEMP", batt) {
		fmt.Fprintln(c.errw, "保存失败：电池上限没有写入")
		return 1
	}
	if tdie != "" {
		if !c.setKV("TDIE_FUSE", tdie) {
			fmt.Fprintln(c.errw, "保存失败：电池上限已写入，充电芯片上限没有写入")
			return 1
		}
	}
	die := tdie
	if die == "" {
		die = "不变"
	}
	c.println("OK 保险丝 电池=" + batt + " die=" + die)
	return 0
}

func (c *ctx) tjValue(cmd, v string) int {
	if v == "" || !allDigits(v) {
		c.println("数值非法（m°C 整数）")
		return 1
	}
	// shell 的 [ -ge ] 按十进制比较（前导零照常）；超出整数范围时 test 报错，按不满足处理
	n, err := strconv.ParseInt(v, 10, 64)
	if cmd == "tj-target" {
		if err != nil || !(n >= 80000 && n <= 105000) {
			c.println("范围 80000..105000")
			return 1
		}
		return c.setAndSay("TJ_TARGET", v, "OK TJ_TARGET="+v)
	}
	if err != nil || !(n > 80000 && n <= 115000) {
		c.println("范围 80001..115000")
		return 1
	}
	return c.setAndSay("TJ_GUARD", v, "OK TJ_GUARD="+v)
}

// status 打印 state.txt；还没有时打印 no state yet。
func (c *ctx) status() int {
	if b, err := os.ReadFile(c.stateFile()); err == nil && isFile(c.stateFile()) {
		c.out.Write(b)
	} else {
		c.println("no state yet")
	}
	return 0
}

// set 校验配置项名与值后写入单项配置。
func (c *ctx) set(k, v string) int {
	if k == "" || v == "" {
		return c.usage(1)
	}
	if !keyChars(k) {
		c.println("配置项名只能是大写字母、数字和下划线")
		return 1
	}
	// 反斜杠同样拒绝：配置值不需要它，混进去的转义序列在不同 shell 下含义不一
	if strings.ContainsAny(v, "\"$`\\\n\r") {
		c.println("非法字符（含引号、$、反引号、反斜杠或换行）")
		return 1
	}
	return c.setAndSay(k, v, "OK "+k+"="+v)
}

// printBoostFreqs 每行输出一个 boost 专用频率；一行都没有时退出码 1。
func (c *ctx) printBoostFreqs() int {
	// 输出 boost 专用频率（每行一个）。这些档位不在 scaling_available_frequencies 中，
	// 只在 boost 启用时可用；WebUI 用它给显示加标注，避免用户误以为数值出错。
	// shell 管道末尾是 grep -v '^$'：一行都没有时退出码 1
	fs := c.boostFreqs()
	for _, f := range fs {
		c.println(f)
	}
	if len(fs) == 0 {
		return 1
	}
	return 0
}

// version 打印模块版本与版本号（来自 module.prop）。
func (c *ctx) version() int {
	// 版本号只有一个来源：module.prop。WebUI 运行时取，避免写死在页面里漂移。
	v := propValue(c.e.ModFile("module.prop"), "version")
	code := propValue(c.e.ModFile("module.prop"), "versionCode")
	if v == "" {
		v = "unknown"
	}
	if code == "" {
		code = "0"
	}
	c.println("version=" + v)
	c.println("versionCode=" + code)
	return 0
}

// alive 打印守护是否在运行。
func (c *ctx) alive() int {
	if p, ok := findDaemon(c.e); ok {
		c.println("alive pid=" + strconv.Itoa(p))
	} else {
		c.println("dead")
	}
	return 0
}

// log 等价于 `tail -n "${1:-30}" "$LOG" 2>/dev/null || echo "no log"`。
func (c *ctx) log(nArg string) int {
	if nArg == "" {
		nArg = "30"
	}
	b, err := os.ReadFile(c.e.DataFile("engine.log"))
	out, ok := tailLines(b, nArg)
	if err != nil || !ok {
		c.println("no log")
		return 0
	}
	io.WriteString(c.out, out)
	return 0
}

// tailLines 实现 tail -n 的取尾：N 或 -N 取最后 N 行，+N 从第 N 行起；参数非法返回 false。
// 最后一行没有换行时照样算一行、原样输出。
func tailLines(b []byte, n string) (string, bool) {
	from := false
	switch {
	case strings.HasPrefix(n, "+"):
		from, n = true, n[1:]
	case strings.HasPrefix(n, "-"):
		n = n[1:]
	}
	if n == "" || !allDigits(n) {
		return "", false
	}
	cnt, err := strconv.Atoi(n)
	if err != nil {
		return "", false
	}
	s := string(b)
	var lines []string
	for s != "" {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			lines = append(lines, s)
			break
		}
		lines = append(lines, s[:i+1])
		s = s[i+1:]
	}
	if from {
		if cnt > 0 {
			cnt--
		}
		if cnt > len(lines) {
			cnt = len(lines)
		}
		return strings.Join(lines[cnt:], ""), true
	}
	if cnt > len(lines) {
		cnt = len(lines)
	}
	return strings.Join(lines[len(lines)-cnt:], ""), true
}

// propValue 等价于 `sed -n 's/^<key>=//p' <file> | head -1`。
func propValue(path, key string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range splitLines(b) {
		if v, ok := strings.CutPrefix(line, key+"="); ok {
			return v
		}
	}
	return ""
}

// obsoleteFiles 与 module/v3/clean.sh 的 OBSOLETE_FILES 相同：只删清单内明确列出的文件，
// 模块目录还可能存在 KernelSU 自身的合法文件（disable / skip_mount / sepolicy.rule 等）。清单只增不减。
var obsoleteFiles = []string{"status.sh", "run.sh", "run_core.sh", "run_layer.sh", "webroot/style.css", "webroot/ui.js"}

// clean 等价于 `sh clean.sh "$MODDIR"` 的输出：有删除时为 "cleaned: a b"，否则为空。
func clean(modDir string) string {
	removed := ""
	for _, f := range obsoleteFiles {
		p := modDir + "/" + f
		if _, err := os.Stat(p); err != nil { // [ -e ] 跟随符号链接
			continue
		}
		if err := os.Remove(p); err == nil {
			removed += " " + f
		}
	}
	if removed == "" {
		return ""
	}
	return "cleaned:" + removed
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func keyChars(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !(b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_') {
			return false
		}
	}
	return true
}

func onlyChars(v string, slash bool) bool {
	for i := 0; i < len(v); i++ {
		b := v[i]
		if b >= '0' && b <= '9' || b == ':' || b == ' ' || slash && b == '/' {
			continue
		}
		return false
	}
	return true
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}
