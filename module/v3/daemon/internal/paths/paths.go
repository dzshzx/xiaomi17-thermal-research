// Package paths 集中定义守护用到的设备节点路径与运行目录。
//
// 设备节点只写内核固定的绝对路径；编号随重启变化的节点（thermal_zone、cooling_device、
// 充电投票台账）不在这里，由 nodes 包按 type 或 glob 动态发现。
// XTC_SYSROOT 把全部绝对路径挂到一个假目录下，只供离线测试；真机不设置。
package paths

import (
	"os"
	"path/filepath"
	"strings"
)

// 固定节点（不带 sysroot 前缀，用 Env.Sys 取实际路径）。
const (
	TM           = "/sys/class/thermal/thermal_message"
	NoLimit      = TM + "/cpu_nolimit_temp"
	SConfig      = TM + "/sconfig"
	DynTJ        = TM + "/dynamic_tj"
	WTR          = "/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove"
	WCtrl        = "/sys/class/xm_power/charger/charger_thermal/wired_ctrl_limit"
	BattTemp     = "/sys/class/power_supply/battery/temp"
	BattUA       = "/sys/class/power_supply/battery/current_now"
	USBOnline    = "/sys/class/power_supply/usb/online"
	WLOnline     = "/sys/class/power_supply/wireless/online"
	USBUV        = "/sys/class/power_supply/usb/voltage_now"
	USBUA        = "/sys/class/power_supply/usb/current_now"
	CPTdie       = "/sys/class/xm_power/cp_master/tdie"
	CPVbus       = "/sys/class/xm_power/cp_master/vbus"
	CPIbus       = "/sys/class/xm_power/cp_master/ibus"
	Boost        = "/sys/devices/system/cpu/cpufreq/boost"
	P0Max        = "/sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq"
	P0Min        = "/sys/devices/system/cpu/cpufreq/policy0/scaling_min_freq"
	P6Max        = "/sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq"
	P6Min        = "/sys/devices/system/cpu/cpufreq/policy6/scaling_min_freq"
	P0Avail      = "/sys/devices/system/cpu/cpufreq/policy0/scaling_available_frequencies"
	P6Avail      = "/sys/devices/system/cpu/cpufreq/policy6/scaling_available_frequencies"
	P6BoostFq    = "/sys/devices/system/cpu/cpufreq/policy6/scaling_boost_frequencies"
	GPUMax       = "/sys/class/kgsl/kgsl-3d0/max_gpuclk"
	GPUAvail     = "/sys/class/kgsl/kgsl-3d0/gpu_available_frequencies"
	ThermalZones = "/sys/class/thermal"
	ProcMounts   = "/proc/mounts"
	ProcUptime   = "/proc/uptime"
	Proc         = "/proc"

	DefaultData      = "/data/adb/xiaomi_charge_thermal"
	DefaultModDir    = "/data/adb/modules/xiaomi17_charge_thermal"
	DefaultLayerDst  = "/data/vendor/thermal/config"
	DefaultLayerOdm  = "/odm/etc"
	DefaultLayerPeer = "/data/adb/modules/Eclipse"
)

// ObsoleteFiles 是模块目录里已知的废弃文件，守护启动时（engine）与 ctl clean 都按它清理。只删清单内明确列出的文件：
// 模块目录还可能存在 KernelSU 自身的合法文件（disable / skip_mount / sepolicy.rule 等）。清单只增不减。
var ObsoleteFiles = []string{"status.sh", "run.sh", "run_core.sh", "run_layer.sh", "webroot/style.css", "webroot/ui.js", "clean.sh"}

// CleanObsolete 删掉模块目录里 ObsoleteFiles 列出的文件，有删除时返回 "cleaned: a b"（按清单顺序），否则为空。
// 按 Lstat 判断：悬空的符号链接也删，目录一律不删。
func CleanObsolete(modDir string) string {
	removed := removeFiles(modDir, ObsoleteFiles)
	if len(removed) == 0 {
		return ""
	}
	return "cleaned: " + strings.Join(removed, " ")
}

// removeFiles 按 names 的顺序删除 dir 下的文件，返回删掉的名字；不存在的与目录跳过。
func removeFiles(dir string, names []string) []string {
	var removed []string
	for _, f := range names {
		p := filepath.Join(dir, f)
		st, err := os.Lstat(p)
		if err != nil || st.IsDir() {
			continue
		}
		if os.Remove(p) == nil {
			removed = append(removed, f)
		}
	}
	return removed
}

// Env 是一次运行的目录约定。
type Env struct {
	Sysroot string // XTC_SYSROOT：绝对路径前缀，空表示真机
	Data    string // XTC_DATA：数据目录（配置、状态、日志、锁）
	ModDir  string // XTC_MODDIR：模块目录（载荷、标定表、module.prop）
	// 配置层三处目录：与 shell 版相同的环境变量名，未设置时取 sysroot 下的默认位置
	LayerDst  string
	LayerOdm  string
	LayerPeer string
	// ToolBin 是外部命令模拟程序目录（XTC_TOOLBIN，只供离线测试）。设置了就只执行该目录下的同名
	// 命令；没有对应模拟程序时宁可不执行，也不落到宿主 PATH 上（手机上的 Android 与 Debian 都能看到真实的
	// /system/bin，2026-10-30 两次把真实 mi_thermald 重启）。
	ToolBin string
}

// FromEnv 读环境变量；modDir 为空时用默认模块目录。
func FromEnv(modDir string) Env {
	e := Env{Sysroot: os.Getenv("XTC_SYSROOT"), ToolBin: os.Getenv("XTC_TOOLBIN")}
	e.Data = envOr("XTC_DATA", DefaultData)
	if modDir == "" {
		modDir = DefaultModDir
	}
	e.ModDir = envOr("XTC_MODDIR", modDir)
	// 模块目录必须是绝对路径：守护身份按 argv[0] 与它比较，restart 用它拉起 xtcd（相对路径会走 PATH 查找）
	if abs, err := filepath.Abs(e.ModDir); err == nil {
		e.ModDir = abs
	}
	e.LayerDst = envOr("XTC_LAYER_DST", e.Sys(DefaultLayerDst))
	e.LayerOdm = envOr("XTC_LAYER_ODM", e.Sys(DefaultLayerOdm))
	e.LayerPeer = envOr("XTC_LAYER_PEER", e.Sys(DefaultLayerPeer))
	return e
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// Sys 把固定绝对路径挂到 sysroot 下；sysroot 为空时原样返回。
func (e Env) Sys(abs string) string {
	if e.Sysroot == "" {
		return abs
	}
	return filepath.Join(e.Sysroot, abs)
}

// DataFile 返回数据目录下的文件路径。
func (e Env) DataFile(name string) string { return filepath.Join(e.Data, name) }

// ModFile 返回模块目录下的文件路径。
func (e Env) ModFile(name string) string { return filepath.Join(e.ModDir, name) }

// DaemonBinary 是模块目录里守护二进制的文件名。
const DaemonBinary = "xtcd"
