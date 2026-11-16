package perfaudit

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/cli"
	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

// bindings maps logical clusters to physical ones, in input order.
type bindings struct {
	keys []int64
	m    map[int64]int64
}

func (b bindings) obj() *pycompat.Obj {
	o := pycompat.NewObj()
	for _, k := range b.keys {
		o.Set(strconv.FormatInt(k, 10), b.m[k])
	}
	return o
}

// parseBindings reads explicit logical:physical bindings such as 0:0,2:1.
func parseBindings(text string, tables map[int64][]int64) (bindings, error) {
	b := bindings{m: map[int64]int64{}}
	for _, token := range strings.Split(text, ",") {
		if token == "" {
			continue
		}
		parts := strings.Split(token, ":")
		if len(parts) != 2 {
			return b, auditErr("invalid explicit cluster binding")
		}
		k, err := Number(parts[0])
		if err != nil {
			return b, err
		}
		v, err := Number(parts[1])
		if err != nil {
			return b, err
		}
		_, dup := b.m[k]
		if _, ok := tables[v]; dup || !ok {
			return b, auditErr("invalid explicit cluster binding")
		}
		b.keys = append(b.keys, k)
		b.m[k] = v
	}
	return b, nil
}

var legacyCPUFreq = []resKey{{2, 0}, {2, 1}}

type counts struct{ selected, scalar, vector, legacy int }

func (c counts) obj() *pycompat.Obj {
	return pycompat.NewObj("selected_configs", c.selected, "scalar", c.scalar, "vector", c.vector, "legacy_cpu_records", c.legacy)
}

type auditState struct {
	platform string
	mapping  *resourceMap
	bindings bindings
	info     platformInfo
	tables   map[int64][]int64
	counts   counts
}

func (s *auditState) predictLegacyCPU(r *Resource) error {
	physical, ok := s.bindings.m[r.Cluster]
	if !ok {
		r.set("resolution_scope", "logical cluster lacks explicit captured-device binding; prediction withheld")
		return nil
	}
	for _, c := range s.info.clusters {
		if c.id == physical {
			r.set("physical_cluster", physical)
			r.set("cpus", c.cpus)
			r.set("frequency_prediction", legacyPrediction(r.Value, s.tables[physical]))
			s.counts.legacy++
			return nil
		}
	}
	return auditErr("bound physical cluster %d is not in the target clusters", physical)
}

func (s *auditState) annotate(r *Resource) error {
	if r.Kind == "scalar" {
		s.counts.scalar++
	} else {
		s.counts.vector++
	}
	k := resKey{r.Major, r.Minor}
	cfg, ok := s.mapping.attrs[k]
	if !ok {
		cfg = pycompat.NewObj()
	}
	supported := ok && cfg.Len() > 0
	if v, has := cfg.Get("Supported"); has && v == "no" {
		supported = false
	}
	r.set("mapping", cfg)
	r.set("supported", supported)
	if r.Kind == "scalar" && supported && (k == legacyCPUFreq[0] || k == legacyCPUFreq[1]) {
		return s.predictLegacyCPU(r)
	}
	return nil
}

func (s *auditState) collect(sources []string) ([]any, error) {
	records := []any{}
	for _, source := range sources {
		root, err := readXML(source)
		if err != nil {
			return nil, err
		}
		for _, e := range root.Iter("Config") {
			res, ok := e.Get("Resources")
			if !ok || !targetsInclude(e, s.platform) {
				continue
			}
			rs, err := ParseResources(res)
			if err != nil {
				return nil, err
			}
			meta := pycompat.NewObj()
			for _, kv := range e.attrList() {
				if kv[0] != "Resources" {
					meta.Set(kv[0], kv[1])
				}
			}
			objs := []any{}
			for _, r := range rs {
				if err := s.annotate(r); err != nil {
					return nil, err
				}
				objs = append(objs, r.Obj())
			}
			records = append(records, pycompat.NewObj("source_file", filepath.Base(source), "metadata", meta, "resources", objs))
			s.counts.selected++
		}
	}
	return records, nil
}

var snapshotFiles = []string{"targetconfig.xml", "commonresourceconfigs.xml", "targetresourceconfigs.xml", "perfboostsconfig.xml", "perfboostselection.xml"}

func fileSHA(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return sha(b), nil
}

func hashes(paths []string, keys []string) (*pycompat.Obj, error) {
	o := pycompat.NewObj()
	for i, p := range paths {
		h, err := fileSHA(p)
		if err != nil {
			return nil, err
		}
		o.Set(keys[i], h)
	}
	return o, nil
}

func loadAudit(a cli.Args) (*auditState, []string, error) {
	d := a.Pos[0]
	paths := make([]string, len(snapshotFiles))
	for i, n := range snapshotFiles {
		paths[i] = filepath.Join(d, n)
	}
	s := &auditState{platform: a.Values["platform"], tables: map[int64][]int64{}}
	var err error
	if s.mapping, err = buildResourceMap(paths[1], paths[2], s.platform); err != nil {
		return nil, nil, err
	}
	if s.info, err = targetInfo(paths[0], s.platform); err != nil {
		return nil, nil, err
	}
	for i, f := range []string{a.Values["freq0"], a.Values["freq6"]} {
		if s.tables[int64(i)], err = frequencies(f); err != nil {
			return nil, nil, err
		}
	}
	s.bindings, err = parseBindings(a.Values["logical-clusters"], s.tables)
	return s, paths, err
}

// RunAudit audits the Perf XML snapshots of a directory into a new JSON report.
// Usage: perf-audit SNAPSHOT_DIR [--platform canoe] [--logical-clusters 0:0,2:1] --freq0 F --freq6 F --output NEW.json
func RunAudit(args []string, stdout io.Writer) error {
	a, err := cli.Parse(args, 1, []string{"platform", "logical-clusters", "freq0", "freq6", "output"}, nil)
	if err != nil {
		return err
	}
	if _, ok := a.Values["platform"]; !ok {
		a.Values["platform"] = "canoe"
	}
	for _, k := range []string{"freq0", "freq6", "output"} {
		if _, ok := a.Values[k]; !ok {
			return fmt.Errorf("%w: --%s is required", cli.ErrUsage, k)
		}
	}
	s, paths, err := loadAudit(a)
	if err != nil {
		return err
	}
	records, err := s.collect(paths[3:])
	if err != nil {
		return err
	}
	inputs, err := hashes(paths, snapshotFiles)
	if err != nil {
		return err
	}
	freqs, err := hashes([]string{a.Values["freq0"], a.Values["freq6"]}, []string{"0", "1"})
	if err != nil {
		return err
	}
	output := pycompat.NewObj(
		"scope", "Offline XML grammar and captured-frequency predictions, no node actions; vector payloads deliberately kept opaque until resource semantics verified",
		"platform", s.info.obj(), "logical_to_physical_binding", s.bindings.obj(),
		"binding_scope", "Explicit analyst input for captured target; not a live Perf cache or native mapper readback",
		"input_sha256", inputs, "frequency_table_sha256", freqs, "counts", s.counts.obj(), "configs", records)
	f, err := os.OpenFile(a.Values["output"], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if err := pycompat.WriteJSON(f, output, "  "); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	counts, err := json.Marshal(s.counts.obj())
	fmt.Fprintln(stdout, "PERF_AUDIT_PASS:", string(counts), "platform", s.platform)
	return err
}
