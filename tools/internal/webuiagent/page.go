package webuiagent

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
)

var (
	stateProps = []string{"checked", "selected", "disabled", "expanded", "pressed", "busy", "modal", "invalid"}
	skipRoles  = []string{"InlineTextBox", "LineBreak"}
)

// hitTestJS runs on the element to click: it scrolls the element to the
// middle of the viewport and returns its centre, or why the centre is
// covered or the element has no size.
const hitTestJS = `function(){
  this.scrollIntoView({block:'center',inline:'center'});
  const r = this.getBoundingClientRect();
  if (!r.width || !r.height) return {ok:false, why:'元素没有显示'};
  const x = r.left + r.width / 2, y = r.top + r.height / 2;
  const top = document.elementFromPoint(x, y);
  if (!top || !(top === this || this.contains(top))) {
    const t = top ? (top.id ? '#' + top.id : top.tagName.toLowerCase() + (top.className ? '.' + String(top.className).split(' ')[0] : '')) : '视口之外';
    return {ok:false, why:'被 ' + t + ' 挡住'};
  }
  return {ok:true, x:x, y:y};
}`

// Page is a DevTools session on one page.
type Page struct{ s *session }

// openPage connects to the chosen page and enables the domains it reads.
func openPage(endpointSpec, match string) (*Page, error) {
	e, err := parseEndpoint(endpointSpec)
	if err != nil {
		return nil, err
	}
	t, err := pickTarget(e, match)
	if err != nil {
		return nil, err
	}
	s, err := dialPage(e, t, 10*time.Second)
	if err != nil {
		return nil, err
	}
	p := &Page{s}
	for _, m := range []string{accessibility.CommandEnable, dom.CommandEnable} {
		if err := s.call(m, nil, nil); err != nil {
			s.close()
			return nil, err
		}
	}
	return p, nil
}

func (p *Page) close() { p.s.close() }

// evaluate runs an expression in the page and returns its value as JSON
// (nil for undefined).
func (p *Page) evaluate(expr string) (json.RawMessage, error) {
	var r struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := p.s.call(runtime.CommandEvaluate, map[string]any{"expression": expr, "returnByValue": true, "awaitPromise": true}, &r); err != nil {
		return nil, err
	}
	if r.ExceptionDetails != nil {
		return nil, agentErr("页面里的 JS 抛出：" + r.ExceptionDetails.Text)
	}
	return r.Result.Value, nil
}

// Node is one accessibility node that is not ignored. State holds the
// properties of stateProps that are on (see isSet).
type Node struct {
	ID, Parent string
	Role, Name string
	Value      any
	Desc       string
	State      map[string]any
	ValueText  any
	DOM        int64
}

// axValue is the decoded value of an AX value (numbers as json.Number); def
// when absent.
func axValue(v *accessibility.Value, def any) any {
	if v == nil || len(v.Value) == 0 {
		return def
	}
	d := json.NewDecoder(bytes.NewReader(v.Value))
	d.UseNumber()
	var x any
	if err := d.Decode(&x); err != nil {
		return def
	}
	return x
}

// isSet reports a property value that is on: anything but null, false,
// numeric zero, "false" and "".
func isSet(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case json.Number:
		f, err := x.Float64()
		return err != nil || f != 0
	case string:
		return x != "false" && x != ""
	}
	return true
}

func axString(v *accessibility.Value) string {
	s, _ := axValue(v, "").(string)
	return s
}

func nodeState(n *accessibility.Node) (map[string]any, any) {
	props := map[string]any{}
	for _, pr := range n.Properties {
		props[string(pr.Name)] = axValue(pr.Value, nil)
	}
	state := map[string]any{}
	for _, k := range stateProps {
		if v, ok := props[k]; ok && isSet(v) {
			state[k] = v
		}
	}
	vt, ok := props["valuetext"]
	if !ok {
		vt = ""
	}
	return state, vt
}

// nodes returns the accessibility nodes that are not ignored, each with the
// nearest ancestor that is not ignored as its parent.
func (p *Page) nodes() ([]Node, error) {
	var r accessibility.GetFullAXTreeResult
	if err := p.s.call(accessibility.CommandGetFullAXTree, nil, &r); err != nil {
		return nil, err
	}
	skipped := map[string]string{}
	for _, n := range r.Nodes {
		if n.Ignored || slices.Contains(skipRoles, axString(n.Role)) {
			skipped[string(n.NodeID)] = string(n.ParentID)
		}
	}
	var out []Node
	for _, n := range r.Nodes {
		if _, skip := skipped[string(n.NodeID)]; skip {
			continue
		}
		parent := string(n.ParentID)
		for {
			up, ok := skipped[parent]
			if !ok {
				break
			}
			parent = up
		}
		state, vt := nodeState(n)
		out = append(out, Node{
			ID: string(n.NodeID), Parent: parent, Role: axString(n.Role), Name: axString(n.Name),
			Value: axValue(n.Value, ""), Desc: axString(n.Description), State: state, ValueText: vt, DOM: int64(n.BackendDOMNodeID),
		})
	}
	return out, nil
}

func (p *Page) find(role, name string, contains bool, nodes []Node) (Node, error) {
	if len(nodes) == 0 {
		var err error
		if nodes, err = p.nodes(); err != nil {
			return Node{}, err
		}
	}
	var hit []Node
	for _, n := range nodes {
		if n.Role == role && ((contains && strings.Contains(n.Name, name)) || (!contains && n.Name == name)) {
			hit = append(hit, n)
		}
	}
	switch {
	case len(hit) == 0:
		return Node{}, agentErr("没有 " + role + " 「" + name + "」")
	case len(hit) > 1:
		return Node{}, agentErr(role + " 「" + name + "」有 " + strconv.Itoa(len(hit)) + " 个，名字要再具体些")
	}
	return hit[0], nil
}

func (p *Page) resolve(n Node) (string, error) {
	var r struct {
		Object struct {
			ObjectID string `json:"objectId"`
		} `json:"object"`
	}
	err := p.s.call(dom.CommandResolveNode, map[string]any{"backendNodeId": n.DOM}, &r)
	return r.Object.ObjectID, err
}

// hit is the result of hitTestJS.
type hit struct {
	OK  bool    `json:"ok"`
	Why string  `json:"why"`
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
}

func (p *Page) probe(obj string) (hit, error) {
	var r struct {
		Result struct {
			Value hit `json:"value"`
		} `json:"result"`
	}
	err := p.s.call(runtime.CommandCallFunctionOn, map[string]any{"objectId": obj, "returnByValue": true, "functionDeclaration": hitTestJS}, &r)
	return r.Result.Value, err
}

// settledHit returns the click position once it holds for two reads in a
// row: while a dialog slides in or the page scrolls the position moves,
// and a click then misses.
func (p *Page) settledHit(obj string) (hit, error) {
	h, err := p.probe(obj)
	end := time.Now().Add(2 * time.Second)
	for err == nil && time.Now().Before(end) {
		time.Sleep(120 * time.Millisecond)
		again, perr := p.probe(obj)
		if perr != nil {
			return h, perr
		}
		if again == h {
			break
		}
		h = again
	}
	return h, err
}

// click scrolls the element to the middle of the viewport, checks that the
// topmost element at the click position is it (or inside it), then sends a
// real mouse press and release.
func (p *Page) click(role, name string, contains bool) (Node, error) {
	n, err := p.find(role, name, contains, nil)
	if err != nil {
		return n, err
	}
	if _, ok := n.State["disabled"]; ok {
		return n, agentErr(role + " 「" + n.Name + "」是停用状态")
	}
	obj, err := p.resolve(n)
	if err != nil {
		return n, err
	}
	h, err := p.settledHit(obj)
	if err != nil {
		return n, err
	}
	if !h.OK {
		return n, agentErr(role + " 「" + n.Name + "」点不到：" + h.Why)
	}
	for _, kind := range []string{"mousePressed", "mouseReleased"} {
		if err := p.s.call(input.CommandDispatchMouseEvent, map[string]any{"type": kind, "x": h.X, "y": h.Y, "button": "left", "clickCount": 1}, nil); err != nil {
			return n, err
		}
	}
	return n, nil
}

func (p *Page) setValue(role, name, value string) error {
	n, err := p.find(role, name, false, nil)
	if err != nil {
		return err
	}
	obj, err := p.resolve(n)
	if err != nil {
		return err
	}
	return p.s.call(runtime.CommandCallFunctionOn, map[string]any{"objectId": obj, "arguments": []any{map[string]any{"value": value}},
		"functionDeclaration": `function(v){this.focus();this.value=v;this.dispatchEvent(new Event("input",{bubbles:true}));this.dispatchEvent(new Event("change",{bubbles:true}));}`}, nil)
}

// waitIdle waits for main's aria-busy to become false (the page is filled
// from the latest snapshot).
func (p *Page) waitIdle(timeout time.Duration) error {
	end := time.Now().Add(timeout)
	for time.Now().Before(end) {
		v, err := p.evaluate(`(document.getElementById("main")||{getAttribute(){return null}}).getAttribute("aria-busy")`)
		if err != nil {
			return err
		}
		if string(v) == `"false"` {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return agentErr("等了 " + strconv.Itoa(int(timeout.Seconds())) + " 秒，main 的 aria-busy 仍不是 false")
}

func (p *Page) screenshot(path string, full bool) error {
	params := map[string]any{"format": "png"}
	if full {
		var m struct {
			CSSContentSize struct {
				Width  float64 `json:"width"`
				Height float64 `json:"height"`
			} `json:"cssContentSize"`
		}
		if err := p.s.call(page.CommandGetLayoutMetrics, nil, &m); err != nil {
			return err
		}
		params["captureBeyondViewport"] = true
		params["clip"] = map[string]any{"x": 0, "y": 0, "width": m.CSSContentSize.Width, "height": m.CSSContentSize.Height, "scale": 1}
	}
	var r struct {
		Data string `json:"data"`
	}
	if err := p.s.call(page.CommandCaptureScreenshot, params, &r); err != nil {
		return err
	}
	b, err := base64.StdEncoding.DecodeString(r.Data)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}
