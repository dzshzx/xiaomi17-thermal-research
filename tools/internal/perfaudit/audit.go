// Package perfaudit decodes captured Qualcomm Perf XML offline, including the
// length-prefixed vector payloads, and builds the narrow UI-hint candidate.
// It reads only explicit file inputs and writes reports and candidate files;
// it never writes a performance node. Legacy frequency outputs are
// predictions from ordinary captured lists, not live Perf caches, active
// resource arbitration, or proof of the syscall writer.
package perfaudit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"math/big"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

// AuditError is a malformed or unsupported input.
type AuditError struct{ Msg string }

func (e *AuditError) Error() string { return e.Msg }

func auditErr(format string, a ...any) error { return &AuditError{Msg: fmt.Sprintf(format, a...)} }

var numberRE = regexp.MustCompile(`^-?(?:0[xX][0-9a-fA-F]+|\p{Nd}+)$`)

// Number parses a decimal or 0x-prefixed numeric token (surrounding
// whitespace allowed). Values beyond int64 saturate.
func Number(s string) (int64, error) {
	t := pycompat.Strip(s)
	if !numberRE.MatchString(t) {
		r := []rune(t)
		return 0, auditErr("invalid numeric token: %s", string(r[:min(40, len(r))]))
	}
	if !strings.ContainsAny(t, "xX") {
		return pycompat.ParseInt(t)
	}
	neg := strings.HasPrefix(t, "-")
	n, _ := new(big.Int).SetString(strings.TrimPrefix(t, "-")[2:], 16)
	if neg {
		n.Neg(n)
	}
	switch {
	case n.IsInt64():
		return n.Int64(), nil
	case neg:
		return math.MinInt64, nil
	}
	return math.MaxInt64, nil
}

// Resource is one opcode resource of a Resources string.
type Resource struct {
	Kind                  string // scalar or vector
	Value                 int64  // scalar value
	Count                 int64  // vector length
	Payload               []int64
	Opcode                string
	Major, Minor, Cluster int64
	TokenStart, TokenEnd  int
	extra                 *pycompat.Obj
}

// Obj is the resource as the reports write it.
func (r *Resource) Obj() *pycompat.Obj {
	o := pycompat.NewObj("kind", r.Kind)
	if r.Kind == "scalar" {
		o.Set("value", r.Value)
	} else {
		o.Set("count", r.Count)
		o.Set("payload", r.Payload)
		o.Set("payload_semantics", "opaque")
	}
	for _, kv := range [][2]any{{"opcode", r.Opcode}, {"major", r.Major}, {"minor", r.Minor}, {"cluster", r.Cluster}, {"token_start", r.TokenStart}, {"token_end", r.TokenEnd}} {
		o.Set(kv[0].(string), kv[1])
	}
	if r.extra != nil {
		for _, k := range r.extra.Keys() {
			v, _ := r.extra.Get(k)
			o.Set(k, v)
		}
	}
	return o
}

func (r *Resource) set(k string, v any) {
	if r.extra == nil {
		r.extra = pycompat.NewObj()
	}
	r.extra.Set(k, v)
}

func parseResource(values []int64, start int) (*Resource, int, error) {
	opcode := values[start]
	i := start + 1
	if opcode < 0x40000000 || opcode > 0x7fffffff {
		return nil, 0, auditErr("resource boundary is not a supported opcode at token %d", start)
	}
	if i == len(values) {
		return nil, 0, auditErr("opcode lacks value/count")
	}
	value := values[i]
	i++
	r := &Resource{Kind: "scalar", Value: value}
	if opcode&0x20000000 != 0 {
		if value < 1 || value > 256 {
			return nil, 0, auditErr("vector count out of bounded range")
		}
		if i+int(value) > len(values) {
			return nil, 0, auditErr("truncated vector payload")
		}
		r = &Resource{Kind: "vector", Count: value, Payload: values[i : i+int(value)]}
		i += int(value)
	}
	r.Opcode = fmt.Sprintf("0x%08x", opcode)
	r.Major, r.Minor, r.Cluster = (opcode&0x1fc00000)>>22, (opcode&0xfc000)>>14, (opcode&0xf00)>>8
	r.TokenStart, r.TokenEnd = start, i
	return r, i, nil
}

// ParseResources parses a comma-separated Resources string; one trailing
// empty token is allowed.
func ParseResources(text string) ([]*Resource, error) {
	raw := strings.Split(text, ",")
	if pycompat.Strip(raw[len(raw)-1]) == "" {
		raw = raw[:len(raw)-1]
	}
	values := make([]int64, 0, len(raw))
	for _, x := range raw {
		if pycompat.Strip(x) == "" {
			return nil, auditErr("empty resource token")
		}
	}
	for _, x := range raw {
		v, err := Number(x)
		if err != nil {
			return nil, err
		}
		values = append(values, v)
	}
	result := []*Resource{}
	for i := 0; i < len(values); {
		r, next, err := parseResource(values, i)
		if err != nil {
			return nil, err
		}
		result = append(result, r)
		i = next
	}
	return result, nil
}

func readXML(path string) (*element, error) {
	blob, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(blob) > 2_000_000 || bytes.Contains(bytes.ToUpper(blob), []byte("<!DOCTYPE")) {
		return nil, auditErr("unsupported XML container")
	}
	return parseXML(blob, false)
}

type resKey struct{ major, minor int64 }

// resourceMap is (major, minor) -> attributes, in insertion order.
type resourceMap struct {
	keys  []resKey
	attrs map[resKey]*pycompat.Obj
}

func (m *resourceMap) entry(k resKey) *pycompat.Obj {
	if o, ok := m.attrs[k]; ok {
		return o
	}
	o := pycompat.NewObj()
	m.keys = append(m.keys, k)
	m.attrs[k] = o
	return o
}

func update(o *pycompat.Obj, e *element) {
	for _, kv := range e.attrList() {
		o.Set(kv[0], kv[1])
	}
}

func attrNumber(e *element, name string) (int64, error) {
	v, ok := e.Get(name)
	if !ok {
		return 0, auditErr("missing attribute %s on %s", name, e.Tag)
	}
	return Number(v)
}

func commonResources(path string) (*resourceMap, error) {
	root, err := readXML(path)
	if err != nil {
		return nil, err
	}
	p := root.Find("PerfResources")
	if p == nil {
		return nil, auditErr("missing common PerfResources")
	}
	m := &resourceMap{attrs: map[resKey]*pycompat.Obj{}}
	var major *int64
	for _, e := range p.Children {
		switch e.Tag {
		case "Major":
			v, err := attrNumber(e, "OpcodeValue")
			if err != nil {
				return nil, err
			}
			major = &v
		case "Minor":
			if major == nil {
				return nil, auditErr("Minor before Major")
			}
			minor, err := attrNumber(e, "OpcodeValue")
			if err != nil {
				return nil, err
			}
			k := resKey{*major, minor}
			o := pycompat.NewObj()
			update(o, e)
			if _, ok := m.attrs[k]; !ok {
				m.keys = append(m.keys, k)
			}
			m.attrs[k] = o
		}
	}
	return m, nil
}

func targetNames(e *element) []string {
	var names []string
	for _, x := range strings.Split(e.GetOr("Target", ""), ",") {
		if s := pycompat.Strip(x); s != "" {
			names = append(names, s)
		}
	}
	return names
}

func targetsInclude(e *element, platform string) bool {
	names := targetNames(e)
	if len(names) == 0 {
		return true
	}
	for _, n := range names {
		if n == platform {
			return true
		}
	}
	return false
}

// buildResourceMap merges the common resources with the target overrides
// that apply to platform.
func buildResourceMap(common, target, platform string) (*resourceMap, error) {
	m, err := commonResources(common)
	if err != nil {
		return nil, err
	}
	root, err := readXML(target)
	if err != nil {
		return nil, err
	}
	p := root.Find("PerfResources")
	if p == nil {
		return nil, auditErr("missing target PerfResources")
	}
	for _, e := range p.FindAll("Config") {
		if !targetsInclude(e, platform) {
			continue
		}
		major, err := attrNumber(e, "MajorValue")
		if err != nil {
			return nil, err
		}
		minor, err := attrNumber(e, "MinorValue")
		if err != nil {
			return nil, err
		}
		update(m.entry(resKey{major, minor}), e)
	}
	return m, nil
}

type cluster struct {
	id   int64
	typ  any
	cpus []int64
}

type platformInfo struct {
	platform string
	socIDs   any
	clusters []cluster
}

func (p platformInfo) obj() *pycompat.Obj {
	cs := []any{}
	for _, c := range p.clusters {
		cs = append(cs, pycompat.NewObj("id", c.id, "type", c.typ, "cpus", c.cpus))
	}
	return pycompat.NewObj("platform", p.platform, "soc_ids", p.socIDs, "clusters", cs)
}

func optAttr(e *element, name string) any {
	if v, ok := e.Get(name); ok {
		return v
	}
	return nil
}

func clustersOf(config *element) ([]cluster, error) {
	type item struct {
		id int64
		e  *element
	}
	var items []item
	for _, e := range config.FindAll("ClustersInfo") {
		id, err := attrNumber(e, "Id")
		if err != nil {
			return nil, err
		}
		items = append(items, item{id: id, e: e})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].id < items[j].id })
	var out []cluster
	base := int64(0)
	for _, it := range items {
		n, err := attrNumber(it.e, "NumCores")
		if err != nil {
			return nil, err
		}
		cpus := []int64{}
		for c := base; c < base+n; c++ {
			cpus = append(cpus, c)
		}
		out = append(out, cluster{id: it.id, typ: optAttr(it.e, "Type"), cpus: cpus})
		base += n
	}
	return out, nil
}

func targetInfo(path, platform string) (platformInfo, error) {
	root, err := readXML(path)
	if err != nil {
		return platformInfo{}, err
	}
	var found []platformInfo
	for _, config := range root.Children {
		info := config.Find("TargetInfo")
		if info == nil {
			continue
		}
		if t, ok := info.Get("Target"); !ok || t != platform {
			continue
		}
		cs, err := clustersOf(config)
		if err != nil {
			return platformInfo{}, err
		}
		found = append(found, platformInfo{platform: platform, socIDs: optAttr(info, "SocIds"), clusters: cs})
	}
	if len(found) != 1 {
		return platformInfo{}, auditErr("target must resolve uniquely")
	}
	return found[0], nil
}

func frequencies(path string) ([]int64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var values []int64
	for _, x := range pycompat.Fields(string(b)) {
		v, err := Number(x)
		if err != nil {
			return nil, err
		}
		values = append(values, v)
	}
	bad := len(values) == 0
	for i, v := range values {
		if v <= 0 || (i > 0 && v <= values[i-1]) {
			bad = true
		}
	}
	if bad {
		return nil, auditErr("frequency table must be unique ascending positive kHz")
	}
	return values, nil
}

func legacyPrediction(value int64, table []int64) *pycompat.Obj {
	if value < 0 {
		return pycompat.NewObj("prediction", "release/negative encoding requires runtime semantic verification", "raw", value)
	}
	requested := value * 1000
	i := sort.Search(len(table), func(j int) bool { return table[j] >= requested })
	return pycompat.NewObj("input_unit", "legacy MHz", "requested_khz", requested,
		"predicted_khz", table[min(i, len(table)-1)],
		"rule", "first available >= request, capped to last ordinary frequency",
		"over_ordinary_table", i == len(table),
		"scope", "ordinary captured list; boost/cache/sentinel handling not a live proof")
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
