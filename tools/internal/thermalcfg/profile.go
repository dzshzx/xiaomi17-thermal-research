package thermalcfg

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ProfileError 表示配置未通过格式校验；此时不会写出任何候选目录。
type ProfileError struct{ Msg string }

func (e *ProfileError) Error() string { return e.Msg }

func profileErr(format string, a ...any) error { return &ProfileError{Msg: fmt.Sprintf(format, a...)} }

var headerRE = regexp.MustCompile(`(?m)^\[([^\]\r\n]+)\][ \t]*\r?$`)

// controlFileRE 匹配需要逐字节原样复制的映射表文件名。
var controlFileRE = regexp.MustCompile(`^thermal-(?:map(?:-[a-z]+)?|region-map)\.conf$`)

// IsControlFile 判断是否为无需解码或修补的映射表文件。
func IsControlFile(name string) bool { return controlFileRE.MatchString(name) }

// Block 表示配置文件中的一个 [SECTION]：包含从段头到下一段头前的字节范围，
// 以及解析出的字段映射（重复字段以最后一次出现的值为准）。
type Block struct {
	Name          string
	Start, End    int
	Raw           []byte
	Fields        map[string][]string
	DuplicateKeys []string
}

func checkPlaintext(blob []byte) error {
	if !utf8.Valid(blob) {
		return profileErr("source is not confirmed UTF-8 plaintext")
	}
	if hasControl(blob) {
		return profileErr("source contains binary controls")
	}
	return nil
}

// sectionFields 解析单个配置段正文（跳过段头行）；LF、CRLF 与单独的 CR 均视为行尾，
// `#` 之后的文本视为注释。
func sectionFields(raw []byte) (map[string][]string, []string) {
	fields := map[string][]string{}
	var dups []string
	lines := strings.FieldsFunc(string(raw), func(r rune) bool { return r == '\n' || r == '\r' })
	for _, line := range lines[min(1, len(lines)):] {
		clean, _, _ := strings.Cut(line, "#")
		parts := strings.Fields(clean)
		if len(parts) == 0 {
			continue
		}
		k := parts[0]
		if _, ok := fields[k]; ok {
			dups = append(dups, k)
		}
		fields[k] = slices.Clone(parts[1:])
	}
	return fields, dups
}

// Blocks 将明文配置文件按配置段拆分为 Block 列表。
func Blocks(blob []byte) ([]Block, error) {
	if err := checkPlaintext(blob); err != nil {
		return nil, err
	}
	headers := headerRE.FindAllSubmatchIndex(blob, -1)
	if len(headers) == 0 {
		return nil, profileErr("source lacks profile sections")
	}
	var result []Block
	names := map[string]bool{}
	for i, h := range headers {
		end := len(blob)
		if i+1 < len(headers) {
			end = headers[i+1][0]
		}
		raw := blob[h[0]:end]
		fields, dups := sectionFields(raw)
		name := string(blob[h[2]:h[3]])
		if names[name] {
			return nil, profileErr("duplicate section %s", name)
		}
		names[name] = true
		result = append(result, Block{Name: name, Start: h[0], End: end, Raw: raw, Fields: fields, DuplicateKeys: dups})
	}
	return result, nil
}

// Devices 返回按 `+` 拆分的 device 字段值列表；缺少该字段时返回 `[""]`。
func Devices(b Block) []string {
	return strings.Split(strings.Join(b.Fields["device"], "+"), "+")
}

func ints(b Block, key string) ([]int64, error) {
	vals, ok := b.Fields[key]
	if !ok {
		return nil, profileErr("invalid %s in %s", key, b.Name)
	}
	out := make([]int64, 0, len(vals))
	for _, v := range vals {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, profileErr("invalid %s in %s", key, b.Name)
		}
		out = append(out, n)
	}
	return out, nil
}

func intsOf(b Block, keys ...string) ([][]int64, error) {
	out := make([][]int64, 0, len(keys))
	for _, k := range keys {
		v, err := ints(b, k)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func sameLengths(lists [][]int64) bool {
	for _, l := range lists[1:] {
		if len(l) != len(lists[0]) {
			return false
		}
	}
	return len(lists[0]) > 0
}

func onlyFields(f map[string][]string, allowed ...string) bool {
	for k := range f {
		if !slices.Contains(allowed, k) {
			return false
		}
	}
	return true
}

func is(f map[string][]string, key string, want ...string) bool {
	v, ok := f[key]
	return ok && slices.Equal(v, want)
}

func outside(vals []int64, lo, hi int64) bool {
	return slices.ContainsFunc(vals, func(v int64) bool { return v < lo || v > hi })
}

// cut 返回移除指定配置段字节范围后的 blob 内容。
func cut(blob []byte, remove []Block) []byte {
	var out []byte
	cursor := 0
	for _, b := range remove {
		out = append(out, blob[cursor:b.Start]...)
		cursor = b.End
	}
	return append(out, blob[cursor:]...)
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// ---- 独立 GPU 监控段 ----

var gpuFields = []string{"algo_type", "sensor", "device", "polling", "trig", "clr", "target", "reverse"}

func validateGPU(b Block) error {
	f := b.Fields
	if len(b.DuplicateKeys) > 0 {
		return profileErr("duplicate field in GPU section %s", b.Name)
	}
	if !is(f, "algo_type", "monitor") || !is(f, "sensor", "VIRTUAL-SENSOR-FORMULA") {
		return profileErr("unsupported dedicated GPU controller %s", b.Name)
	}
	if !onlyFields(f, gpuFields...) {
		return profileErr("unknown dedicated GPU fields %s", b.Name)
	}
	v, err := intsOf(b, "trig", "clr", "target")
	if err != nil {
		return err
	}
	if !sameLengths(v) {
		return profileErr("GPU threshold/target length mismatch")
	}
	if len(f["polling"]) != 1 {
		return profileErr("invalid GPU polling")
	}
	if poll, err := ints(b, "polling"); err != nil {
		return err
	} else if poll[0] <= 0 {
		return profileErr("invalid GPU polling")
	}
	if outside(v[2], 0, 17) {
		return profileErr("GPU state outside inspected 0..17 table")
	}
	if rev, ok := f["reverse"]; ok && !slices.Equal(rev, []string{"0"}) && !slices.Equal(rev, []string{"1"}) {
		return profileErr("invalid reverse flag")
	}
	return nil
}

// GPURemoved 表示单个被移除的独立 GPU 监控段。
type GPURemoved struct {
	Section string   `json:"section"`
	SHA256  string   `json:"sha256"`
	Targets []string `json:"targets"`
}

// GPUMixed 表示被保留的、在 device 中同时包含 gpu 与其他设备的混合配置段。
type GPUMixed struct {
	Section string   `json:"section"`
	Devices []string `json:"devices"`
}

// GPUReport 描述单次 GPU 裁剪结果。
type GPUReport struct {
	Removed               []GPURemoved
	RetainedMixed         []GPUMixed
	RemainingSectionCount int
}

// PatchGPU 移除通过校验的 monitor/device=gpu 配置段并保留其余全部字节；
// 同时包含 gpu 与其他设备的混合段会被保留并列入报告。
func PatchGPU(blob []byte) ([]byte, GPUReport, error) {
	src, err := Blocks(blob)
	if err != nil {
		return nil, GPUReport{}, err
	}
	var remove, mixed, before []Block
	for _, b := range src {
		dev := Devices(b)
		switch {
		case slices.Equal(dev, []string{"gpu"}):
			if err := validateGPU(b); err != nil {
				return nil, GPUReport{}, err
			}
			remove = append(remove, b)
			continue
		case slices.Contains(dev, "gpu"):
			mixed = append(mixed, b)
		}
		before = append(before, b)
	}
	out := cut(blob, remove)
	var after []Block
	if len(before) > 0 {
		if after, err = Blocks(out); err != nil {
			return nil, GPUReport{}, err
		}
	}
	if !sameSections(before, after) {
		return nil, GPUReport{}, profileErr("retained section bytes changed")
	}
	for _, b := range after {
		if slices.Equal(Devices(b), []string{"gpu"}) {
			return nil, GPUReport{}, profileErr("dedicated GPU writer still present")
		}
	}
	rep := GPUReport{Removed: []GPURemoved{}, RetainedMixed: []GPUMixed{}, RemainingSectionCount: len(after)}
	for _, b := range remove {
		rep.Removed = append(rep.Removed, GPURemoved{Section: b.Name, SHA256: sha(b.Raw), Targets: b.Fields["target"]})
	}
	for _, b := range mixed {
		rep.RetainedMixed = append(rep.RetainedMixed, GPUMixed{Section: b.Name, Devices: Devices(b)})
	}
	return out, rep, nil
}

func sameSections(a, b []Block) bool {
	return slices.EqualFunc(a, b, func(x, y Block) bool { return x.Name == y.Name && bytes.Equal(x.Raw, y.Raw) })
}

// ---- 有线充电限流段 ----
//
// 仅移除以下两类通过格式校验的配置段：
//   - `algo_type monitor`、`device battery`、`sensor VIRTUAL-SENSOR-FORMULA`
//     （`MONITOR-BAT` 及其带场景前缀的变体：驱动 cooling_device "battery" = wired_ctrl_limit，
//     即 15 档分路电流表）
//   - `algo_type sic`、`device thermal_fcc_override`、`sensor VIRTUAL-SENSOR-FORMULA`
//     （SIC-BAT 及其变体：按机身温度做 PID 控制写入 wired_chg_curr；常规场景下 45.5°C
//     以上限制在 300-1000 mA）
//
// 包含其他充电设备（wireless_charge、wls_*、charger temp、BCL、TEMP_AWARE）的配置段
// 逐字节原样保留。未知结构一律报错。

var (
	monitorFields = gpuFields
	sicFields     = []string{"algo_type", "sensor", "device", "polling", "proportion", "trig", "clr", "target", "ks", "ki", "kc", "max", "min"}
	wired         = []string{"battery", "thermal_fcc_override"}
	otherChargeRE = regexp.MustCompile(`charg|wls|wireless`)
)

func validateBatMonitor(b Block) error {
	f := b.Fields
	if len(b.DuplicateKeys) > 0 {
		return profileErr("duplicate field in battery monitor %s", b.Name)
	}
	if !is(f, "algo_type", "monitor") || !is(f, "sensor", "VIRTUAL-SENSOR-FORMULA") {
		return profileErr("unsupported battery monitor %s", b.Name)
	}
	if !onlyFields(f, monitorFields...) {
		return profileErr("unknown battery monitor fields %s", b.Name)
	}
	v, err := intsOf(b, "trig", "clr", "target")
	if err != nil {
		return err
	}
	if !sameLengths(v) {
		return profileErr("battery monitor threshold/target length mismatch %s", b.Name)
	}
	// target 为 wired_ctrl_limit 档位 * 100（可带 1 位子档位）：实测范围 500..1515
	if outside(v[2], 0, 1600) {
		return profileErr("battery monitor target outside inspected 0..1600 %s", b.Name)
	}
	return nil
}

func validateSicFcc(b Block) error {
	f := b.Fields
	if len(b.DuplicateKeys) > 0 {
		return profileErr("duplicate field in sic section %s", b.Name)
	}
	if !is(f, "algo_type", "sic") || !is(f, "sensor", "VIRTUAL-SENSOR-FORMULA") {
		return profileErr("unsupported sic controller %s", b.Name)
	}
	if !onlyFields(f, sicFields...) {
		return profileErr("unknown sic fields %s", b.Name)
	}
	v, err := intsOf(b, "trig", "clr", "target", "max", "min")
	if err != nil {
		return err
	}
	if !sameLengths(v) {
		return profileErr("sic length mismatch %s", b.Name)
	}
	if outside(append(slices.Clone(v[3]), v[4]...), 0, 30000) {
		return profileErr("sic current bound outside 0..30000 mA %s", b.Name)
	}
	return nil
}

func hasWired(dev []string) bool {
	return slices.ContainsFunc(dev, func(d string) bool { return slices.Contains(wired, d) })
}

// classifyCharge 返回通过校验、待移除的有线充电段，以及包含其他充电设备的保留段。
func classifyCharge(src []Block) (remove, other []Block, err error) {
	for _, b := range src {
		dev := Devices(b)
		switch {
		case slices.Equal(dev, []string{"battery"}):
			err = validateBatMonitor(b)
			remove = append(remove, b)
		case slices.Equal(dev, []string{"thermal_fcc_override"}):
			err = validateSicFcc(b)
			remove = append(remove, b)
		case hasWired(dev):
			err = profileErr("charge device in mixed section: %s", b.Name)
		case slices.ContainsFunc(dev, otherChargeRE.MatchString):
			other = append(other, b)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	return remove, other, nil
}

// ChargeRemoved 表示单个被移除的有线充电段。
type ChargeRemoved struct{ Section, Device, Algo string }

// ChargeReport 描述单次充电配置裁剪结果。
type ChargeReport struct {
	Removed             []ChargeRemoved
	RetainedOtherCharge []string
}

// PatchCharge 移除通过校验的有线充电限流段并保留其余全部字节。
func PatchCharge(blob []byte) ([]byte, ChargeReport, error) {
	src, err := Blocks(blob)
	if err != nil {
		return nil, ChargeReport{}, err
	}
	remove, other, err := classifyCharge(src)
	if err != nil {
		return nil, ChargeReport{}, err
	}
	out := cut(blob, remove)
	if len(remove) > 0 {
		after, err := Blocks(out)
		if err != nil {
			return nil, ChargeReport{}, err
		}
		for _, b := range after {
			if hasWired(Devices(b)) {
				return nil, ChargeReport{}, profileErr("charge section survived patch: %s", b.Name)
			}
		}
	}
	rep := ChargeReport{RetainedOtherCharge: []string{}, Removed: []ChargeRemoved{}}
	for _, b := range remove {
		rep.Removed = append(rep.Removed, ChargeRemoved{Section: b.Name, Device: Devices(b)[0], Algo: b.Fields["algo_type"][0]})
	}
	for _, b := range other {
		rep.RetainedOtherCharge = append(rep.RetainedOtherCharge, b.Name)
	}
	return out, rep, nil
}
