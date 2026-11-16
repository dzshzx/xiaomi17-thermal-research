// Package loadthermal summarizes lmh_step.sh outputs (v1 and v2 layouts).
// Read-only. Per step: plateau temperatures, per-sensor leaders, LMH reported
// limit, time-weighted governor request (ftrace cpu_frequency), PMU-measured
// clock (simpleperf cpu-cycles per 100 ms interval) and IPC, for fixed
// windows relative to load start and end.
package loadthermal

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

// Base is the unthrottled LMH limit of each policy.
var Base = map[string]float64{"lmh6": 4608000, "lmh0": 3628800}

// stepError is a malformed step directory; Summarize reports it as an error.
type stepError struct{ msg string }

func (e stepError) Error() string { return e.msg }

func fail(format string, a ...any) { panic(stepError{fmt.Sprintf(format, a...)}) }

// Row is one fast.csv sample by column name.
type Row map[string]float64

// Col returns a column of the row; a missing column is an error.
func (r Row) Col(k string) float64 {
	v, ok := r[k]
	if !ok {
		fail("fast.csv has no column %s", k)
	}
	return v
}

// lines reads a text file as Python's text mode iterates it: universal
// newlines, each line without its newline.
func lines(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\r", "\n")
	out := strings.SplitAfter(s, "\n")
	if out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out, nil
}

func pyFloat(s string) float64 {
	f, err := pycompat.ParseFloat(s)
	if err != nil {
		fail("%v", err)
	}
	return f
}

func firstField(s string) string {
	f := pycompat.Fields(s)
	if len(f) == 0 {
		fail("empty value in %q", s)
	}
	return f[0]
}

// metaLine folds one stripped meta.txt line into m.
func metaLine(m *pycompat.Obj, line string) {
	for _, k := range []string{"load_start", "load_end", "uptime_start"} {
		if strings.HasPrefix(line, k+"=") {
			m.Set(k, pyFloat(firstField(strings.Split(line, "=")[1])))
		}
	}
	if strings.HasPrefix(line, "label=") || strings.HasPrefix(line, "usb=") {
		for _, kv := range pycompat.Fields(line) {
			if k, v, ok := strings.Cut(kv, "="); ok {
				m.Set(k, v)
			}
		}
	}
	if strings.HasPrefix(line, "ABORT") {
		m.Set("abort", line)
	}
	if strings.HasPrefix(line, "uptime_end=") && strings.Contains(line, "aborted=") {
		m.Set("aborted", firstField(strings.Split(line, "aborted=")[1]))
	}
}

// Meta parses meta.txt of a step directory.
func Meta(d string) (m *pycompat.Obj, err error) {
	defer recoverStep(&err)
	ls, err := lines(filepath.Join(d, "meta.txt"))
	if err != nil {
		return nil, err
	}
	m = pycompat.NewObj()
	for _, l := range ls {
		metaLine(m, pycompat.Strip(l))
	}
	return m, nil
}

func recoverStep(err *error) {
	if r := recover(); r != nil {
		e, ok := r.(stepError)
		if !ok {
			panic(r)
		}
		*err = e
	}
}

func metaFloat(m *pycompat.Obj, k string) float64 {
	v, ok := m.Get(k)
	if !ok {
		fail("meta.txt has no %s", k)
	}
	f, ok := v.(float64)
	if !ok {
		fail("meta.txt %s is not a number", k)
	}
	return f
}

func fast(d string) ([]string, []Row, error) {
	ls, err := lines(filepath.Join(d, "fast.csv"))
	if err != nil {
		return nil, nil, err
	}
	if len(ls) == 0 {
		return []string{""}, nil, nil
	}
	hdr := strings.Split(pycompat.Strip(ls[0]), ",")
	var rows []Row
	for _, l := range ls[1:] {
		p := strings.Split(pycompat.Strip(l), ",")
		if len(p) != len(hdr) {
			continue
		}
		r := Row{}
		ok := true
		for i, h := range hdr {
			v, err := pycompat.ParseFloat(p[i])
			if err != nil {
				ok = false
				break
			}
			r[h] = v
		}
		if ok {
			rows = append(rows, r)
		}
	}
	return hdr, rows, nil
}

// Sample is one counter interval: its end time relative to uptime_start and
// the per-second rate of each CPU.
type Sample struct {
	T     float64
	Rates map[int]float64
}

var totalRE = regexp.MustCompile(`^Total test time: ([\d.]+)`)

// counters reads simpleperf --interval output, which is cumulative, as
// per-interval rates.
func counters(d, event string) []Sample {
	ls, err := lines(filepath.Join(d, "cycles.txt"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		fail("%v", err)
	}
	pat := regexp.MustCompile(`^\s*(\d+)\s+([\d,]+)\s+` + regexp.QuoteMeta(event) + `\b`)
	type block struct {
		t float64
		c map[int]int64
	}
	var blocks []block
	cur := map[int]int64{}
	for _, l := range ls {
		if m := pat.FindStringSubmatch(l); m != nil {
			cpu, _ := strconv.Atoi(m[1])
			n, _ := strconv.ParseInt(strings.ReplaceAll(m[2], ",", ""), 10, 64)
			cur[cpu] = n
		}
		if m := totalRE.FindStringSubmatch(l); m != nil {
			blocks = append(blocks, block{pyFloat(m[1]), cur})
			cur = map[int]int64{}
		}
	}
	var out []Sample
	pt, pc := 0.0, map[int]int64{}
	for _, b := range blocks {
		if b.t > pt {
			rates := map[int]float64{}
			for k, v := range b.c {
				rates[k] = float64(v-pc[k]) / (b.t - pt)
			}
			out = append(out, Sample{b.t, rates})
		}
		pt, pc = b.t, b.c
	}
	return out
}

// Event is one trace line: time, tracepoint and arguments.
type Event struct {
	T          float64
	Name, Args string
}

var traceRE = regexp.MustCompile(`\s(\d+\.\d+): (\w+): (.*)$`)

func trace(d string) []Event {
	ls, err := lines(filepath.Join(d, "trace.txt"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		fail("%v", err)
	}
	var ev []Event
	for _, l := range ls {
		if strings.HasPrefix(l, "#") {
			continue
		}
		if m := traceRE.FindStringSubmatch(strings.TrimSuffix(l, "\n")); m != nil {
			ev = append(ev, Event{pyFloat(m[1]), m[2], m[3]})
		}
	}
	return ev
}

var (
	reqRE = regexp.MustCompile(`state=(\d+) cpu_id=(\d+)`)
	lmhRE = regexp.MustCompile(`cpu(\d+) thermal limit frequency (\d+)`)
)

type point struct{ t, v float64 }

func series(ev []Event, kind string, cpu int) []point {
	var out []point
	for _, e := range ev {
		var m []string
		switch {
		case kind == "req" && e.Name == "cpu_frequency":
			if m = reqRE.FindStringSubmatch(e.Args); m != nil {
				m[1], m[2] = m[2], m[1]
			}
		case kind == "lmh" && e.Name == "thermal_hw_freq_limit":
			m = lmhRE.FindStringSubmatch(e.Args)
		}
		if m == nil {
			continue
		}
		c, _ := strconv.Atoi(m[1])
		v, _ := strconv.ParseInt(m[2], 10, 64)
		if c == cpu {
			out = append(out, point{e.T, float64(v)})
		}
	}
	return out
}

// twMean is the time-weighted mean of a step function on [a,b); nil when it
// has no value there.
func twMean(seq []point, a, b float64, initial *float64) *float64 {
	val := initial
	acc, tot, last := 0.0, 0.0, a
	for _, p := range seq {
		if p.t < a {
			v := p.v
			val = &v
			continue
		}
		if p.t >= b {
			break
		}
		if val != nil {
			acc += *val * (p.t - last)
			tot += p.t - last
		}
		v := p.v
		val, last = &v, p.t
	}
	if val != nil {
		acc += *val * (b - last)
		tot += b - last
	}
	if tot == 0 {
		return nil
	}
	r := acc / tot
	return &r
}

// pmuWindow is the mean PMU clock (GHz) and IPC of cpu over the counter
// intervals (t-0.1, t] inside [a,b); nil without samples.
func pmuWindow(cyc, ins []Sample, st0 float64, cpu int, a, b float64) (*float64, *float64) {
	var clks, ipcs []float64
	for i := 0; i < len(cyc) && i < len(ins); i++ {
		t := cyc[i].T
		p := cyc[i].Rates[cpu]
		if !(a <= st0+t-0.1 && st0+t <= b && p != 0) {
			continue
		}
		in, ok := ins[i].Rates[cpu]
		if !ok {
			fail("instructions interval %d has no cpu %d", i, cpu)
		}
		clks = append(clks, p)
		ipcs = append(ipcs, in/p)
	}
	if len(clks) == 0 {
		return nil, nil
	}
	clk := pycompat.Mean(clks) / 1e9
	ipc := pycompat.Mean(ipcs)
	return &clk, &ipc
}

// scaled is round(v/div, nd); nil when v is missing or zero.
func scaled(v *float64, div float64, nd int) any {
	if v == nil || *v == 0 {
		return nil
	}
	return pycompat.Round(*v/div, nd)
}

// Window are the inputs of the window statistics of one step.
type Window struct {
	Meta   *pycompat.Obj
	Rows   []Row
	Cycles []Sample
	Instr  []Sample
	Events []Event
}

// Stats are the statistics of one CPU over [a,b).
func (w Window) Stats(cpu int, a, b float64) *pycompat.Obj {
	st0 := metaFloat(w.Meta, "uptime_start")
	pol, lmhKey, tjKey := 0, "lmh0", "tj0_max"
	if cpu >= 6 {
		pol, lmhKey, tjKey = 6, "lmh6", "tj1_max"
	}
	req := twMean(series(w.Events, "req", cpu), a, b, nil)
	base := Base[lmhKey]
	lmh := twMean(series(w.Events, "lmh", pol), a, b, &base)
	clk, ipc := pmuWindow(w.Cycles, w.Instr, st0, cpu, a, b)
	var tj []float64
	for _, r := range w.Rows {
		if u := r.Col("uptime"); a <= u && u < b {
			tj = append(tj, r.Col(tjKey))
		}
	}
	ls := metaFloat(w.Meta, "load_start")
	var over, tjMed any
	if clk != nil && *clk != 0 && req != nil && *req != 0 {
		over = pycompat.Round(*clk*1e6 / *req, 3)
	}
	if len(tj) > 0 {
		tjMed = pycompat.Round(pycompat.Median(tj)/1000, 1)
	}
	return pycompat.NewObj("win", []float64{pycompat.Round(a-ls, 1), pycompat.Round(b-ls, 1)},
		"req_ghz", scaled(req, 1e6, 3), "lmh_ghz", scaled(lmh, 1e6, 3), "pmu_ghz", scaled(clk, 1, 3),
		"pmu_over_req", over, "ipc", scaled(ipc, 1, 2), "tj_median_c", tjMed)
}

func column(rows []Row, k string) []float64 {
	out := make([]float64, len(rows))
	for i, r := range rows {
		out[i] = r.Col(k)
	}
	return out
}

func lmhDropAndTail(s *pycompat.Obj, rows, tail []Row, t0 float64) {
	for _, kt := range [][2]string{{"lmh6", "tj1_max"}, {"lmh0", "tj0_max"}} {
		key, tj := kt[0], kt[1]
		var first any
		for _, r := range rows {
			if r.Col("uptime") >= t0 && r.Col(key) < Base[key] {
				first = pycompat.NewObj("dt_s", pycompat.Round(r.Col("uptime")-t0, 3), "limit", r.Col(key), "tj_c", r.Col(tj)/1000)
				break
			}
		}
		s.Set(key+"_first_drop", first)
		if len(tail) > 0 {
			s.Set(key+"_tail_median", pycompat.Median(column(tail, key)))
			temps := column(tail, tj)
			s.Set(tj+"_tail_median_c", pycompat.Round(pycompat.Median(temps)/1000, 1))
			sort.Float64s(temps)
			s.Set(tj+"_tail_p90_c", pycompat.Round(temps[int(math.Floor(0.9*float64(len(tail))))]/1000, 1))
		}
	}
}

func rowMax(r Row, sensors []string) float64 {
	m := r.Col(sensors[0])
	for _, h := range sensors[1:] {
		m = math.Max(m, r.Col(h))
	}
	return m
}

func loadPeak(s *pycompat.Obj, sensors []string, load []Row, t0 float64) {
	pk := load[0]
	for _, r := range load[1:] {
		if rowMax(r, sensors) > rowMax(pk, sensors) {
			pk = r
		}
	}
	ph := sensors[0]
	for _, h := range sensors[1:] {
		if pk.Col(h) > pk.Col(ph) {
			ph = h
		}
	}
	s.Set("load_peak_sensor", []any{ph, pk.Col(ph) / 1000, pycompat.Round(pk.Col("uptime")-t0, 2)})
	n := 0
	for _, r := range load {
		if rowMax(r, sensors) >= 105000 {
			n++
		}
	}
	s.Set("load_samples_ge_105c", n)
}

func tailLeaders(s *pycompat.Obj, sensors []string, tail []Row) {
	type kv struct {
		h string
		v float64
	}
	med := make([]kv, len(sensors))
	for i, h := range sensors {
		med[i] = kv{h, pycompat.Median(column(tail, h)) / 1000}
	}
	var order []string
	lead := map[string]int{}
	for _, r := range tail {
		for _, grp := range []string{"cpu-1-", "cpu-0-"} {
			var best string
			for _, h := range sensors {
				if (strings.HasPrefix(h, grp) || strings.HasPrefix(h, "cpullc-"+grp[4:5])) && (best == "" || r.Col(h) > r.Col(best)) {
					best = h
				}
			}
			if best == "" {
				fail("no %s sensors", grp)
			}
			if _, ok := lead[best]; !ok {
				order = append(order, best)
			}
			lead[best]++
		}
	}
	for i := range med {
		med[i].v = pycompat.Round(med[i].v, 1)
	}
	sort.SliceStable(med, func(i, j int) bool { return med[i].v > med[j].v })
	top := []any{}
	for _, x := range med[:min(6, len(med))] {
		top = append(top, []any{x.h, x.v})
	}
	sort.SliceStable(order, func(i, j int) bool { return lead[order[i]] > lead[order[j]] })
	counts := []any{}
	for _, h := range order[:min(6, len(order))] {
		counts = append(counts, []any{h, lead[h]})
	}
	s.Set("sensor_tail_median_top", top)
	s.Set("sensor_tail_leader_counts", counts)
}

func contains(hdr []string, k string) bool {
	for _, h := range hdr {
		if h == k {
			return true
		}
	}
	return false
}

// sensorLeaders adds the per-sensor leaders of the load and tail windows (v2 layout only).
func sensorLeaders(s *pycompat.Obj, hdr []string, load, tail []Row, t0 float64) {
	var sensors []string
	for _, h := range hdr {
		if strings.HasPrefix(h, "cpu-") || strings.HasPrefix(h, "cpullc-") {
			sensors = append(sensors, h)
		}
	}
	if len(sensors) > 0 && len(load) > 0 {
		loadPeak(s, sensors, load, t0)
	}
	if len(sensors) > 0 && len(tail) > 0 {
		tailLeaders(s, sensors, tail)
	}
}

func dyntjReadback(s *pycompat.Obj, hdr []string, m *pycompat.Obj, load []Row) {
	if !contains(hdr, "dyntj") || len(load) == 0 {
		return
	}
	s.Set("dyntj_readback_frac_target", nil)
	v, ok := m.Get("dyntj")
	if !ok || v == "none" {
		return
	}
	str, isStr := v.(string)
	if !isStr {
		fail("meta.txt dyntj is not text")
	}
	tgt := pyFloat(str)
	n := 0
	for _, r := range load {
		if r.Col("dyntj") == tgt {
			n++
		}
	}
	s.Set("dyntj_readback_frac_target", pycompat.Round(float64(n)/float64(len(load)), 3))
}

func holdRewrites(s *pycompat.Obj, d string) {
	b, err := os.ReadFile(filepath.Join(d, "hold.log"))
	if errors.Is(err, os.ErrNotExist) {
		return
	} else if err != nil {
		fail("%v", err)
	}
	text := strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\r", "\n")
	ls := pycompat.SplitLines(text)
	for _, k := range []string{"dyntj", "policy6", "hwtrip"} {
		n := 0
		for _, l := range ls {
			if strings.Contains(l, "set "+k) {
				n++
			}
		}
		s.Set("hold_rewrites_"+k, n)
	}
}

func releaseTimes(s *pycompat.Obj, rows []Row, t1 float64) {
	for _, key := range []string{"lmh6", "lmh0"} {
		var dt any
		for _, r := range rows {
			if r.Col("uptime") >= t1 && r.Col(key) >= Base[key] {
				dt = pycompat.Round(r.Col("uptime")-t1, 3)
				break
			}
		}
		s.Set(key+"_release_dt_s", dt)
	}
}

func metaGet(m *pycompat.Obj, k string) any {
	v, _ := m.Get(k)
	return v
}

func loadEnd(m *pycompat.Obj, t0 float64) float64 {
	limit := 1e9
	if v, ok := m.Get("load_s"); ok {
		s, isStr := v.(string)
		if !isStr {
			fail("meta.txt load_s is not text")
		}
		limit = pyFloat(s)
	}
	return math.Min(metaFloat(m, "load_end"), t0+limit)
}

func cpuList(m *pycompat.Obj) []int {
	v, _ := m.Get("cpus")
	s, ok := v.(string)
	if !ok {
		fail("meta.txt has no cpus")
	}
	var cpus []int
	for _, c := range strings.Split(s, ",") {
		n, err := pycompat.ParseInt(c)
		if err != nil {
			fail("%v", err)
		}
		cpus = append(cpus, int(n))
	}
	return cpus
}

func (w Window) cpuWindows(cpus []int, t0, t1 float64) *pycompat.Obj {
	out := pycompat.NewObj()
	for _, c := range cpus {
		if c != 0 && c != 6 && c != 7 {
			continue
		}
		var stats []any
		for _, ab := range [][2]float64{{t0 + 0.2, t0 + 1.2}, {t0 + 1.2, t0 + 4.0}, {t1 - 8, t1}} {
			stats = append(stats, w.Stats(c, ab[0], ab[1]))
		}
		out.Set(strconv.Itoa(c), stats)
	}
	return out
}

// Summarize summarizes one step directory.
func Summarize(d string) (s *pycompat.Obj, err error) {
	defer recoverStep(&err)
	m, err := Meta(d)
	if err != nil {
		return nil, err
	}
	hdr, rows, err := fast(d)
	if err != nil {
		return nil, err
	}
	// loads stop via `timeout load_s`; the recorded load_end can be later
	// because the control loop finishes its own iterations first
	t0 := metaFloat(m, "load_start")
	t1 := loadEnd(m, t0)
	cpus := cpuList(m)
	w := Window{Meta: m, Rows: rows, Cycles: counters(d, "cpu-cycles"), Instr: counters(d, "instructions"), Events: trace(d)}
	var load, tail []Row
	for _, r := range rows {
		if u := r.Col("uptime"); t0 <= u && u < t1 {
			load = append(load, r)
			if u >= t1-8 {
				tail = append(tail, r)
			}
		}
	}
	s = pycompat.NewObj()
	for _, k := range []string{"label", "cpus", "kind", "fixf", "dyntj", "hwtrip", "abort_tj", "usb", "batt_temp", "aborted", "abort"} {
		s.Set(k, metaGet(m, k))
	}
	s.Set("samples", len(rows))
	s.Set("load_s", pycompat.Round(t1-t0, 2))
	lmhDropAndTail(s, rows, tail, t0)
	sensorLeaders(s, hdr, load, tail, t0)
	dyntjReadback(s, hdr, m, load)
	if contains(hdr, "p6_max") && len(tail) > 0 {
		s.Set("p6_max_tail_median", pycompat.Median(column(tail, "p6_max")))
	}
	holdRewrites(s, d)
	s.Set("windows", w.cpuWindows(cpus, t0, t1))
	releaseTimes(s, rows, t1)
	return s, nil
}

// Run prints the JSON summary of each step under root.
// Usage: load-thermal ROOT STEP [STEP ...]
func Run(args []string, stdout io.Writer) error {
	if len(args) < 1 {
		return errors.New("usage: load-thermal ROOT STEP [STEP ...]")
	}
	out := []any{}
	for _, n := range args[1:] {
		d := n
		if !filepath.IsAbs(n) {
			d = filepath.Join(args[0], n)
		}
		s, err := Summarize(d)
		if err != nil {
			return fmt.Errorf("%s: %w", d, err)
		}
		out = append(out, s)
	}
	fmt.Fprintln(stdout, pycompat.Dumps(out, 1, false))
	return nil
}
