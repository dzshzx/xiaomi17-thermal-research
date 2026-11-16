package perfaudit

// Command-level goldens: synthetic Perf XML snapshots (comments, entities,
// CDATA, CR LF and literal whitespace in attribute values) and their expected
// outputs: XML byte for byte, JSON by value.

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// sameJSON reports whether two JSON documents hold the same values.
func sameJSON(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

func same(t *testing.T, got, golden string) {
	t.Helper()
	a, err1 := os.ReadFile(got)
	b, err2 := os.ReadFile(golden)
	eq := bytes.Equal(a, b)
	if strings.HasSuffix(golden, ".json") {
		eq = sameJSON(a, b)
	}
	if err1 != nil || err2 != nil || !eq {
		t.Errorf("%s differs from %s (%v %v)", got, golden, err1, err2)
	}
}

func TestAuditGolden(t *testing.T) {
	out := filepath.Join(t.TempDir(), "audit.json")
	var log bytes.Buffer
	err := RunAudit([]string{"testdata/snapshot", "--logical-clusters", "0:0,2:1", "--freq0", "testdata/freq0.txt", "--freq6", "testdata/freq6.txt", "--output", out}, &log)
	if err != nil {
		t.Fatal(err)
	}
	same(t, out, "testdata/audit.golden.json")
	if want := `PERF_AUDIT_PASS: {"selected_configs":7,"scalar":16,"vector":2,"legacy_cpu_records":13} platform canoe` + "\n"; log.String() != want {
		t.Errorf("log %q", log.String())
	}
	if err := RunAudit([]string{"testdata/snapshot", "--freq0", "testdata/freq0.txt", "--freq6", "testdata/freq6.txt", "--output", out}, io.Discard); err == nil {
		t.Error("an existing output was overwritten")
	}
}

func TestUICapGolden(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "candidate")
	var log bytes.Buffer
	if err := RunUICap([]string{"testdata/uicap/perfboostselection.xml", dst}, &log); err != nil {
		t.Fatal(err)
	}
	same(t, filepath.Join(dst, "perfboostselection.xml"), "testdata/uicap/candidate.golden.xml")
	same(t, filepath.Join(dst, "manifest.json"), "testdata/uicap/manifest.golden.json")
	if want := "PERF_UI_CANDIDATE_PASS: 4 UI hints, 8 MAX resources removed, other resources preserved\n"; log.String() != want {
		t.Errorf("log %q", log.String())
	}
	if err := RunUICap([]string{"testdata/uicap/perfboostselection.xml", "testdata/uicap/new"}, io.Discard); err == nil {
		t.Error("an output inside the source directory was accepted")
	}
}
