package webuiagent

import (
	"reflect"
	"testing"

	"github.com/chromedp/cdproto/accessibility"
)

// 状态属性只要不是 null、false、0、"false" 或 "" 即视为开启；
// nodeState 只保留处于开启状态的属性。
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
