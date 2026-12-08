// Package layer 实现温控配置层（mi_thermald 覆盖目录）与芯片温度阈值（dynamic_tj）。
//
// 本文件只定义对外接口；实现分在 sync.go（同步与恢复）、manifest.go（所有权清单与文件操作）、
// tj.go（芯片阈值）；真机 Sys 实现在 internal/engine/sys.go。
package layer

import (
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/conf"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// Logger 由 engine 提供：写 engine.log（同时标记日志已写、需要检查大小）。
type Logger interface {
	Logf(format string, args ...any)
}

// Sys 封装配置层要用的系统动作，离线测试用模拟实现。
type Sys interface {
	// ThermaldPIDs 等价于 pidof mi_thermald 的输出（升序 PID；无则空）。
	ThermaldPIDs() []int
	// ThermaldToken 返回当前 mi_thermald 实例指纹（PID+启动时间），用于轻量检测服务是否意外重启。
	ThermaldToken() string
	// Setprop 等价于 setprop ctl.restart mi_thermald；失败只影响确认，不中断流程。
	Setprop(key, val string) error
	// Restorecon 等价于 restorecon -RF <目录>，失败忽略。
	Restorecon(dir string)
	// SleepHalfSecond 是服务重启确认循环里的 sleep 0.5（最多 20 次）。
	SleepHalfSecond()
	// Uptime 是开机整秒数（/proc/uptime 首字段），Tj 保险与降频点校正的计时来源。
	Uptime() int64
	// Chattr 等价于 chattr -i <文件>（去掉不可变位），失败忽略。
	Chattr(path string)
	// Chown 等价于 chown root:system，失败忽略。
	Chown(path string)
}

// TJFactory 是出厂芯片阈值（m°C）。
const TJFactory int64 = 95000

// Layer 持有配置层与芯片阈值的全部运行状态，字段名对应 shell 全局变量，供 state.txt 输出。
type Layer struct {
	Env paths.Env
	Log Logger
	Sys Sys
	Cfg *conf.Config // 由 engine 持有并在热重载时整体替换内容

	// ---- 配置层（state.txt 的 layer / layer_set / layer_reload）----
	State         string // LAYER：active | off | skip:<原因> | error:<原因>，初值 off
	Set           string // LAYER_SET：base | nogpu | nochg | nogpu-nochg，未接管为空
	ReloadPending bool   // LAYER_RS_TD=1：服务重启待确认（state 的 layer_reload）

	// ---- 芯片阈值（state.txt 的 tj_* / dyntj / hwtrip / gpu_trip / trip_bad / trip_fixes）----
	TJState   string // TJ_STATE：`off` | `armed` | `guard` | `fault` | `fuse`
	TJNow     *int64 // TJ_NOW：芯片最高温，nil 表示没有有效读数（故障）
	TJCPU     *int64 // TJ_CPU：CPU 核心最高温（供芯片曲线），nil 表示无读数
	TJCTh     int64  // TJC_TH：芯片曲线当前命中档阈值（回差记忆）
	TripBad   int    // TRIP_BAD
	TripFixes int    // TRIP_FIXES
	HWTrip0   string // cpu-hw-trip-0 的 temp 路径（state 的 hwtrip）
	GTrip     string // gpuss-0 的 trip_point_2_temp 路径（state 的 gpu_trip）
	DynTJPath string // thermal_message/dynamic_tj 的实际路径

	lay layerState // 配置层的内部状态（shell 的 LAYER_RS_* / LAYER_FRESH / LAYER_WANT / LAYER_AGE）
	tj  tjState    // 芯片阈值的内部状态（shell 的 TJ_HOT* / TJ_COOL* / TJ_WANT / TRIP_* / 分区列表）
	fs  *fsOps     // 文件操作；nil 用真实实现，离线测试注入失败
}

// New 构造；State 为 off、TJState 为 off。
func New(e paths.Env, log Logger, sys Sys, cfg *conf.Config) *Layer {
	return &Layer{Env: e, Log: log, Sys: sys, Cfg: cfg, State: "off", TJState: "off", DynTJPath: e.Sys(paths.DynTJ),
		tj: tjState{fixGap: 6}}
}

// TJInputs 是 tj_step 每轮需要的主状态机输入。
type TJInputs struct {
	Enable  bool   // ENABLE=1
	Tripped bool   // state=TRIPPED
	TripSrc string // batt | tdie | ""
}
