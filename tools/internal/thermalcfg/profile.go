package thermalcfg

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

// ProfileError is a profile that fails a schema check; no candidate is written.
type ProfileError struct{ Msg string }

func (e *ProfileError) Error() string { return e.Msg }

func profileErr(format string, a ...any) error { return &ProfileError{Msg: fmt.Sprintf(format, a...)} }

var headerRE = regexp.MustCompile(`(?m)^\[([^\]\r\n]+)\][ \t]*\r?$`)

// controlFileRE names the map files that are copied byte for byte.
var controlFileRE = regexp.MustCompile(`^thermal-(?:map(?:-[a-z]+)?|region-map)\.conf$`)

// IsControlFile reports a map file that is never decoded or patched.
func IsControlFile(name string) bool { return controlFileRE.MatchString(name) }

// Block is one [SECTION] of a profile: its byte range from the header to the
// next header, and its fields (the last value of a repeated field wins).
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

// sectionFields parses one section body (the header line is skipped); text
// after # is a comment.
func sectionFields(raw []byte) (map[string][]string, []string) {
	fields := map[string][]string{}
	var dups []string
	lines := pycompat.SplitLines(string(raw))
	for _, line := range lines[min(1, len(lines)):] {
		clean, _, _ := strings.Cut(line, "#")
		parts := pycompat.Fields(clean)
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

// Blocks splits a plaintext profile into its sections.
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

// Devices is the device field split on '+'; a section without one gives [""].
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
		n, err := pycompat.ParseInt(v)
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

// cut returns blob without the byte ranges of the given sections.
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

// ---- dedicated GPU monitors ----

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

// GPURemoved is one removed dedicated GPU monitor.
type GPURemoved struct {
	Section, SHA256 string
	Targets         []string
}

// GPUMixed is a retained section that names gpu among other devices.
type GPUMixed struct {
	Section string
	Devices []string
}

// GPUReport describes one GPU patch.
type GPUReport struct {
	Removed               []GPURemoved
	RetainedMixed         []GPUMixed
	RemainingSectionCount int
}

// Obj is the report as the manifest writes it.
func (r GPUReport) Obj() *pycompat.Obj {
	removed := []any{}
	for _, x := range r.Removed {
		removed = append(removed, pycompat.NewObj("section", x.Section, "sha256", x.SHA256, "targets", x.Targets))
	}
	mixed := []any{}
	for _, x := range r.RetainedMixed {
		mixed = append(mixed, pycompat.NewObj("section", x.Section, "devices", x.Devices))
	}
	return pycompat.NewObj("removed", removed, "retained_mixed_gpu_sections", mixed,
		"non_gpu_sections_byte_identical", true, "remaining_section_count", r.RemainingSectionCount)
}

// PatchGPU removes the validated monitor/device=gpu sections and keeps every
// other byte; sections that name gpu with other devices are kept and listed.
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
	rep := GPUReport{RemainingSectionCount: len(after)}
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

// ---- wired-charge throttles ----
//
// Removed are only two kinds of validated sections:
//   - algo_type monitor, device battery, sensor VIRTUAL-SENSOR-FORMULA
//     (MONITOR-BAT and scene-prefixed variants: drives cooling_device
//     "battery" = wired_ctrl_limit, the 15-level per-path current table)
//   - algo_type sic, device thermal_fcc_override, sensor VIRTUAL-SENSOR-FORMULA
//     (SIC-BAT and variants: PID on body temperature writing wired_chg_curr;
//     300-1000 mA above 45.5 C in the normal scene)
//
// Sections naming other charge devices (wireless_charge, wls_*, charger temp,
// BCL, TEMP_AWARE) are kept byte for byte. Unknown schemas fail.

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
	// targets are wired_ctrl_limit levels * 100 (+ optional 1-digit sub-level): 500..1515 observed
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

// classifyCharge returns the validated wired-charge sections to remove and
// the sections naming other charge devices.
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

// ChargeRemoved is one removed wired-charge section.
type ChargeRemoved struct{ Section, Device, Algo string }

// ChargeReport describes one charge patch.
type ChargeReport struct {
	Removed             []ChargeRemoved
	RetainedOtherCharge []string
}

// PatchCharge removes the validated wired-charge throttles and keeps every
// other byte.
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
