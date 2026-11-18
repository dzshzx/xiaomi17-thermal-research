package conf

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, text string) Config {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.conf")
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return Load(p)
}

func TestDefaultsAndKeys(t *testing.T) {
	d := Defaults()
	m := d.values()
	for _, k := range Keys {
		if _, ok := m[k]; !ok {
			t.Errorf("key %s has no value", k)
		}
	}
	if v, _ := Default("RUNTIME_HYST"); v != "20" {
		t.Errorf("RUNTIME_HYST default = %s", v)
	}
	if _, ok := Default("NOPE"); ok {
		t.Error("unknown key must not have default")
	}
	// 文件不存在：默认值，且 tj 关系成立
	c := Load(filepath.Join(t.TempDir(), "none"))
	if c != d {
		t.Errorf("missing file must give defaults: %+v", c)
	}
}

// 文件解析规则（ReadRaw）：注释、行尾注释、\r、键名两侧空白、空值不覆盖、未知项与非 键=值 行跳过。
// 值的回落规则在 testdata/effective_cases.json，见 TestEffectiveCases。
func TestParseRules(t *testing.T) {
	c := load(t, "# 注释\n FUSE_TEMP = 500 # 行尾注释\r\nENABLE=\nENABLE=0\nUNKNOWN=1\nRUNTIME_CURVE=500:1000/2000 # 注释\nnotakv\n")
	if c.FuseTemp != 500 || c.Enable != 0 || c.RuntimeCurve != "500:1000/2000" {
		t.Errorf("parse rules: %+v", c)
	}
	// 最后一行没有换行也要读；同名配置项取最后一个非空值
	c = load(t, "FUSE_TEMP=490\nFUSE_TEMP=\nFUSE_TEMP=495")
	if c.FuseTemp != 495 {
		t.Errorf("last non-empty wins: %d", c.FuseTemp)
	}
	r := ReadRaw(filepath.Join(t.TempDir(), "none"))
	if r.Found || r.Get("ENABLE") != "" {
		t.Error("missing raw")
	}
}

// effTable 是 testdata/effective_cases.json：守护（FromRaw）与页面（pure.js 的 cv，
// scripts/test_webui_units.js）共用的「原始值 → 生效值」用例。
type effTable struct {
	JSSkip map[string]string `json:"js_skip"`
	Cases  []struct {
		Note string            `json:"note"`
		Raw  map[string]string `json:"raw"`
		Eff  map[string]string `json:"eff"`
	} `json:"cases"`
}

func readEffTable(t *testing.T) effTable {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "effective_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tab effTable
	if err := json.Unmarshal(b, &tab); err != nil {
		t.Fatal(err)
	}
	return tab
}

// 原始值写成配置文件后经 Load 读回，逐项核对生效值。
// 原始值须是 snapshot 给页面的样子（已去首尾空白、没有 #），两边才是同一输入。
func TestEffectiveCases(t *testing.T) {
	for _, c := range readEffTable(t).Cases {
		var sb strings.Builder
		for k, v := range c.Raw {
			if v != trimWS(v) || strings.Contains(v, "#") {
				t.Errorf("%s: %s 的原始值 %q 不是 snapshot 给页面的样子", c.Note, k, v)
			}
			sb.WriteString(k + "=" + v + "\n")
		}
		got := load(t, sb.String()).values()
		for k, want := range c.Eff {
			if got[k] != want {
				t.Errorf("%s: %s = %q, want %q", c.Note, k, got[k], want)
			}
		}
	}
}

// 每个配置项至少有一行既给原始值又核对生效值；页面不比对的项须是已知项并写明原因。
func TestEffectiveCasesCoverKeys(t *testing.T) {
	tab := readEffTable(t)
	covered := map[string]bool{}
	for _, c := range tab.Cases {
		for k := range c.Raw {
			if _, ok := c.Eff[k]; ok {
				covered[k] = true
			}
		}
	}
	for _, k := range Keys {
		if !covered[k] {
			t.Errorf("用例表没有给 %s 原始值并核对生效值的行", k)
		}
	}
	for k, why := range tab.JSSkip {
		if !IsKey(k) || why == "" {
			t.Errorf("js_skip 的 %s 须是已知配置项并写明原因", k)
		}
	}
}

func TestCheck(t *testing.T) {
	bad := map[string]string{
		"enable=1": "配置项名只能是大写字母、数字和下划线", "NOPE=1": "未知配置项 NOPE", "ENABLE=2": "ENABLE 只能是 0 或 1",
		"FUSE_TEMP=4$0": "FUSE_TEMP 含非法字符（引号、$、反引号、反斜杠或换行）", "RUNTIME_CURVE=": "曲线格式非法（应为 数字:数字 或 数字:数字/数字，空格分隔）",
		"CHARGE_CURVE=": "充电曲线至少需要一档", "GPU_CURVE=1:2/3": "曲线格式非法（应为 数字:数字，空格分隔）",
		"TJ_TARGET=79999": "范围 80000..105000", "TJ_TARGET=105001": "范围 80000..105000", "TJ_GUARD=80000": "范围 80001..115000", "TJ_TARGET=x": "数值非法（m°C 整数）",
		"REARM_HOLD=-1": "REARM_HOLD 数值非法（非负整数）", "RUNTIME_HYST=1.5": "RUNTIME_HYST 数值非法（非负整数）",
	}
	for kv, want := range bad {
		k, v, _ := splitKV(kv)
		err := Check(k, v)
		if err == nil || err.Error() != want {
			t.Errorf("Check(%s) = %v want %s", kv, err, want)
		}
	}
	for _, kv := range []string{"ENABLE=1", "TJ_CURVE=", "TJ_CURVE=90000:3187200/4262400", "RUNTIME_CURVE=420:3187200/4262400 460:2745600", "CHARGE_CURVE=400:8000", "TJ_TARGET=105000", "TJ_GUARD=115000", "RUNTIME_HYST=0", "GPU_HYST=50"} {
		k, v, _ := splitKV(kv)
		if err := Check(k, v); err != nil {
			t.Errorf("Check(%s) = %v", kv, err)
		}
	}
}

func splitKV(s string) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == '=' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}
