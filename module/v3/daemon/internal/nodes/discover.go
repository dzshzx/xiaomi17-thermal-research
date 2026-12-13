package nodes

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// Zones 按目录名字节序保留全部传感器，芯片保护要检查同类型的每一个节点。
type Zones []Zone

type Zone struct{ Dir, Type string }

func (zones Zones) FindTemp(typ string) string {
	for _, z := range zones {
		if z.Type == typ {
			return z.Dir + "/temp"
		}
	}
	return ""
}

// Cdevs 按 type 取名字字节序最靠前的冷却设备。
func Cdevs(e paths.Env) map[string]string {
	dirs := make(map[string]string)
	for _, d := range globSorted(e.Sys(paths.ThermalZones) + "/cooling_device*") {
		if t, ok := ReadValue(d + "/type"); ok && dirs[t] == "" {
			dirs[t] = d
		}
	}
	return dirs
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
func ZoneTypes(e paths.Env) Zones {
	var out Zones
	for _, z := range globSorted(e.Sys(paths.ThermalZones) + "/thermal_zone*") {
		t, _ := ReadValue(z + "/type")
		out = append(out, Zone{z, t})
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
