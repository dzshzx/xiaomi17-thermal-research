// Package webuivd 在手机的后台虚拟屏幕上运行模块页面，使 webui-agent 在不占用手机主屏的情况下
// 操作页面并截图。
//
// 设计原因：模块页面退到后台后，系统会暂停其 WebView，导致 webui-agent 无法连接；
// 若让页面一直留在前台则会占用手机。参考开源项目 Eta 的虚拟屏实现（github.com/Mangi-11/Eta），
// 由特权进程创建一个带独立焦点的受信任虚拟屏，既不抢占主屏焦点也不弹出输入法
// （见 `scripts/vdisplay/VdHold.java`）。页面在该虚拟屏上视为正在显示，而主屏可照常使用其他应用。
//
// 本命令运行在手机的 Debian 环境中（通过 `sudo nsenter` 进入 Android 侧，需要免密 sudo）。
// 直接在 Android root shell 中运行的分支已编写但尚未实际运行验证。
package webuivd

import (
	"regexp"
	"strconv"
	"strings"
)

// 本文件各函数负责解析系统输出；对应单元测试在 webuivd_test.go。

// parseDisplayID 从 `cmd display get-displays` 输出中查找指定名称的虚拟屏 ID；未找到时 ok 为 false。
func parseDisplayID(text, name string) (int, bool) {
	m := regexp.MustCompile(`Display id (\d+): DisplayInfo\{"` + regexp.QuoteMeta(name) + `"`).FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}

// parseWebUIIntent 从 `dumpsys activity activities` 中提取管理器打开模块页面所用 Intent 的
// 组件名与 data URL。管理器会混淆组件名且 URL 带有动态令牌，两者均无法预先写死，
// 因此直接从已打开的页面记录中复制。
func parseWebUIIntent(text, module string) (comp, data string, ok bool) {
	re := regexp.MustCompile(`Intent \{[^}]*dat=(ksu://webui\?id=` + regexp.QuoteMeta(module) + `[^ }]*)[^}]*cmp=([^ }]+)`)
	m := re.FindStringSubmatch(text)
	if m == nil {
		return "", "", false
	}
	return m[2], m[1], true
}

// envKeys 是 app_process 所需的环境变量：从 Debian 切入的 shell 缺少这些变量，
// 因此从 system_server 的环境中复制。
var envKeys = []string{"ANDROID_ROOT", "ANDROID_DATA", "ANDROID_ART_ROOT", "ANDROID_I18N_ROOT", "ANDROID_TZDATA_ROOT", "ANDROID_STORAGE",
	"ANDROID_ASSETS", "BOOTCLASSPATH", "DEX2OATBOOTCLASSPATH", "SYSTEMSERVERCLASSPATH", "STANDALONE_SYSTEMSERVER_JARS"}

// parseEnviron 从 NUL 分隔的 `/proc/<pid>/environ` 中挑选 app_process 所需变量并拼接为 sh 的 export 语句。
func parseEnviron(raw string) string {
	var out []string
	for _, item := range strings.Split(raw, "\x00") {
		key, value, sep := strings.Cut(item, "=")
		if sep && contains(envKeys, key) && !strings.Contains(value, "'") {
			out = append(out, "export "+key+"='"+value+"'")
		}
	}
	return strings.Join(out, "; ")
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var (
	sizeRE    = regexp.MustCompile(`Physical size: (\d+)x(\d+)`)
	densityRE = regexp.MustCompile(`Physical density: (\d+)`)
)

// parseSizeDensity 从 `wm size` 与 `wm density` 输出中解析物理宽高与像素密度（忽略 Override 行）。
func parseSizeDensity(sizeText, densityText string) (w, h, dpi int, err error) {
	s := sizeRE.FindStringSubmatch(sizeText)
	d := densityRE.FindStringSubmatch(densityText)
	if s == nil || d == nil {
		return 0, 0, 0, vdErr("读不到实体屏的尺寸或密度")
	}
	w, _ = strconv.Atoi(s[1])
	h, _ = strconv.Atoi(s[2])
	dpi, _ = strconv.Atoi(d[1])
	return w, h, dpi, nil
}

var (
	displayHeadRE = regexp.MustCompile(`(?m)^Display #`)
	topResumedRE  = regexp.MustCompile(`topResumedActivity=ActivityRecord\{\S+ \S+ (\S+)`)
)

// topActivity 返回 `dumpsys activity activities` 中指定屏幕最顶层的页面组件名；无页面时返回空字符串。
func topActivity(text string, displayID int) string {
	start := regexp.MustCompile(`(?m)^Display #` + strconv.Itoa(displayID) + ` `).FindStringIndex(text)
	if start == nil {
		return ""
	}
	// 块范围一直延伸到下一块以 Display 开头的行。搜索起点放在头部末尾的空格上，
	// 以免 `^` 在首字节处再次匹配当前行头。
	block := text[start[0]:]
	from := start[1] - 1
	if next := displayHeadRE.FindStringIndex(text[from:]); next != nil {
		block = text[start[0] : from+next[0]]
	}
	m := topResumedRE.FindStringSubmatch(block)
	if m == nil {
		return ""
	}
	return m[1]
}

// Frame 表示窗口的触控区域：左、上、右、下坐标。
type Frame [4]int

// windowFrame 返回 `dumpsys input` 中指定屏幕上页面窗口的触控区域；
// 窗口不存在或尚不可见时 ok 为 false。页面入场动画期间触控区域会随缩放变化，
// 此时点击会偏离页面上的目标位置。
func windowFrame(text string, displayID int, comp string) (Frame, bool) {
	pkg, name, _ := strings.Cut(comp, "/")
	full := pkg + "/" + name
	if strings.HasPrefix(name, ".") {
		full = pkg + "/" + pkg + name
	}
	re := regexp.MustCompile(`name=\S+ ` + regexp.QuoteMeta(full) + `, id=\d+, displayId=` + strconv.Itoa(displayID) +
		`, inputConfig=([^,]*),.*?frame=\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]`)
	m := re.FindStringSubmatch(text)
	if m == nil || strings.Contains(m[1], "NOT_VISIBLE") {
		return Frame{}, false
	}
	var f Frame
	for i := range f {
		f[i], _ = strconv.Atoi(m[i+2])
	}
	return f, true
}

var tokenRE = regexp.MustCompile(`token=[0-9A-Za-z]+`)

// mask 脱敏模块页面 URL 中的令牌参数。
func mask(text string) string { return tokenRE.ReplaceAllString(text, "token=…") }
