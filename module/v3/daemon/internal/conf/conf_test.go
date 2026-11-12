package conf

import (
	"os"
	"path/filepath"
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

func TestParseRules(t *testing.T) {
	c := load(t, "# 注释\n FUSE_TEMP = 500 # 行尾注释\r\nENABLE=\nENABLE=0\nGPU_ENABLE=yes\nCHARGE_HYST=0080\nRUNTIME_HYST=99\nGPU_HYST=x\nREARM_HOLD=abc\nRUNTIME_WITHDRAW=0\nTJ_TARGET=120000\nTJ_GUARD=100\nTJ_GUARD_REARM=1\nTJ_GUARD_HOLD=1\nTJ_CURVE=80000:1000000 a\nTJ_CURVE_HYST=20000\nUNKNOWN=1\nRUNTIME_CURVE=500:1000/2000\nnotakv\n")
	if c.FuseTemp != 500 || c.Enable != 0 || c.GPUEnable != 0 || c.ChargeHyst != 50 || c.RuntimeHyst != 50 || c.GPUHyst != 20 {
		t.Errorf("basic rules: %+v", c)
	}
	if c.RearmHold != 120 || c.RuntimeWithdraw != 0 || c.RuntimeCurve != "500:1000/2000" {
		t.Errorf("num rules: %+v", c)
	}
	if c.TJTarget != 105000 || c.TJGuard != 107000 || c.TJGuardRearm != 95000 || c.TJGuardHold != 4 || c.TJCurve != "" || c.TJCurveHyst != 10000 {
		t.Errorf("tj rules: %+v", c)
	}
	c = load(t, "TJ_TARGET=90000\nTJ_GUARD=200000\nTJ_GUARD_REARM=95000\n")
	if c.TJGuard != 92000 || c.TJGuardRearm != 90000 {
		t.Errorf("guard fallback: guard=%d rearm=%d", c.TJGuard, c.TJGuardRearm)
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

// 芯片阈值组：范围内的值逐项读入；非数字按 0 交给 tjCheck 回落，TJ_CURVE_HYST 非数字回 3000
func TestParseTJGroup(t *testing.T) {
	c := load(t, "TJ_TARGET=95000\nTJ_GUARD=100000\nTJ_GUARD_HOLD=10\nTJ_GUARD_REARM=90000\nTJ_GUARD_COOL=30\nTJ_CURVE_HYST=5000\n")
	if c.TJTarget != 95000 || c.TJGuard != 100000 || c.TJGuardHold != 10 || c.TJGuardRearm != 90000 || c.TJGuardCool != 30 || c.TJCurveHyst != 5000 {
		t.Errorf("in range: %+v", c)
	}
	c = load(t, "TJ_CURVE_HYST=x\nTJ_GUARD_HOLD=x\nTJ_GUARD_COOL=x\n")
	if c.TJCurveHyst != 3000 || c.TJGuardHold != 4 || c.TJGuardCool != 60 {
		t.Errorf("non-numeric: hyst=%d hold=%d cool=%d", c.TJCurveHyst, c.TJGuardHold, c.TJGuardCool)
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
