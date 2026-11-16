package perfaudit

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/cli"
)

// bindings maps logical clusters to physical ones.
type bindings map[int64]int64

// parseBindings reads explicit logical:physical bindings such as 0:0,2:1.
func parseBindings(text string, tables map[int64][]int64) (bindings, error) {
	b := bindings{}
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
		_, dup := b[k]
		if _, ok := tables[v]; dup || !ok {
			return b, auditErr("invalid explicit cluster binding")
		}
		b[k] = v
	}
	return b, nil
}

var legacyCPUFreq = []resKey{{2, 0}, {2, 1}}

type counts struct {
	Selected int `json:"selected_configs"`
	Scalar   int `json:"scalar"`
	Vector   int `json:"vector"`
	Legacy   int `json:"legacy_cpu_records"`
}

type auditState struct {
	platform string
	mapping  resourceMap
	bindings bindings
	info     platformInfo
	tables   map[int64][]int64
	counts   counts
}

func (s *auditState) predictLegacyCPU(r *Resource) error {
	physical, ok := s.bindings[r.Cluster]
	if !ok {
		r.ann.ResolutionScope = "logical cluster lacks explicit captured-device binding; prediction withheld"
		return nil
	}
	for _, c := range s.info.Clusters {
		if c.ID == physical {
			r.ann.PhysicalCluster = &physical
			r.ann.CPUs = c.CPUs
			r.ann.FrequencyPrediction = legacyPrediction(r.Value, s.tables[physical])
			s.counts.Legacy++
			return nil
		}
	}
	return auditErr("bound physical cluster %d is not in the target clusters", physical)
}

func (s *auditState) annotate(r *Resource) error {
	if r.Kind == "scalar" {
		s.counts.Scalar++
	} else {
		s.counts.Vector++
	}
	k := resKey{r.Major, r.Minor}
	cfg, ok := s.mapping[k]
	if !ok {
		cfg = map[string]string{}
	}
	supported := len(cfg) > 0 && cfg["Supported"] != "no"
	r.ann = &annotation{Mapping: cfg, Supported: supported}
	if r.Kind == "scalar" && supported && (k == legacyCPUFreq[0] || k == legacyCPUFreq[1]) {
		return s.predictLegacyCPU(r)
	}
	return nil
}

// configRecord is one selected Config element of a source file.
type configRecord struct {
	SourceFile string            `json:"source_file"`
	Metadata   map[string]string `json:"metadata"`
	Resources  []*Resource       `json:"resources"`
}

func (s *auditState) collect(sources []string) ([]configRecord, error) {
	records := []configRecord{}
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
			meta := map[string]string{}
			for _, a := range e.Attrs {
				if a.Name.Local != "Resources" {
					meta[a.Name.Local] = a.Value
				}
			}
			for _, r := range rs {
				if err := s.annotate(r); err != nil {
					return nil, err
				}
			}
			records = append(records, configRecord{filepath.Base(source), meta, rs})
			s.counts.Selected++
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

func hashes(paths []string, keys []string) (map[string]string, error) {
	o := map[string]string{}
	for i, p := range paths {
		h, err := fileSHA(p)
		if err != nil {
			return nil, err
		}
		o[keys[i]] = h
	}
	return o, nil
}

// auditReport is the perf-audit JSON report.
type auditReport struct {
	Scope                string            `json:"scope"`
	Platform             platformInfo      `json:"platform"`
	Binding              bindings          `json:"logical_to_physical_binding"`
	BindingScope         string            `json:"binding_scope"`
	InputSHA256          map[string]string `json:"input_sha256"`
	FrequencyTableSHA256 map[string]string `json:"frequency_table_sha256"`
	Counts               counts            `json:"counts"`
	Configs              []configRecord    `json:"configs"`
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
	output := auditReport{
		Scope:    "Offline XML grammar and captured-frequency predictions, no node actions; vector payloads deliberately kept opaque until resource semantics verified",
		Platform: s.info, Binding: s.bindings,
		BindingScope: "Explicit analyst input for captured target; not a live Perf cache or native mapper readback",
		InputSHA256:  inputs, FrequencyTableSHA256: freqs, Counts: s.counts, Configs: records,
	}
	f, err := os.OpenFile(a.Values["output"], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if err := cli.WriteJSON(f, output, "  "); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	counts, err := json.Marshal(s.counts)
	fmt.Fprintln(stdout, "PERF_AUDIT_PASS:", string(counts), "platform", s.platform)
	return err
}
