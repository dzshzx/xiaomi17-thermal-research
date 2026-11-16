package perfaudit

// Offline regression of the Perf XML resource parsing and resource mapping.
// Subtest names are the case names of the strategy-engineering regression.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

var root = func() string { r, _ := filepath.Abs("../../.."); return r }()

const (
	common = `<ResourceConfigs><PerfResources><Major OpcodeValue="0x2"/><Minor OpcodeValue="0x0" Node="/a" Supported="yes"/><Minor OpcodeValue="1" Node="/b"/><Note/><Major OpcodeValue="0x3"/><Minor OpcodeValue="0x0" Node="/c"/></PerfResources></ResourceConfigs>`
	target = `<ResourceConfigs><PerfResources><Config MajorValue="0x2" MinorValue="0x1" Node="/b-canoe" Target="sun, canoe"/><Config MajorValue="0x2" MinorValue="0x0" Node="/a-sun" Target="sun"/><Config MajorValue="0x4" MinorValue="0x0" Node="/d" Target=" , "/><Config MajorValue="0x3" MinorValue="0x0" Supported="no"/><Other MajorValue="0x2" MinorValue="0x0" Node="/x"/></PerfResources></ResourceConfigs>`
)

func dumps(rs []*Resource) string {
	objs := make([]any, len(rs))
	for i, r := range rs {
		objs[i] = r.Obj()
	}
	return pycompat.Dumps(objs, -1, false)
}

func wantAuditErr(t *testing.T, err error) {
	t.Helper()
	var ae *AuditError
	if !errors.As(err, &ae) {
		t.Fatalf("want AuditError, got %v", err)
	}
}

func mustParse(t *testing.T, text string) []*Resource {
	t.Helper()
	rs, err := ParseResources(text)
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func xmlFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func mapString(m *resourceMap) string {
	var parts []string
	for _, k := range m.keys {
		parts = append(parts, fmt.Sprintf("(%d, %d): %s", k.major, k.minor, pycompat.Dumps(m.attrs[k], -1, false)))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// archivedResource is one resource row of the archived perf-audit.json.
type archivedResource struct {
	Kind    string  `json:"kind"`
	Value   int64   `json:"value"`
	Count   int64   `json:"count"`
	Payload []int64 `json:"payload"`
	Opcode  string  `json:"opcode"`
	Major   int64   `json:"major"`
	Minor   int64   `json:"minor"`
	Cluster int64   `json:"cluster"`
	Start   int     `json:"token_start"`
	End     int     `json:"token_end"`
}

func testScalarAndVectorTokens(t *testing.T) {
	got := dumps(mustParse(t, " 0x40804100, 1324 ,0x60c00200,2,7,0x8,0x40C00000,-1,"))
	want := `[{"kind": "scalar", "value": 1324, "opcode": "0x40804100", "major": 2, "minor": 1, "cluster": 1, "token_start": 0, "token_end": 2}, ` +
		`{"kind": "vector", "count": 2, "payload": [7, 8], "payload_semantics": "opaque", "opcode": "0x60c00200", "major": 3, "minor": 0, "cluster": 2, "token_start": 2, "token_end": 6}, ` +
		`{"kind": "scalar", "value": -1, "opcode": "0x40c00000", "major": 3, "minor": 0, "cluster": 0, "token_start": 6, "token_end": 8}]`
	if got != want {
		t.Fatalf("got %s", got)
	}
	rs := mustParse(t, "0x40000000,0,0x5fffffff,0,0x7fffffff,256,"+strings.Repeat("1,", 255)+"1")
	if len(rs) != 3 || rs[0].Kind != "scalar" || rs[1].Kind != "scalar" || rs[2].Kind != "vector" {
		t.Fatalf("kinds: %s", dumps(rs))
	}
	if len(mustParse(t, "")) != 0 {
		t.Fatal("empty text")
	}
}

func testBadResourceText(t *testing.T) {
	for _, text := range []string{",", "0x40800000,,1", "0x40800000, ,1", "0x3fffffff,1", "0x80000000,1", "0x40800000,1,5,6", "0x40800000", "0x60800000,0", "0x60800000,257", "0x60800000,3,1,2", "0x60800000,257," + strings.Repeat("1,", 256) + "1", "0x40800000,1.5", "0x40800000,0xg"} {
		_, err := ParseResources(text)
		wantAuditErr(t, err)
	}
}

// Rebuild each captured Resources string from the archived audit and parse it again.
func testCapturedConfigsReparse(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(root, "data/strategy-engineering/20261006/perf-audit.json"))
	if err != nil {
		t.Fatal(err)
	}
	var audit struct {
		Configs []struct {
			Resources []archivedResource `json:"resources"`
		} `json:"configs"`
	}
	if err := json.Unmarshal(b, &audit); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range audit.Configs {
		var tokens []string
		for _, r := range c.Resources {
			tokens = append(tokens, r.Opcode)
			if r.Kind == "scalar" {
				tokens = append(tokens, fmt.Sprint(r.Value))
			} else {
				tokens = append(tokens, fmt.Sprint(r.Count))
				for _, p := range r.Payload {
					tokens = append(tokens, fmt.Sprint(p))
				}
			}
		}
		got := mustParse(t, strings.Join(tokens, ","))
		if len(got) != len(c.Resources) {
			t.Fatalf("config resource count %d, want %d", len(got), len(c.Resources))
		}
		for i, r := range c.Resources {
			g := got[i]
			if g.Kind != r.Kind || g.Value != r.Value || g.Count != r.Count || fmt.Sprint(g.Payload) != fmt.Sprint(r.Payload) ||
				g.Opcode != r.Opcode || g.Major != r.Major || g.Minor != r.Minor || g.Cluster != r.Cluster || g.TokenStart != r.Start || g.TokenEnd != r.End {
				t.Fatalf("resource %d: got %s want %+v", i, pycompat.Dumps(g.Obj(), -1, false), r)
			}
		}
		n += len(got)
	}
	if n != 1238 {
		t.Fatalf("parsed %d resources, want 1238", n)
	}
}

func testResourceMap(t *testing.T) {
	d := t.TempDir()
	m, err := buildResourceMap(xmlFile(t, d, "c.xml", common), xmlFile(t, d, "t.xml", target), "canoe")
	if err != nil {
		t.Fatal(err)
	}
	want := `{(2, 0): {"OpcodeValue": "0x0", "Node": "/a", "Supported": "yes"}, ` +
		`(2, 1): {"OpcodeValue": "1", "Node": "/b-canoe", "MajorValue": "0x2", "MinorValue": "0x1", "Target": "sun, canoe"}, ` +
		`(3, 0): {"OpcodeValue": "0x0", "Node": "/c", "MajorValue": "0x3", "MinorValue": "0x0", "Supported": "no"}, ` +
		`(4, 0): {"MajorValue": "0x4", "MinorValue": "0x0", "Node": "/d", "Target": " , "}}`
	if got := mapString(m); got != want {
		t.Fatalf("got %s", got)
	}
}

func testResourceMapErrors(t *testing.T) {
	good := `<R><PerfResources/></R>`
	for _, c := range [][2]string{{`<R/>`, good}, {`<R><PerfResources><Minor OpcodeValue="0"/></PerfResources></R>`, good}, {good, `<R/>`}} {
		d := t.TempDir()
		_, err := buildResourceMap(xmlFile(t, d, "c.xml", c[0]), xmlFile(t, d, "t.xml", c[1]), "canoe")
		wantAuditErr(t, err)
	}
}

func TestPerfAudit(t *testing.T) {
	t.Run("test_scalar_and_vector_tokens", testScalarAndVectorTokens)
	t.Run("test_bad_resource_text", testBadResourceText)
	t.Run("test_captured_configs_reparse", testCapturedConfigsReparse)
	t.Run("test_resource_map", testResourceMap)
	t.Run("test_resource_map_errors", testResourceMapErrors)
}
