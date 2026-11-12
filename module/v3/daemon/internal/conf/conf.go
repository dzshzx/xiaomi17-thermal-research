// Package conf 是配置约定的唯一实现：内置默认、配置文件解析与回落规则（守护 load_conf）、
// 写入前校验（ctl apply/set 的 conf_check）与配置项清单顺序（defaults / snapshot 的输出顺序）。
//
// 规则逐条照抄 shell 版 run_core.sh 的 load_conf、dec_norm、tj_conf_check 与 ctl.sh 的 conf_check；
// v3 新增 RUNTIME_HYST、GPU_HYST 两项（CPU/GPU 曲线降温回差，0.1°C，0..50，默认 20）。
package conf

import (
	"os"
	"strconv"
	"strings"
)

// Config 是守护加载后的生效配置（数值已按回落规则规范化）。
type Config struct {
	Enable          int64
	RuntimeEnable   int64
	RuntimeTrigger  int64
	RuntimeCurve    string
	RuntimeWithdraw int64
	RuntimeHyst     int64
	BoostEnable     int64
	GPUEnable       int64
	GPUCurve        string
	GPUWithdraw     int64
	GPUHyst         int64
	ChargeEnable    int64
	ChargeClamp     int64
	ChargeCurve     string
	ChargeHyst      int64
	FuseTemp        int64
	TdieFuse        int64
	TdieRearm       int64
	RearmEnable     int64
	RearmTemp       int64
	RearmHold       int64
	Reassert        int64
	TJLayer         int64
	GPUStockOff     int64
	CHGStockOff     int64
	FuseCPUKeep     int64
	TJCurve         string
	TJCurveHyst     int64
	TJTarget        int64
	TJGuard         int64
	TJGuardHold     int64
	TJGuardRearm    int64
	TJGuardCool     int64
}

// Keys 是对外的配置项清单与顺序（ctl defaults / snapshot cf.* 按此顺序输出）。
// 前 31 个与 v2 的 CONF_KEYS 相同，新配置项追加在末尾。
var Keys = []string{
	"ENABLE", "RUNTIME_ENABLE", "RUNTIME_TRIGGER", "RUNTIME_CURVE", "RUNTIME_WITHDRAW", "BOOST_ENABLE",
	"GPU_ENABLE", "GPU_CURVE", "GPU_WITHDRAW", "CHARGE_ENABLE", "CHARGE_CLAMP", "CHARGE_CURVE", "CHARGE_HYST",
	"FUSE_TEMP", "TDIE_FUSE", "TDIE_REARM", "REARM_ENABLE", "REARM_TEMP", "REARM_HOLD", "REASSERT",
	"TJ_LAYER", "GPU_STOCK_OFF", "TJ_TARGET", "TJ_GUARD", "TJ_GUARD_HOLD", "TJ_GUARD_REARM", "TJ_GUARD_COOL",
	"CHG_STOCK_OFF", "FUSE_CPU_KEEP", "TJ_CURVE", "TJ_CURVE_HYST",
	"RUNTIME_HYST", "GPU_HYST",
}

const (
	DefaultRuntimeCurve = "420:0/0 460:3187200/4262400 500:2745600/3859200 540:2227200/3129600 570:1900800/2880000"
	DefaultChargeCurve  = "400:18400 450:8000 480:5000"
)

// Defaults 返回内置默认配置。
func Defaults() Config {
	return Config{
		Enable: 1, RuntimeEnable: 1, RuntimeTrigger: 51000, RuntimeCurve: DefaultRuntimeCurve, RuntimeWithdraw: 570, RuntimeHyst: 20,
		BoostEnable: 1, GPUEnable: 0, GPUCurve: "", GPUWithdraw: 0, GPUHyst: 20,
		ChargeEnable: 1, ChargeClamp: 1, ChargeCurve: DefaultChargeCurve, ChargeHyst: 10,
		FuseTemp: 480, TdieFuse: 850, TdieRearm: 750, RearmEnable: 1, RearmTemp: 430, RearmHold: 120, Reassert: 1,
		TJLayer: 1, GPUStockOff: 1, CHGStockOff: 1, FuseCPUKeep: 1, TJCurve: "", TJCurveHyst: 3000,
		TJTarget: 105000, TJGuard: 107000, TJGuardHold: 4, TJGuardRearm: 95000, TJGuardCool: 60,
	}
}

// Default 返回某配置项的内置默认值文本（ctl defaults 的输出）；未知配置项返回 false。
func Default(key string) (string, bool) {
	d := Defaults()
	m := d.values()
	v, ok := m[key]
	return v, ok
}

// values 把配置按键名转成文本，供 defaults 输出与测试比对。
func (c Config) values() map[string]string {
	i := func(n int64) string { return strconv.FormatInt(n, 10) }
	return map[string]string{
		"ENABLE": i(c.Enable), "RUNTIME_ENABLE": i(c.RuntimeEnable), "RUNTIME_TRIGGER": i(c.RuntimeTrigger),
		"RUNTIME_CURVE": c.RuntimeCurve, "RUNTIME_WITHDRAW": i(c.RuntimeWithdraw), "RUNTIME_HYST": i(c.RuntimeHyst),
		"BOOST_ENABLE": i(c.BoostEnable), "GPU_ENABLE": i(c.GPUEnable), "GPU_CURVE": c.GPUCurve,
		"GPU_WITHDRAW": i(c.GPUWithdraw), "GPU_HYST": i(c.GPUHyst),
		"CHARGE_ENABLE": i(c.ChargeEnable), "CHARGE_CLAMP": i(c.ChargeClamp), "CHARGE_CURVE": c.ChargeCurve, "CHARGE_HYST": i(c.ChargeHyst),
		"FUSE_TEMP": i(c.FuseTemp), "TDIE_FUSE": i(c.TdieFuse), "TDIE_REARM": i(c.TdieRearm),
		"REARM_ENABLE": i(c.RearmEnable), "REARM_TEMP": i(c.RearmTemp), "REARM_HOLD": i(c.RearmHold), "REASSERT": i(c.Reassert),
		"TJ_LAYER": i(c.TJLayer), "GPU_STOCK_OFF": i(c.GPUStockOff), "CHG_STOCK_OFF": i(c.CHGStockOff), "FUSE_CPU_KEEP": i(c.FuseCPUKeep),
		"TJ_CURVE": c.TJCurve, "TJ_CURVE_HYST": i(c.TJCurveHyst), "TJ_TARGET": i(c.TJTarget), "TJ_GUARD": i(c.TJGuard),
		"TJ_GUARD_HOLD": i(c.TJGuardHold), "TJ_GUARD_REARM": i(c.TJGuardRearm), "TJ_GUARD_COOL": i(c.TJGuardCool),
	}
}

// Values 返回按 Keys 顺序的 键=值 文本行（守护生效值）。
func (c Config) Values() []string {
	m := c.values()
	out := make([]string, 0, len(Keys))
	for _, k := range Keys {
		out = append(out, k+"="+m[k])
	}
	return out
}

// Raw 是配置文件的原始键值：同名多处取最后一个非空值，值已剥掉行尾注释并去首尾空白。
// 规则与守护 load_conf 和 ctl get 相同：以 # 开头的行跳过，没有 = 的行跳过，空值等同缺项。
type Raw struct {
	m     map[string]string
	Found bool // 文件存在且可读
}

// Get 返回配置项的原始值；缺项或空值返回 ""。
func (r Raw) Get(key string) string { return r.m[key] }

// ReadRaw 解析配置文件；文件不存在时 Found 为 false、内容为空。
func ReadRaw(path string) Raw {
	r := Raw{m: map[string]string{}}
	b, err := os.ReadFile(path)
	if err != nil {
		return r
	}
	r.Found = true
	for _, line := range strings.Split(string(b), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		k := trimWS(line[:eq])
		v := line[eq+1:]
		if h := strings.IndexByte(v, '#'); h >= 0 {
			v = v[:h]
		}
		v = trimWS(v)
		if v == "" {
			continue
		}
		r.m[k] = v
	}
	return r
}

func trimWS(s string) string { return strings.Trim(s, " \t\r") }

// Load 读取配置文件并按守护的回落规则规范化；文件不存在时返回默认值（仍经 tj 校验）。
func Load(path string) Config {
	return FromRaw(ReadRaw(path))
}

// FromRaw 把原始键值套到默认值上，再逐项校验回落。
func FromRaw(r Raw) Config {
	c := Defaults()
	if !r.Found {
		c.tjCheck()
		return c
	}
	g := func(k string) (string, bool) { v := r.Get(k); return v, v != "" }
	// 布尔开关：非 0/1 回默认
	boolKey := func(k string, dst *int64, def int64) {
		if v, ok := g(k); ok {
			*dst = parseBool(v, def)
		}
	}
	boolKey("ENABLE", &c.Enable, 1)
	boolKey("RUNTIME_ENABLE", &c.RuntimeEnable, 1)
	boolKey("CHARGE_ENABLE", &c.ChargeEnable, 1)
	boolKey("CHARGE_CLAMP", &c.ChargeClamp, 1)
	boolKey("REARM_ENABLE", &c.RearmEnable, 1)
	boolKey("REASSERT", &c.Reassert, 1)
	boolKey("BOOST_ENABLE", &c.BoostEnable, 1)
	boolKey("GPU_ENABLE", &c.GPUEnable, 0)
	boolKey("TJ_LAYER", &c.TJLayer, 1)
	boolKey("GPU_STOCK_OFF", &c.GPUStockOff, 1)
	boolKey("CHG_STOCK_OFF", &c.CHGStockOff, 1)
	boolKey("FUSE_CPU_KEEP", &c.FuseCPUKeep, 1)
	if v, ok := g("RUNTIME_CURVE"); ok {
		c.RuntimeCurve = v
	}
	if v, ok := g("GPU_CURVE"); ok {
		c.GPUCurve = v
	}
	if v, ok := g("CHARGE_CURVE"); ok {
		c.ChargeCurve = v
	}
	if v, ok := g("TJ_CURVE"); ok {
		c.TJCurve = v
	}
	// 回差：非数字回默认，封顶 50
	hyst := func(k string, dst *int64, def, cap int64) {
		if v, ok := g(k); ok {
			n, ok := parseUint(v)
			if !ok {
				n = def
			}
			if n > cap {
				n = cap
			}
			*dst = n
		}
	}
	hyst("CHARGE_HYST", &c.ChargeHyst, 10, 50)
	hyst("RUNTIME_HYST", &c.RuntimeHyst, 20, 50)
	hyst("GPU_HYST", &c.GPUHyst, 20, 50)
	// 非负整数：非数字算 0，0 再回默认（RUNTIME_WITHDRAW、GPU_WITHDRAW 的 0 本身有意义）
	num := func(k string, dst *int64, zeroDef int64) {
		if v, ok := g(k); ok {
			n, ok := parseUint(v)
			if !ok {
				n = 0
			}
			if n == 0 {
				n = zeroDef
			}
			*dst = n
		}
	}
	num("RUNTIME_TRIGGER", &c.RuntimeTrigger, 51000)
	num("RUNTIME_WITHDRAW", &c.RuntimeWithdraw, 0)
	num("FUSE_TEMP", &c.FuseTemp, 480)
	num("TDIE_FUSE", &c.TdieFuse, 850)
	num("TDIE_REARM", &c.TdieRearm, 750)
	num("REARM_TEMP", &c.RearmTemp, 430)
	num("REARM_HOLD", &c.RearmHold, 120)
	num("GPU_WITHDRAW", &c.GPUWithdraw, 0)
	c.tjFromRaw(g)
	c.tjCheck()
	return c
}

// tjFromRaw 读芯片阈值组的原始值，范围关系留给 tjCheck。
func (c *Config) tjFromRaw(g func(string) (string, bool)) {
	// 芯片阈值组：先取原始值（非数字算 0），再由 tjCheck 按范围关系回落
	tjn := func(k string, dst *int64) {
		if v, ok := g(k); ok {
			n, ok := parseUint(v)
			if !ok {
				n = 0
			}
			*dst = n
		}
	}
	if v, ok := g("TJ_CURVE_HYST"); ok {
		n, ok := parseUint(v)
		if !ok {
			n = 3000
		}
		c.TJCurveHyst = n
	}
	tjn("TJ_TARGET", &c.TJTarget)
	tjn("TJ_GUARD", &c.TJGuard)
	tjn("TJ_GUARD_HOLD", &c.TJGuardHold)
	tjn("TJ_GUARD_REARM", &c.TJGuardRearm)
	tjn("TJ_GUARD_COOL", &c.TJGuardCool)
}

// tjCheck 等价于 shell 的 tj_conf_check：非法值回落默认；保险须高于目标、恢复门槛须低于保险。
func (c *Config) tjCheck() {
	if strings.ContainsFunc(c.TJCurve, func(r rune) bool { return !(r >= '0' && r <= '9' || r == ':' || r == '/' || r == ' ') }) {
		c.TJCurve = ""
	}
	if c.TJCurveHyst > 10000 {
		c.TJCurveHyst = 10000
	}
	if !(c.TJTarget >= 80000 && c.TJTarget <= 105000) {
		c.TJTarget = 105000
	}
	if !(c.TJGuard > c.TJTarget && c.TJGuard <= 115000) {
		c.TJGuard = c.TJTarget + 2000
	}
	if !(c.TJGuardRearm >= 60000 && c.TJGuardRearm < c.TJGuard) {
		c.TJGuardRearm = 95000
	}
	if !(c.TJGuardRearm < c.TJGuard) {
		c.TJGuardRearm = c.TJGuard - 2000
	}
	if c.TJGuardHold < 2 {
		c.TJGuardHold = 4
	}
	if c.TJGuardCool < 2 {
		c.TJGuardCool = 60
	}
}

func parseBool(v string, def int64) int64 {
	switch v {
	case "0":
		return 0
	case "1":
		return 1
	}
	return def
}

// parseUint 解析全数字串（允许前导零）；空、含非数字或超出 int64 返回 false。
func parseUint(v string) (int64, bool) {
	if v == "" {
		return 0, false
	}
	for i := 0; i < len(v); i++ {
		if v[i] < '0' || v[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}
