package loadthermal

// 负载分析的离线测试用例：meta.txt 解析（合成样本与归档真实步进）以及单个窗口统计。
// 全程不触碰真实设备。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

var root = func() string { r, _ := filepath.Abs("../../.."); return r }()

const meta = `label=x1 cpus=6,7 kind=sha load_s=20 fixf=none dyntj=100000 note=a=b bare
orig policy6_min=883200 dyntj=95000
usb=1 batt_temp=387 cap=52
state.usb=0
uptime_start=100.25 575163.65
pre_load trip1=100000
  load_start=110.5 1
load_end=131.75
ABORT cpu 97000 at 120
uptime_end=140.0 575362.54 aborted=1 final policy6=883200/4608000
`

// 当 uptime_start=100 时考察窗口 [111, 113)：trace 事件与数据行使用绝对运行时间，
// 计数器使用相对 uptime_start 的区间结束时刻。
var (
	events = func() []Event {
		ev := []Event{
			{109.0, "cpu_frequency", "state=2000000 cpu_id=7"},
			{109.2, "cpu_frequency", "state=0 cpu_id=5"},
			{109.5, "cpu_frequency", "state=1000000 cpu_id=6"},
			{111.5, "thermal_hw_freq_limit", "cpu6 thermal limit frequency 4000000"},
			{112.0, "cpu_frequency", "state=3000000 cpu_id=7"},
			{112.2, "sched_switch", "state=9 cpu_id=7"},
			{112.5, "thermal_hw_freq_limit", "cpu0 thermal limit frequency 1000000"},
			{113.5, "cpu_frequency", "state=1000000 cpu_id=7"},
		}
		sort.SliceStable(ev, func(i, j int) bool { return ev[i].T < ev[j].T })
		return ev
	}()
	cycles = []Sample{{11.05, map[int]float64{7: 9e9}}, {11.2, map[int]float64{7: 2e9}}, {12.0, map[int]float64{7: 3e9, 5: 1.5e9}},
		{12.5, map[int]float64{6: 1e9}}, {12.6, map[int]float64{7: 0}}, {12.9, map[int]float64{7: 4e9}}, {13.2, map[int]float64{7: 9e9}}}
	instructions = []Sample{{11.05, map[int]float64{7: 1}}, {11.2, map[int]float64{7: 4e9}}, {12.0, map[int]float64{7: 3e9, 5: 3e9}},
		{12.5, map[int]float64{6: 2e9}}, {12.6, map[int]float64{7: 1e9}}, {12.9, map[int]float64{7: 2e9}}, {13.2, map[int]float64{7: 1}}}
	rows = []Row{
		{"uptime": 110.5, "tj1_max": 99000, "tj0_max": 99000}, {"uptime": 111.0, "tj1_max": 80000, "tj0_max": 50000},
		{"uptime": 112.0, "tj1_max": 90000, "tj0_max": 60000}, {"uptime": 112.5, "tj1_max": 85000, "tj0_max": 70000},
		{"uptime": 113.0, "tj1_max": 99000, "tj0_max": 99000},
	}
	window = Window{UptimeStart: 100, LoadStart: 110, Rows: rows, Cycles: cycles, Instr: instructions, Events: events}
)

func parse(t *testing.T, text string) string {
	t.Helper()
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "meta.txt"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := ReadMeta(d)
	if err != nil {
		t.Fatal(err)
	}
	return metaJSON(m)
}

// metaJSON 将 m 合并输出为单个 JSON 对象：数值与文本字段并列。
func metaJSON(m Meta) string {
	all := map[string]any{}
	for k, v := range m.Num {
		all[k] = v
	}
	for k, v := range m.Text {
		all[k] = v
	}
	return jsonOf(all)
}

func jsonOf(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// want 按值比较两份 JSON 文档。
func want(t *testing.T, got, want string) {
	t.Helper()
	var x, y any
	if json.Unmarshal([]byte(got), &x) != nil || json.Unmarshal([]byte(want), &y) != nil || !reflect.DeepEqual(x, y) {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func metaFloatOf(t *testing.T, m Meta, k string) float64 {
	t.Helper()
	f, err := m.Float(k)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestMeta(t *testing.T) {
	t.Run("test_synthetic", func(t *testing.T) {
		want(t, parse(t, meta), `{"label": "x1", "cpus": "6,7", "kind": "sha", "load_s": "20", "fixf": "none", "dyntj": "100000", `+
			`"note": "a=b", "usb": "1", "batt_temp": "387", "cap": "52", "uptime_start": 100.25, `+
			`"load_start": 110.5, "load_end": 131.75, "abort": "ABORT cpu 97000 at 120", "aborted": "1"}`)
	})
	t.Run("test_uptime_end_without_aborted", func(t *testing.T) {
		want(t, parse(t, "uptime_end=140.0 1\nload_end=5 x\n"), `{"load_end": 5.0}`)
	})
	t.Run("test_last_line_decides_number_or_text", func(t *testing.T) {
		d := t.TempDir()
		text := "label=x load_end=late\nload_start=1\nload_end=2\nusb=0 load_start=early\n"
		if err := os.WriteFile(filepath.Join(d, "meta.txt"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		m, err := ReadMeta(d)
		if err != nil {
			t.Fatal(err)
		}
		want(t, metaJSON(m), `{"label": "x", "usb": "0", "load_start": "early", "load_end": 2.0}`)
		if _, err := m.Float("load_start"); err == nil || err.Error() != "meta.txt load_start is not a number" {
			t.Errorf("load_start: %v", err)
		}
		if _, err := m.Float("uptime_start"); err == nil || err.Error() != "meta.txt has no uptime_start" {
			t.Errorf("uptime_start: %v", err)
		}
	})
	t.Run("test_archived_step", func(t *testing.T) {
		m, err := ReadMeta(filepath.Join(root, "data/load-thermal/20261007-relax/steps-dyntj/d100-p7"))
		if err != nil {
			t.Fatal(err)
		}
		want(t, metaJSON(m), `{"label": "d100-p7", "cpus": "7", "kind": "spin", "load_s": "20", "pre_s": "3", "post_s": "10", `+
			`"sampler_cpu": "5", "fixf": "none", "dyntj": "100000", "abort_tj": "102000", "abort_batt": "450", `+
			`"usb": "0", "batt_temp": "387", "cap": "52", "status": "Discharging", `+
			`"uptime_start": 88627.27, "load_start": 88631.32, "load_end": 88657.59, "aborted": "0"}`)
	})
	t.Run("test_every_archived_step_has_window_bounds", func(t *testing.T) {
		pattern := filepath.Join(root, "data/load-thermal/*/steps*/*/meta.txt")
		steps, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		if len(steps) <= 20 {
			t.Fatalf("only %d archived steps match %s", len(steps), pattern)
		}
		for _, p := range steps {
			m, err := ReadMeta(filepath.Dir(p))
			if err != nil {
				t.Fatal(p, err)
			}
			us, ls, le := metaFloatOf(t, m, "uptime_start"), metaFloatOf(t, m, "load_start"), metaFloatOf(t, m, "load_end")
			label := m.Text["label"]
			if !(us < ls && ls < le) || label != filepath.Base(filepath.Dir(p)) {
				t.Errorf("%s: bounds %v %v %v label %v", p, us, ls, le, label)
			}
		}
	})
}

func stats(cpu int, a, b float64) string {
	s, err := window.Stats(cpu, a, b)
	if err != nil {
		panic(err)
	}
	return jsonOf(s)
}

func TestWindowStats(t *testing.T) {
	t.Run("test_big_core", func(t *testing.T) {
		want(t, stats(7, 111, 113), `{"win": [1.0, 3.0], "req_ghz": 2.5, "lmh_ghz": 4.152, "pmu_ghz": 3.0, "pmu_over_req": 1.2, "ipc": 1.17, "tj_median_c": 85.0}`)
	})
	t.Run("test_policy6_other_core", func(t *testing.T) {
		want(t, stats(6, 111, 113), `{"win": [1.0, 3.0], "req_ghz": 1.0, "lmh_ghz": 4.152, "pmu_ghz": 1.0, "pmu_over_req": 1.0, "ipc": 2.0, "tj_median_c": 85.0}`)
	})
	t.Run("test_little_core_without_samples", func(t *testing.T) {
		want(t, stats(0, 111, 113), `{"win": [1.0, 3.0], "req_ghz": null, "lmh_ghz": 2.972, "pmu_ghz": null, "pmu_over_req": null, "ipc": null, "tj_median_c": 60.0}`)
	})
	t.Run("test_zero_request_is_reported_as_missing", func(t *testing.T) {
		want(t, stats(5, 111, 113), `{"win": [1.0, 3.0], "req_ghz": null, "lmh_ghz": 2.972, "pmu_ghz": 1.5, "pmu_over_req": null, "ipc": 2.0, "tj_median_c": 60.0}`)
	})
	t.Run("test_window_after_all_samples", func(t *testing.T) {
		want(t, stats(7, 120.0, 121.5), `{"win": [10.0, 11.5], "req_ghz": 1.0, "lmh_ghz": 4.0, "pmu_ghz": null, "pmu_over_req": null, "ipc": null, "tj_median_c": null}`)
	})
}

// 数值与归档汇总一致，按指定小数位执行四舍六入五成双（银行家舍入）。
func TestScaled(t *testing.T) {
	v, z := 3141592.0, 0.0
	want(t, jsonOf([]any{scaled(&v, 1e6, 3), scaled(&v, 1, 0), scaled(&z, 1, 3), scaled(nil, 1, 3)}), `[3.142, 3141592.0, null, null]`)
}

func TestNumbers(t *testing.T) {
	if round(2.675, 2) != 2.67 || round(0.125, 2) != 0.12 || round(4.1515, 3) != 4.152 {
		t.Error("round")
	}
	if mean([]float64{0.1, 0.2, 0.3}) != 0.2 {
		t.Errorf("mean is not exact: %v", mean([]float64{0.1, 0.2, 0.3}))
	}
	if median([]float64{3, 1, 2}) != 2 || median([]float64{4, 1, 2, 3}) != 2.5 {
		t.Error("median")
	}
}

func TestCounters(t *testing.T) {
	d := t.TempDir()
	const data = `  7 1,000 cpu-cycles
Total test time: 2
  7 300 cpu-cycles
  6 100 instructions
Total test time: 1
  7 500 cpu-cycles
  6 160 instructions
Total test time: 3
  7 600 cpu-cycles
`
	if err := os.WriteFile(filepath.Join(d, "cycles.txt"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	c, i, err := counters(d)
	wantC := []Sample{{2, map[int]float64{7: 500}}, {3, map[int]float64{7: 100}}}
	wantI := []Sample{{2, map[int]float64{}}, {3, map[int]float64{6: 30}}}
	if err != nil || !reflect.DeepEqual(c, wantC) || !reflect.DeepEqual(i, wantI) {
		t.Fatalf("周期 %v，指令 %v，错误 %v", c, i, err)
	}
}
