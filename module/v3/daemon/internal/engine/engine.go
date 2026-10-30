// Package engine 是守护主循环：单实例锁、节点发现、每轮两秒等待加工作、保险丝、boost、
// 配置层与芯片阈值、CPU/GPU 曲线、充电曲线、状态文件、状态机与退出清理。
// 对应 shell 版 run.sh 的启动段与主循环，日志文案与 state.txt 键名顺序与 shell 版相同。
//
// 文件划分：engine.go（Options、Engine、New、Run）、startup.go（锁、启动、退出清理）、
// loop.go（每轮 ①..⑤）、runtime.go（CPU/GPU 曲线与冷却设备动作）、charge.go（充电动作）、
// statefile.go（state.txt）、log.go（engine.log）、sys.go（配置层要用的系统动作）。
package engine

import (
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/body"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/conf"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/layer"
	"github.com/dzshzx/xiaomi17-thermal-research/module/v3/daemon/internal/paths"
)

// Options 由 cmd/xtcd 从环境变量读出；真机只设 Env。
type Options struct {
	Env       paths.Env
	TickMS    int    // XTC_TICK_MS：每轮等待毫秒数，默认 2000；0 表示不等待（测试），启动段的等待也一并跳过
	MaxTicks  int    // XTC_MAX_TICKS：跑满后正常退出（走 cleanup），0 为无限
	NodeWaitS int    // XTC_NODE_WAIT_S：启动时等待 WTR 节点的最长秒数，默认 180
	StepDir   string // XTC_STEP_DIR：对拍步进目录（只供测试）：第 k 轮开始前等 step-k 出现，做完写 done-k
	V2Compat  bool   // XTC_V2_COMPAT=1：只供对拍的 v2 行为开关（配置层切换仍排在 tj_step 前、每轮写 WTR 并读 CP 节点）
	Stderr    io.Writer
	Sys       layer.Sys // 配置层要用的系统动作；nil 为真机实现（测试注入替身，避免调用 setprop/restorecon）
}

// Engine 持有守护全部运行状态；字段名对应 shell 全局变量（注释里标原名）。
type Engine struct {
	o     Options
	env   paths.Env
	cfg   conf.Config // 由 layer 共享指针；热重载时整体替换内容
	l     *layer.Layer
	sleep func(time.Duration)
	now   func() time.Time
	pid   int

	// 由 New 填好的路径
	confPath, logPath, pidPath, statePath, lockDir string

	// 标定表（freq_table.conf / gpu_freq_table.conf，缺失时回退 sysfs 可用频率）
	tabF0, tabF6, tabG0 []int64

	// 配置变更检测（CONF_MT）：v3 用完整 ModTime 比较，不只比秒
	confMT    time.Time
	confFound bool
	confSHA   string // CONF_SHA

	// layerWantReset：配置重载后要求配置层下一轮立即同步（shell 清空 LAYER_WANT）
	layerWantReset bool

	logDirty bool // LOG_DIRTY

	// 节点（discover）
	zPA1, zCT, zPA2, zQT, zWT, zBT, zCU string
	cdL0, cdL1, cdGPU, vote             string

	// 主循环状态
	state       string // IDLE | ARMED | TRIPPED
	hold, miss  int
	rtRel       bool   // RT_REL
	rtActive    bool   // RT_ACTIVE
	rtDesc      string // RT_DESC
	rtLast      string // RT_LAST
	chMode      string // CH_MODE
	chBand      int    // CH_BAND
	chBandSet   bool   // CH_BAND 非空
	chBandCurve string // CH_BAND_CURVE
	tripReason  string // TRIP_REASON
	tripSrc     string // TRIP_SRC
	boostActive bool   // BOOST_ACTIVE
	boostWarn   string // BOOST_WARN
	voteWarned  bool   // VOTE_WARNED
	limitWarned bool   // v3：本次连续限流失败已记过日志（成功或走其他分支后清除）
	chgHeld     string // v3：配置层保留原厂充电段的原因（空 = 模块可以接管充电），只在变化时记日志
	gpuActive   bool   // GPU_ACTIVE
	gpuDesc     string // GPU_DESC
	gpuLast     string // GPU_LAST
	bindAge     int    // BIND_AGE
	nlBind      string // NL_BIND（空表示未取到，下一轮重查）

	// v3 回差记忆（state.txt 的 rt_hyst_th / gpu_hyst_th）
	rtHystTh, gpuHystTh       int64
	rtHystCurve, gpuHystCurve string

	// 本轮读数
	t, cp   *int64 // T（电池 0.1°C）、CP（tdie 0.1°C）
	usb     string // power_supply/usb/online 原值
	unplug  bool   // v3：未接电（usb 不是 1 且非 V2Compat），充电恢复动作读回不同才写
	cpRead  bool   // 本轮是否读了 CP 节点（state 的 tdie/cp_vbus/cp_ibus 未读时留空）
	sensors [7]*int64
	body    int64
	dirs    [5]int64

	// 包内接缝：默认接到 layer / body 的真实实现，测试可替换以观察或注入
	cpuMax    func() *int64                  // tj_cpu_max_v
	layerTick func(want bool, set string)    // layer_tick
	tjStep    func(in layer.TJInputs)        // tj_step
	bodyCalc  func(body.Sensors) body.Result // calc_body 的公式部分
}

// 启动段返回值：startOK 继续进入主循环；startOther 已有实例（进程退出码 0）；其余为退出码。
const (
	startOK    = 0
	startFatal = 1
	startOther = -1
)

// New 构造引擎，不触碰任何文件；Start 才开始启动段。
func New(o Options) (*Engine, error) {
	if o.Stderr == nil {
		o.Stderr = io.Discard
	}
	e := &Engine{o: o, env: o.Env, cfg: conf.Defaults(), sleep: time.Sleep, now: time.Now, pid: os.Getpid()}
	if o.TickMS == 0 {
		e.sleep = func(time.Duration) {}
	}
	e.confPath = e.env.DataFile("config.conf")
	e.logPath = e.env.DataFile("engine.log")
	e.pidPath = e.env.DataFile("engine.pid")
	e.statePath = e.env.DataFile("state.txt")
	e.lockDir = e.env.DataFile("daemon.lock")
	sys := o.Sys
	if sys == nil {
		sys = &realSys{env: e.env, sleep: func(d time.Duration) { e.sleep(d) }}
	}
	e.l = layer.New(e.env, e, sys, &e.cfg)
	e.cpuMax, e.layerTick, e.tjStep, e.bodyCalc = e.l.CPUMax, e.l.Tick, e.l.TJStep, body.Calc
	// 主循环初值（run.sh「state=IDLE」一段）
	e.state = "IDLE"
	// RT_REL=1：上一实例可能被强杀而留下 cpu_nolimit_temp 放宽；首轮按"交还未确认"只撤豁免（不碰冷却设备），
	// 运行曲线生效时由正常路径接管清零
	e.rtRel = true
	e.rtDesc = "off"
	e.chMode = "original"
	e.gpuDesc = "off"
	e.logDirty = true
	return e, nil
}

// Layer 返回配置层对象（测试读状态用）。
func (e *Engine) Layer() *layer.Layer { return e.l }

// Run 执行守护直到退出；返回进程退出码（与 shell 版一致：0 正常或已有实例，1 启动失败）。
func Run(o Options) int {
	e, err := New(o)
	if err != nil {
		return 1
	}
	// 启动段不接管信号：与 shell 相同，trap 在启动段之后才设置，期间收到 TERM 按默认动作结束
	switch rc := e.Start(); rc {
	case startOK:
	case startOther:
		return 0
	default:
		return rc
	}
	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(sigc)
	// shell 版的 trap 挂在 EXIT 上，任何方式退出都会撤销放宽；Go 的 panic 也要走同一条退出清理
	rc := 0
	defer func() {
		if r := recover(); r != nil {
			rc = 1
			e.Logf("panic: %v", r)
			func() {
				defer func() { recover() }()
				e.Stop()
			}()
			os.Exit(rc)
		}
	}()
	for n := 0; o.MaxTicks == 0 || n < o.MaxTicks; n++ {
		if e.wait(sigc) {
			break
		}
		if o.StepDir != "" && stepWait(o.StepDir, n+1, sigc) {
			break
		}
		stop := e.Tick()
		if o.StepDir != "" && !stop {
			stepDone(o.StepDir, n+1) // 本轮中途退出（模块目录消失）时与 shell 一样不写完成标记
		}
		if stop {
			break
		}
	}
	e.Stop()
	return 0
}

// stepWait 等对拍脚本放行第 k 轮（step-k 文件出现）；信号到来返回 true。
func stepWait(dir string, k int, sigc <-chan os.Signal) bool {
	p := filepath.Join(dir, "step-"+strconv.Itoa(k))
	for {
		if _, err := os.Stat(p); err == nil {
			return false
		}
		select {
		case <-sigc:
			return true
		case <-time.After(time.Millisecond):
		}
	}
}

func stepDone(dir string, k int) {
	f, err := os.Create(filepath.Join(dir, "done-"+strconv.Itoa(k)))
	if err == nil {
		f.Close()
	}
}

// wait 是每轮开头的 sleep 2；信号到来时提前返回 true。
func (e *Engine) wait(sigc <-chan os.Signal) bool {
	if e.o.TickMS <= 0 {
		select {
		case <-sigc:
			return true
		default:
			return false
		}
	}
	tm := time.NewTimer(time.Duration(e.o.TickMS) * time.Millisecond)
	defer tm.Stop()
	select {
	case <-sigc:
		return true
	case <-tm.C:
		return false
	}
}
