package webuiagent

import (
	"reflect"
	"testing"

	"github.com/chromedp/cdproto/accessibility"
)

// A state property is on unless its value is null, false, 0, "false" or "";
// State keeps only the ones that are on.
func TestNodeState(t *testing.T) {
	props := map[string]string{
		"checked": `"mixed"`, "selected": `true`, "disabled": `"true"`, "expanded": `false`,
		"pressed": `"false"`, "busy": `0`, "modal": `""`, "invalid": `null`,
	}
	n := &accessibility.Node{}
	for k, v := range props {
		n.Properties = append(n.Properties, &accessibility.Property{
			Name: accessibility.PropertyName(k), Value: &accessibility.Value{Value: []byte(v)},
		})
	}
	state, _ := nodeState(n)
	want := map[string]any{"checked": "mixed", "selected": true, "disabled": "true"}
	if !reflect.DeepEqual(state, want) {
		t.Fatalf("state %v, want %v", state, want)
	}
	if got := describe(Node{Role: "checkbox", Name: "x", State: state}); got != "checkbox 「x」 checked=mixed selected disabled" {
		t.Errorf("describe %q", got)
	}
}
