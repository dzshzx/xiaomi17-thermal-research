package nodes

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// FindZone 按 type 找 thermal_zone，返回其 temp 节点路径；找不到返回空串。
// 遍历顺序与 shell glob 相同（按名字字节序），取第一个匹配。
func FindZone(e paths.Env, typ string) string {
	for _, z := range globSorted(e.Sys(paths.ThermalZones) + "/thermal_zone*") {
		if t, _ := ReadValue(z + "/type"); t == typ {
			return z + "/temp"
		}
	}
	return ""
}

// FindCdev 按 type 找 cooling_device，返回设备目录；找不到返回空串。
func FindCdev(e paths.Env, typ string) string {
	for _, d := range globSorted(e.Sys(paths.ThermalZones) + "/cooling_device*") {
		if t, _ := ReadValue(d + "/type"); t == typ {
			return d
		}
	}
	return ""
}

// FindVote 定位充电投票台账 <随机>/<随机>/business-votable/curr_max：
// 两段目录名每次开机随机化，必须 glob；要求是目录且 status 可读。找不到返回空串。
func FindVote(e paths.Env) string {
	for _, d := range globSorted(e.Sys("/dev") + "/*/*/business-votable/curr_max") {
		if IsDir(d) && Readable(d+"/status") {
			return d
		}
	}
	return ""
}

// ZoneTypes 列出全部 thermal_zone 目录及其 type（按名字字节序），供 discover_tj 筛选。
func ZoneTypes(e paths.Env) [][2]string {
	var out [][2]string
	for _, z := range globSorted(e.Sys(paths.ThermalZones) + "/thermal_zone*") {
		t, _ := ReadValue(z + "/type")
		out = append(out, [2]string{z, t})
	}
	return out
}

// Uptime 读 /proc/uptime 首字段的整秒数；读不到为 0。
func Uptime(e paths.Env) int64 {
	v, ok := ReadValue(e.Sys(paths.ProcUptime))
	if !ok {
		return 0
	}
	f := strings.Fields(v)
	if len(f) == 0 {
		return 0
	}
	s := f[0]
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func globSorted(pattern string) []string {
	m, _ := filepath.Glob(pattern)
	return m // filepath.Glob 已按目录项名字排序
}
