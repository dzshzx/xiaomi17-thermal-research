// Package perfaudit 离线解析采集到的高通 Perf XML（含带长度前缀的向量载荷），
// 并构建精简版 UI-hint 候选文件。它仅读取显式指定的文件输入并写出报告与候选文件，
// 绝不写入任何性能节点。旧版频率输出是基于常规采集列表的预测，而非运行中 Perf 缓存、
// 实时资源仲裁或系统调用写入方的实证。
package perfaudit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// AuditError 表示格式错误或不受支持的输入。
type AuditError struct{ Msg string }

func (e *AuditError) Error() string { return e.Msg }

func auditErr(format string, a ...any) error { return &AuditError{Msg: fmt.Sprintf(format, a...)} }

var numberRE = regexp.MustCompile(`^-?(?:0[xX][0-9a-fA-F]+|[0-9]+)$`)

// Number 解析十进制或 0x 前缀的数字字段（允许前后空白）。超出 int64 范围时截断至边界值。
func Number(s string) (int64, error) {
	t := strings.TrimSpace(s)
	if !numberRE.MatchString(t) {
		r := []rune(t)
		return 0, auditErr("invalid numeric token: %s", string(r[:min(40, len(r))]))
	}
	digits, base := t, 10
	if i := strings.IndexAny(t, "xX"); i > 0 {
		digits, base = t[:i-1]+t[i+1:], 16
	}
	// 超出范围时，ParseInt 会返回对应符号的 int64 边界值。
	n, _ := strconv.ParseInt(digits, base, 64)
	return n, nil
}

// Resource 表示 Resources 字符串中的单个 opcode 资源项。
type Resource struct {
	Kind                  string // scalar（标量）或 vector（向量）
	Value                 int64  // 标量值
	Count                 int64  // 向量长度
	Payload               []int64
	Opcode                string
	Major, Minor, Cluster int64
	TokenStart, TokenEnd  int
	// ann 保存审计附加信息：资源映射表，以及（针对旧版 CPU 频率资源的）频率预测。
	ann *annotation
}

// annotation 表示审计结果对单个资源的注释信息。
type annotation struct {
	Mapping   map[string]string `json:"mapping"`
	Supported bool              `json:"supported"`
	// 当逻辑簇缺少显式绑定时设置。
	ResolutionScope string `json:"resolution_scope,omitempty"`
	// 当逻辑簇已有显式绑定时设置。
	PhysicalCluster     *int64  `json:"physical_cluster,omitempty"`
	CPUs                []int64 `json:"cpus,omitzero"`
	FrequencyPrediction any     `json:"frequency_prediction,omitempty"`
}

// resourceJSON 是写入报告时的资源结构：标量带 value，向量带 count 与 payload，
// 后接 opcode 字段及注释信息。
type resourceJSON struct {
	Kind             string  `json:"kind"`
	Value            *int64  `json:"value,omitempty"`
	Count            *int64  `json:"count,omitempty"`
	Payload          []int64 `json:"payload,omitzero"`
	PayloadSemantics string  `json:"payload_semantics,omitempty"`
	Opcode           string  `json:"opcode"`
	Major            int64   `json:"major"`
	Minor            int64   `json:"minor"`
	Cluster          int64   `json:"cluster"`
	TokenStart       int     `json:"token_start"`
	TokenEnd         int     `json:"token_end"`
	*annotation
}

// MarshalJSON 按报告所需的格式序列化资源项。
func (r *Resource) MarshalJSON() ([]byte, error) {
	j := resourceJSON{Kind: r.Kind, Opcode: r.Opcode, Major: r.Major, Minor: r.Minor, Cluster: r.Cluster,
		TokenStart: r.TokenStart, TokenEnd: r.TokenEnd, annotation: r.ann}
	if r.Kind == "scalar" {
		j.Value = &r.Value
	} else {
		j.Count, j.Payload, j.PayloadSemantics = &r.Count, r.Payload, "opaque"
	}
	return json.Marshal(j)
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

// ParseResources 解析逗号分隔的 Resources 字符串；允许末尾存在一个空项。
func ParseResources(text string) ([]*Resource, error) {
	raw := strings.Split(text, ",")
	if strings.TrimSpace(raw[len(raw)-1]) == "" {
		raw = raw[:len(raw)-1]
	}
	values := make([]int64, 0, len(raw))
	for _, x := range raw {
		if strings.TrimSpace(x) == "" {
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

// resourceMap 将 (major, minor) 映射到合并后的资源属性集合。
type resourceMap map[resKey]map[string]string

func (m resourceMap) entry(k resKey) map[string]string {
	if o, ok := m[k]; ok {
		return o
	}
	o := map[string]string{}
	m[k] = o
	return o
}

func attrNumber(e *element, name string) (int64, error) {
	v, ok := e.Get(name)
	if !ok {
		return 0, auditErr("missing attribute %s on %s", name, e.Tag)
	}
	return Number(v)
}

func commonResources(path string) (resourceMap, error) {
	root, err := readXML(path)
	if err != nil {
		return nil, err
	}
	p := root.Find("PerfResources")
	if p == nil {
		return nil, auditErr("missing common PerfResources")
	}
	m := resourceMap{}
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
			m[resKey{*major, minor}] = attrs(e)
		}
	}
	return m, nil
}

func targetNames(e *element) []string {
	var names []string
	for _, x := range strings.Split(e.GetOr("Target", ""), ",") {
		if s := strings.TrimSpace(x); s != "" {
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

// buildResourceMap 将通用资源配置与适用于指定 platform 的目标覆盖项合并。
func buildResourceMap(common, target, platform string) (resourceMap, error) {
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
		maps.Copy(m.entry(resKey{major, minor}), attrs(e))
	}
	return m, nil
}

type cluster struct {
	ID   int64   `json:"id"`
	Type *string `json:"type"`
	CPUs []int64 `json:"cpus"`
}

type platformInfo struct {
	Platform string    `json:"platform"`
	SocIDs   *string   `json:"soc_ids"`
	Clusters []cluster `json:"clusters"`
}

// optAttr 返回属性值指针，属性缺失时返回 nil。
func optAttr(e *element, name string) *string {
	if v, ok := e.Get(name); ok {
		return &v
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
	out := []cluster{}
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
		out = append(out, cluster{ID: it.id, Type: optAttr(it.e, "Type"), CPUs: cpus})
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
		found = append(found, platformInfo{Platform: platform, SocIDs: optAttr(info, "SocIds"), Clusters: cs})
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
	for _, x := range strings.Fields(string(b)) {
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

// negativeRequest 表示负值旧版请求值的预测结果。
type negativeRequest struct {
	Prediction string `json:"prediction"`
	Raw        int64  `json:"raw"`
}

// frequencyPrediction 表示旧版 MHz 请求的频率预测结果。
type frequencyPrediction struct {
	InputUnit         string `json:"input_unit"`
	RequestedKHz      int64  `json:"requested_khz"`
	PredictedKHz      int64  `json:"predicted_khz"`
	Rule              string `json:"rule"`
	OverOrdinaryTable bool   `json:"over_ordinary_table"`
	Scope             string `json:"scope"`
}

func legacyPrediction(value int64, table []int64) any {
	if value < 0 {
		return negativeRequest{"release/negative encoding requires runtime semantic verification", value}
	}
	requested := value * 1000
	i := sort.Search(len(table), func(j int) bool { return table[j] >= requested })
	return frequencyPrediction{
		InputUnit: "legacy MHz", RequestedKHz: requested, PredictedKHz: table[min(i, len(table)-1)],
		Rule: "first available >= request, capped to last ordinary frequency", OverOrdinaryTable: i == len(table),
		Scope: "ordinary captured list; boost/cache/sentinel handling not a live proof",
	}
}

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
