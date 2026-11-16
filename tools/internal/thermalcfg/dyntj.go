package thermalcfg

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

const dyntjDevice = "dynamic_ttj"

// StripDynTJ deletes every section whose device field is exactly dynamic_ttj
// (section names differ per scene: MONITOR-DYNAMIC-TTJ,
// CAMERA-MONITOR-DYNAMIC-TTJ, GL-PHONE-DYNAMIC-TTJ ...; header through the
// byte before the next header) and fails on any other section that mentions
// dynamic_ttj. Each removed section is reported with its sensor, trig, clr
// and target (nil when absent).
func StripDynTJ(plain []byte) ([]byte, []*pycompat.Obj, error) {
	headers := headerRE.FindAllSubmatchIndex(plain, -1)
	var out []byte
	last := 0
	removed := []*pycompat.Obj{}
	for i, h := range headers {
		end := len(plain)
		if i+1 < len(headers) {
			end = headers[i+1][0]
		}
		body := plain[h[0]:end]
		if !bytes.Contains(body, []byte(dyntjDevice)) {
			continue
		}
		name := string(plain[h[2]:h[3]])
		fields, dups := sectionFields(body)
		if len(dups) > 0 || !is(fields, "device", dyntjDevice) || !is(fields, "algo_type", "monitor") {
			return nil, nil, codecErr("dynamic_ttj appears in an unsupported section: %s", name)
		}
		rec := pycompat.NewObj("section", name)
		for _, k := range []string{"sensor", "trig", "clr", "target"} {
			if v, ok := fields[k]; ok {
				rec.Set(k, v)
			} else {
				rec.Set(k, nil)
			}
		}
		removed = append(removed, rec)
		out = append(out, plain[last:h[0]]...)
		last = end
	}
	return append(out, plain[last:]...), removed, nil
}

// StripOptions selects the extra removals of the dynamic_ttj candidate.
type StripOptions struct{ GPU, Charge bool }

type dyntjFile struct {
	name string
	out  []byte
	rec  *pycompat.Obj
}

func stripExtras(plain []byte, name string, rec *pycompat.Obj, removed int, o StripOptions) ([]byte, int, error) {
	if o.GPU {
		out, rep, err := PatchGPU(plain)
		if err != nil {
			return nil, 0, codecErr("gpu strip failed in %s: %s", name, err)
		}
		gone, kept := []string{}, []string{}
		for _, r := range rep.Removed {
			gone = append(gone, r.Section)
		}
		for _, r := range rep.RetainedMixed {
			kept = append(kept, r.Section)
		}
		rec.Set("removed_gpu", gone)
		rec.Set("retained_mixed_gpu", kept)
		plain, removed = out, removed+len(gone)
	}
	if o.Charge {
		out, rep, err := PatchCharge(plain)
		if err != nil {
			return nil, 0, codecErr("charge strip failed in %s: %s", name, err)
		}
		gone := []string{}
		for _, r := range rep.Removed {
			gone = append(gone, r.Section)
		}
		rec.Set("removed_charge", gone)
		rec.Set("retained_other_charge", rep.RetainedOtherCharge)
		plain, removed = out, removed+len(gone)
	}
	return plain, removed, nil
}

func checkStripped(plain []byte, name string, o StripOptions) error {
	if bytes.Contains(plain, []byte(dyntjDevice)) {
		return codecErr("dynamic_ttj still present after strip: %s", name)
	}
	if !o.GPU && !o.Charge {
		return nil
	}
	blocks, err := Blocks(plain)
	if err != nil {
		return err
	}
	for _, b := range blocks {
		if o.GPU && slices.Equal(Devices(b), []string{"gpu"}) {
			return codecErr("dedicated gpu monitor still present: %s", name)
		}
		if o.Charge && hasWired(Devices(b)) {
			return codecErr("charge throttle still present: %s", name)
		}
	}
	return nil
}

// patchProfile decodes one scene profile, strips the selected sections and
// re-encodes when anything was removed.
func (c *Codec) patchProfile(b []byte, name string, rec *pycompat.Obj, o StripOptions) ([]byte, error) {
	plain, kind, err := c.Decode(b)
	if err != nil {
		return nil, err
	}
	stripped, removed, err := StripDynTJ(plain)
	if err != nil {
		return nil, err
	}
	rec.Set("codec", kind)
	rec.Set("removed", removed)
	stripped, n, err := stripExtras(stripped, name, rec, len(removed), o)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return b, nil
	}
	if err := checkStripped(stripped, name, o); err != nil {
		return nil, err
	}
	out, err := c.Encrypt(stripped, kind)
	if err != nil {
		return nil, err
	}
	back, kind2, err := c.Decode(out)
	if err != nil || !bytes.Equal(back, stripped) || kind2 != kind {
		return nil, codecErr("re-encode round-trip failed: %s", name)
	}
	rec.Set("plain_removed_bytes", len(plain)-len(stripped))
	return out, nil
}

func (c *Codec) dyntjFile(dir, name string, o StripOptions) (dyntjFile, error) {
	path := filepath.Join(dir, name)
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return dyntjFile{}, codecErr("symlink source refused")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return dyntjFile{}, err
	}
	rec := pycompat.NewObj("name", name, "source_sha256", sha(b))
	out := b
	if IsControlFile(name) {
		rec.Set("codec", "control-passthrough")
		rec.Set("removed", []any{})
	} else if out, err = c.patchProfile(b, name, rec, o); err != nil {
		return dyntjFile{}, err
	}
	rec.Set("output_sha256", sha(out))
	rec.Set("changed", !bytes.Equal(out, b))
	return dyntjFile{name, out, rec}, nil
}

func countList(recs []*pycompat.Obj, key string) int {
	n := 0
	for _, r := range recs {
		if v, ok := r.Get(key); ok {
			n += len(v.([]string))
		}
	}
	return n
}

func removedTargets(recs []*pycompat.Obj) []string {
	set := map[string]bool{}
	for _, r := range recs {
		v, _ := r.Get("removed")
		list, _ := v.([]*pycompat.Obj)
		for _, s := range list {
			if t, _ := s.Get("target"); t != nil {
				for _, x := range t.([]string) {
					set[x] = true
				}
			}
		}
	}
	out := make([]string, 0, len(set))
	for t := range set {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func dyntjManifest(c *Codec, o StripOptions, recs []*pycompat.Obj) *pycompat.Obj {
	changed := 0
	for _, r := range recs {
		if v, _ := r.Get("changed"); v == true {
			changed++
		}
	}
	return pycompat.NewObj(
		"scope", "Offline candidate: remove MONITOR-DYNAMIC-TTJ only; all other bytes kept; not installed",
		"elf_sha256", c.ELFSHA256,
		"file_count", len(recs),
		"changed_count", changed,
		"removed_targets", removedTargets(recs),
		"strip_gpu", o.GPU,
		"removed_gpu_sections", countList(recs, "removed_gpu"),
		"retained_mixed_gpu_sections", countList(recs, "retained_mixed_gpu"),
		"strip_charge", o.Charge,
		"removed_charge_sections", countList(recs, "removed_charge"),
		"retained_other_charge_sections", countList(recs, "retained_other_charge"),
		"files", recs,
	)
}

// reprStrings is Python's repr of a list of strings without quotes inside.
func reprStrings(xs []string) string {
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = "'" + strings.ReplaceAll(x, `\`, `\\`) + "'"
	}
	return "[" + strings.Join(q, ", ") + "]"
}
