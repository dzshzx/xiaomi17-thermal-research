package thermalcfg

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"sort"
)

const dyntjDevice = "dynamic_ttj"

// StripDynTJ deletes every section whose device field is exactly dynamic_ttj
// (section names differ per scene: MONITOR-DYNAMIC-TTJ,
// CAMERA-MONITOR-DYNAMIC-TTJ, GL-PHONE-DYNAMIC-TTJ ...; header through the
// byte before the next header) and fails on any other section that mentions
// dynamic_ttj. Each removed section is reported with its sensor, trig, clr
// and target (nil when absent).
func StripDynTJ(plain []byte) ([]byte, []DynTJSection, error) {
	headers := headerRE.FindAllSubmatchIndex(plain, -1)
	var out []byte
	last := 0
	removed := []DynTJSection{}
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
		removed = append(removed, DynTJSection{name, fields["sensor"], fields["trig"], fields["clr"], fields["target"]})
		out = append(out, plain[last:h[0]]...)
		last = end
	}
	return append(out, plain[last:]...), removed, nil
}

// DynTJSection is one removed dynamic_ttj monitor; a field the section does
// not have is nil.
type DynTJSection struct {
	Section string   `json:"section"`
	Sensor  []string `json:"sensor"`
	Trig    []string `json:"trig"`
	Clr     []string `json:"clr"`
	Target  []string `json:"target"`
}

// StripOptions selects the extra removals of the dynamic_ttj candidate.
type StripOptions struct{ GPU, Charge bool }

// dyntjRecord is the manifest entry of one file. The GPU and charge lists
// are present for the scene profiles when that removal is selected, and
// plain_removed_bytes when the file changed.
type dyntjRecord struct {
	Name                string         `json:"name"`
	SourceSHA256        string         `json:"source_sha256"`
	Codec               string         `json:"codec"`
	Removed             []DynTJSection `json:"removed"`
	RemovedGPU          []string       `json:"removed_gpu,omitzero"`
	RetainedMixedGPU    []string       `json:"retained_mixed_gpu,omitzero"`
	RemovedCharge       []string       `json:"removed_charge,omitzero"`
	RetainedOtherCharge []string       `json:"retained_other_charge,omitzero"`
	PlainRemovedBytes   int            `json:"plain_removed_bytes,omitzero"`
	OutputSHA256        string         `json:"output_sha256"`
	Changed             bool           `json:"changed"`
}

type dyntjFile struct {
	name string
	out  []byte
	rec  *dyntjRecord
}

func stripExtras(plain []byte, name string, rec *dyntjRecord, removed int, o StripOptions) ([]byte, int, error) {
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
		rec.RemovedGPU, rec.RetainedMixedGPU = gone, kept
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
		rec.RemovedCharge, rec.RetainedOtherCharge = gone, rep.RetainedOtherCharge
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
func (c *Codec) patchProfile(b []byte, name string, rec *dyntjRecord, o StripOptions) ([]byte, error) {
	plain, kind, err := c.Decode(b)
	if err != nil {
		return nil, err
	}
	stripped, removed, err := StripDynTJ(plain)
	if err != nil {
		return nil, err
	}
	rec.Codec, rec.Removed = kind, removed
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
	rec.PlainRemovedBytes = len(plain) - len(stripped)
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
	rec := &dyntjRecord{Name: name, SourceSHA256: sha(b)}
	out := b
	if IsControlFile(name) {
		rec.Codec, rec.Removed = "control-passthrough", []DynTJSection{}
	} else if out, err = c.patchProfile(b, name, rec, o); err != nil {
		return dyntjFile{}, err
	}
	rec.OutputSHA256 = sha(out)
	rec.Changed = !bytes.Equal(out, b)
	return dyntjFile{name, out, rec}, nil
}

// dyntjManifestJSON is manifest.json of a dynamic_ttj payload.
type dyntjManifestJSON struct {
	Scope                       string         `json:"scope"`
	ELFSHA256                   string         `json:"elf_sha256"`
	FileCount                   int            `json:"file_count"`
	ChangedCount                int            `json:"changed_count"`
	RemovedTargets              []string       `json:"removed_targets"`
	StripGPU                    bool           `json:"strip_gpu"`
	RemovedGPUSections          int            `json:"removed_gpu_sections"`
	RetainedMixedGPUSections    int            `json:"retained_mixed_gpu_sections"`
	StripCharge                 bool           `json:"strip_charge"`
	RemovedChargeSections       int            `json:"removed_charge_sections"`
	RetainedOtherChargeSections int            `json:"retained_other_charge_sections"`
	Files                       []*dyntjRecord `json:"files"`
}

func dyntjManifest(c *Codec, o StripOptions, recs []*dyntjRecord) dyntjManifestJSON {
	m := dyntjManifestJSON{
		Scope:     "Offline candidate: remove MONITOR-DYNAMIC-TTJ only; all other bytes kept; not installed",
		ELFSHA256: c.ELFSHA256, FileCount: len(recs), StripGPU: o.GPU, StripCharge: o.Charge, Files: recs,
	}
	targets := map[string]bool{}
	for _, r := range recs {
		if r.Changed {
			m.ChangedCount++
		}
		m.RemovedGPUSections += len(r.RemovedGPU)
		m.RetainedMixedGPUSections += len(r.RetainedMixedGPU)
		m.RemovedChargeSections += len(r.RemovedCharge)
		m.RetainedOtherChargeSections += len(r.RetainedOtherCharge)
		for _, s := range r.Removed {
			for _, t := range s.Target {
				targets[t] = true
			}
		}
	}
	m.RemovedTargets = make([]string, 0, len(targets))
	for t := range targets {
		m.RemovedTargets = append(m.RemovedTargets, t)
	}
	sort.Strings(m.RemovedTargets)
	return m
}
