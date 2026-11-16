package perfaudit

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/cli"
)

// The UI candidate removes, from exactly the canoe UI hint 0x11a0 of types
// 1/2/10/11, the two CPU MAX resources. MIN, sched, GPU and other hints stay
// structurally identical. Full runtime resource arbitration, reload and
// rollback still need separate validation.

var uiTypes = []int64{1, 2, 10, 11}

func isUIHint(e *element) (bool, error) {
	if t, ok := e.Get("Target"); !ok || t != "canoe" {
		return false, nil
	}
	id, err := Number(e.GetOr("Id", "0"))
	if err != nil || id != 0x11a0 {
		return false, err
	}
	typ, err := Number(e.GetOr("Type", "0"))
	return err == nil && slices.Contains(uiTypes, typ), err
}

func sameSemantics(a, b *Resource) bool {
	return a.Kind == b.Kind && a.Value == b.Value && a.Count == b.Count && slices.Equal(a.Payload, b.Payload) &&
		a.Opcode == b.Opcode && a.Major == b.Major && a.Minor == b.Minor && a.Cluster == b.Cluster
}

// withoutTokens is the Resources string with the comma tokens spanned by the
// removed rows dropped.
func withoutTokens(original string, remove []*Resource) string {
	var tokens []string
	for _, x := range strings.Split(original, ",") {
		if s := strings.TrimSpace(x); s != "" {
			tokens = append(tokens, s)
		}
	}
	drop := map[int]bool{}
	for _, r := range remove {
		for i := r.TokenStart; i < r.TokenEnd; i++ {
			drop[i] = true
		}
	}
	var kept []string
	for i, v := range tokens {
		if !drop[i] {
			kept = append(kept, v)
		}
	}
	return strings.Join(kept, ", ")
}

// uiChange is one edited UI hint.
type uiChange struct {
	ID              *string     `json:"id"`
	Type            *string     `json:"type"`
	Target          *string     `json:"target"`
	Removed         []*Resource `json:"removed"`
	ResourcesBefore string      `json:"resources_before"`
	ResourcesAfter  string      `json:"resources_after"`
}

// stripUIMax drops the two CPU MAX scalars (2,1) on clusters 0 and 2 from one UI hint.
func stripUIMax(e *element) (uiChange, int64, error) {
	original := e.GetOr("Resources", "")
	rows, err := ParseResources(original)
	if err != nil {
		return uiChange{}, 0, err
	}
	var remove, kept []*Resource
	clusters := map[int64]bool{}
	for _, r := range rows {
		if r.Kind == "scalar" && r.Major == 2 && r.Minor == 1 {
			remove = append(remove, r)
			clusters[r.Cluster] = true
		} else {
			kept = append(kept, r)
		}
	}
	if len(remove) != 2 || len(clusters) != 2 || !clusters[0] || !clusters[2] {
		return uiChange{}, 0, auditErr("UI MAX shape mismatch; candidate refused")
	}
	updated := withoutTokens(original, remove)
	actual, err := ParseResources(updated)
	if err != nil {
		return uiChange{}, 0, err
	}
	if !slices.EqualFunc(actual, kept, sameSemantics) {
		return uiChange{}, 0, auditErr("retained resource changed")
	}
	e.Set("Resources", updated)
	typ, _ := Number(e.GetOr("Type", "0"))
	return uiChange{optAttr(e, "Id"), optAttr(e, "Type"), optAttr(e, "Target"), remove, original, updated}, typ, nil
}

func editTree(blob []byte) ([]byte, []uiChange, error) {
	if bytes.Contains(bytes.ToUpper(blob), []byte("<!DOCTYPE")) {
		return nil, nil, auditErr("unsupported XML declaration")
	}
	root, err := parseXML(blob, true)
	if err != nil {
		return nil, nil, err
	}
	var changes []uiChange
	types := map[int64]bool{}
	for _, e := range root.Iter("Config") {
		hint, err := isUIHint(e)
		if err != nil {
			return nil, nil, err
		}
		if !hint {
			continue
		}
		c, typ, err := stripUIMax(e)
		if err != nil {
			return nil, nil, err
		}
		changes = append(changes, c)
		types[typ] = true
	}
	if len(changes) != 4 || len(types) != len(uiTypes) || !allTypes(types) {
		return nil, nil, auditErr("four exact canoe UI profiles required")
	}
	return serialize(root), changes, nil
}

func allTypes(types map[int64]bool) bool {
	for _, t := range uiTypes {
		if !types[t] {
			return false
		}
	}
	return true
}

func attrs(e *element) map[string]string {
	m := map[string]string{}
	for _, a := range e.Attrs {
		m[a.Name.Local] = a.Value
	}
	return m
}

// checkUnrelated compares every element and attribute except the edited
// Resources strings of the UI hints.
func checkUnrelated(blob, result []byte) error {
	x, err := parseXML(blob, false)
	if err != nil {
		return err
	}
	y, err := parseXML(result, false)
	if err != nil {
		return err
	}
	aa, bb := x.Iter(""), y.Iter("")
	if len(aa) != len(bb) {
		return auditErr("XML element count changed")
	}
	for i, u := range aa {
		v := bb[i]
		if u.Tag != v.Tag {
			return auditErr("XML shape changed")
		}
		expected := attrs(u)
		if hint, _ := isUIHint(u); u.Tag == "Config" && hint {
			expected["Resources"] = v.GetOr("Resources", "")
		}
		if !maps.Equal(expected, attrs(v)) {
			return auditErr("unrelated XML attribute changed")
		}
	}
	return nil
}

// RunUICap writes the narrow UI-hint candidate of a perfboostselection.xml
// copy into a new directory with manifest.json; it never installs it.
// Usage: perf-ui-cap SOURCE_XML NEW_OUTPUT_DIR
func RunUICap(args []string, stdout io.Writer) error {
	a, err := cli.Parse(args, 2, nil, nil)
	if err != nil {
		return err
	}
	src, err := cli.Resolve(a.Pos[0])
	if err != nil {
		return err
	}
	dst, err := cli.Resolve(a.Pos[1])
	if err != nil {
		return err
	}
	if cli.Exists(dst) || cli.Within(dst, filepath.Dir(src)) {
		return auditErr("separate new output directory required")
	}
	blob, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	result, changes, err := editTree(blob)
	if err != nil {
		return err
	}
	if err := checkUnrelated(blob, result); err != nil {
		return err
	}
	if err := cli.WriteNew(dst, map[string][]byte{filepath.Base(src): result}, []string{filepath.Base(src)}); err != nil {
		return err
	}
	removed := 0
	for _, c := range changes {
		removed += len(c.Removed)
	}
	report := struct {
		Scope           string     `json:"scope"`
		SourceSHA256    string     `json:"source_sha256"`
		CandidateSHA256 string     `json:"candidate_sha256"`
		HintCount       int        `json:"hint_count"`
		RemovedMax      int        `json:"removed_max_resource_count"`
		Changes         []uiChange `json:"changes"`
	}{
		"Offline scoped XML candidate; XML serialization may normalize whitespace, unrelated element/attribute/resource semantics checked; no active Perf reload or node change",
		sha(blob), sha(result), len(changes), removed, changes,
	}
	if err := cli.WriteJSONFile(filepath.Join(dst, "manifest.json"), report, "  "); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "PERF_UI_CANDIDATE_PASS:", len(changes), "UI hints,", removed, "MAX resources removed, other resources preserved")
	return nil
}
