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
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/cli"
)

// Base is the unthrottled LMH limit of each policy.
var Base = map[string]float64{"lmh6": 4608000, "lmh0": 3628800}

// Row is one fast.csv sample by column name.
type Row map[string]float64

// requiredColumns are the fast.csv columns a summary reads whenever the step
// has samples (lmh_step.sh writes them in both layouts).
var requiredColumns = []string{"uptime", "tj0_max", "tj1_max", "lmh0", "lmh6"}

// lines reads a text file as lines, each with its newline; CR LF and a lone
// CR count as newlines.
func lines(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\r", "\n")
	return slices.Collect(strings.Lines(s)), nil
}

// optionalLines is lines of a file that may be missing (nil then).
func optionalLines(path string) ([]string, error) {
	ls, err := lines(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return ls, err
}

func parseFloat(s string) (float64, error) {
	return strconv.ParseFloat(strings.TrimSpace(s), 64)
}

func firstField(s string) (string, error) {
	f := strings.Fields(s)
	if len(f) == 0 {
		return "", fmt.Errorf("empty value in %q", s)
	}
	return f[0], nil
}

// Meta is meta.txt of a step directory: load_start, load_end and
// uptime_start in Num, every other value in Text. A key is in one of the two,
// whichever line wrote it last: a k=v on a label= or usb= line can write a
// number key as text.
type Meta struct {
	Num  map[string]float64
	Text map[string]string
}

func (m Meta) setNum(k string, v float64) {
	m.Num[k] = v
	delete(m.Text, k)
}

func (m Meta) setText(k, v string) {
	m.Text[k] = v
	delete(m.Num, k)
}

// metaLine folds one trimmed meta.txt line into m.
func metaLine(m Meta, line string) error {
	for _, k := range []string{"load_start", "load_end", "uptime_start"} {
		if !strings.HasPrefix(line, k+"=") {
			continue
		}
		v, err := firstField(strings.Split(line, "=")[1])
		if err != nil {
			return err
		}
		f, err := parseFloat(v)
		if err != nil {
			return err
		}
		m.setNum(k, f)
	}
	if strings.HasPrefix(line, "label=") || strings.HasPrefix(line, "usb=") {
		for _, kv := range strings.Fields(line) {
			if k, v, ok := strings.Cut(kv, "="); ok {
				m.setText(k, v)
			}
		}
	}
	if strings.HasPrefix(line, "ABORT") {
		m.setText("abort", line)
	}
	if strings.HasPrefix(line, "uptime_end=") && strings.Contains(line, "aborted=") {
		v, err := firstField(strings.Split(line, "aborted=")[1])
		if err != nil {
			return err
		}
		m.setText("aborted", v)
	}
	return nil
}

// ReadMeta parses meta.txt of a step directory.
func ReadMeta(d string) (Meta, error) {
	ls, err := lines(filepath.Join(d, "meta.txt"))
	if err != nil {
		return Meta{}, err
	}
	m := Meta{Num: map[string]float64{}, Text: map[string]string{}}
	for _, l := range ls {
		if err := metaLine(m, strings.TrimSpace(l)); err != nil {
			return Meta{}, err
		}
	}
	return m, nil
}

// Float returns a number field.
func (m Meta) Float(k string) (float64, error) {
	if f, ok := m.Num[k]; ok {
		return f, nil
	}
	if _, ok := m.Text[k]; ok {
		return 0, fmt.Errorf("meta.txt %s is not a number", k)
	}
	return 0, fmt.Errorf("meta.txt has no %s", k)
}

// fast reads fast.csv: the header and the rows whose every field is a number.
func fast(d string) ([]string, []Row, error) {
	ls, err := lines(filepath.Join(d, "fast.csv"))
	if err != nil {
		return nil, nil, err
	}
	if len(ls) == 0 {
		return []string{""}, nil, nil
	}
	hdr := strings.Split(strings.TrimSpace(ls[0]), ",")
	var rows []Row
	for _, l := range ls[1:] {
		p := strings.Split(strings.TrimSpace(l), ",")
		if len(p) != len(hdr) {
			continue
		}
		r := Row{}
		ok := true
		for i, h := range hdr {
			v, err := parseFloat(p[i])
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
	if len(rows) > 0 {
		for _, k := range requiredColumns {
			if !slices.Contains(hdr, k) {
				return nil, nil, fmt.Errorf("fast.csv has no column %s", k)
			}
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
func counters(d, event string) ([]Sample, error) {
	ls, err := optionalLines(filepath.Join(d, "cycles.txt"))
	if err != nil {
		return nil, err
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
			t, err := parseFloat(m[1])
			if err != nil {
				return nil, err
			}
			blocks = append(blocks, block{t, cur})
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
	return out, nil
}

// Event is one trace line: time, tracepoint and arguments.
type Event struct {
	T          float64
	Name, Args string
}

var traceRE = regexp.MustCompile(`\s(\d+\.\d+): (\w+): (.*)$`)

func trace(d string) ([]Event, error) {
	ls, err := optionalLines(filepath.Join(d, "trace.txt"))
	if err != nil {
		return nil, err
	}
	var ev []Event
	for _, l := range ls {
		if strings.HasPrefix(l, "#") {
			continue
		}
		m := traceRE.FindStringSubmatch(strings.TrimSuffix(l, "\n"))
		if m == nil {
			continue
		}
		t, err := parseFloat(m[1])
		if err != nil {
			return nil, err
		}
		ev = append(ev, Event{t, m[2], m[3]})
	}
	return ev, nil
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
func pmuWindow(cyc, ins []Sample, st0 float64, cpu int, a, b float64) (clk, ipc *float64, err error) {
	var clks, ipcs []float64
	for i := 0; i < len(cyc) && i < len(ins); i++ {
		t := cyc[i].T
		p := cyc[i].Rates[cpu]
		if !(a <= st0+t-0.1 && st0+t <= b && p != 0) {
			continue
		}
		in, ok := ins[i].Rates[cpu]
		if !ok {
			return nil, nil, fmt.Errorf("instructions interval %d has no cpu %d", i, cpu)
		}
		clks = append(clks, p)
		ipcs = append(ipcs, in/p)
	}
	if len(clks) == 0 {
		return nil, nil, nil
	}
	c, n := mean(clks)/1e9, mean(ipcs)
	return &c, &n, nil
}

// scaled is v/div rounded to nd decimals; nil when v is missing or zero.
func scaled(v *float64, div float64, nd int) *float64 {
	if v == nil || *v == 0 {
		return nil
	}
	r := round(*v/div, nd)
	return &r
}

// Window are the inputs of the window statistics of one step: uptime_start
// and load_start from meta.txt, the fast.csv rows, counters and trace events.
type Window struct {
	UptimeStart, LoadStart float64
	Rows                   []Row
	Cycles                 []Sample
	Instr                  []Sample
	Events                 []Event
}

// Stats are the statistics of one CPU over one window; a nil field has no
// value there.
type Stats struct {
	Win        [2]float64 `json:"win"`
	ReqGHz     *float64   `json:"req_ghz"`
	LMHGHz     *float64   `json:"lmh_ghz"`
	PMUGHz     *float64   `json:"pmu_ghz"`
	PMUOverReq *float64   `json:"pmu_over_req"`
	IPC        *float64   `json:"ipc"`
	TjMedianC  *float64   `json:"tj_median_c"`
}

// Stats are the statistics of one CPU over [a,b).
func (w Window) Stats(cpu int, a, b float64) (Stats, error) {
	pol, lmhKey, tjKey := 0, "lmh0", "tj0_max"
	if cpu >= 6 {
		pol, lmhKey, tjKey = 6, "lmh6", "tj1_max"
	}
	req := twMean(series(w.Events, "req", cpu), a, b, nil)
	base := Base[lmhKey]
	lmh := twMean(series(w.Events, "lmh", pol), a, b, &base)
	clk, ipc, err := pmuWindow(w.Cycles, w.Instr, w.UptimeStart, cpu, a, b)
	if err != nil {
		return Stats{}, err
	}
	var tj []float64
	for _, r := range w.Rows {
		if u := r["uptime"]; a <= u && u < b {
			tj = append(tj, r[tjKey])
		}
	}
	s := Stats{
		Win:    [2]float64{round(a-w.LoadStart, 1), round(b-w.LoadStart, 1)},
		ReqGHz: scaled(req, 1e6, 3), LMHGHz: scaled(lmh, 1e6, 3), PMUGHz: scaled(clk, 1, 3), IPC: scaled(ipc, 1, 2),
	}
	if clk != nil && *clk != 0 && req != nil && *req != 0 {
		over := round(*clk*1e6 / *req, 3)
		s.PMUOverReq = &over
	}
	if len(tj) > 0 {
		med := round(median(tj)/1000, 1)
		s.TjMedianC = &med
	}
	return s, nil
}

func column(rows []Row, k string) []float64 {
	out := make([]float64, len(rows))
	for i, r := range rows {
		out[i] = r[k]
	}
	return out
}

// Summary is the JSON summary of one step; which keys it has depends on the
// layout and on what the step recorded.
type Summary map[string]any

// firstDrop is the first sample at or after load start below the base limit.
type firstDrop struct {
	DtS   float64 `json:"dt_s"`
	Limit float64 `json:"limit"`
	TjC   float64 `json:"tj_c"`
}

func lmhDropAndTail(s Summary, rows, tail []Row, t0 float64) {
	for _, kt := range [][2]string{{"lmh6", "tj1_max"}, {"lmh0", "tj0_max"}} {
		key, tj := kt[0], kt[1]
		var first *firstDrop
		for _, r := range rows {
			if r["uptime"] >= t0 && r[key] < Base[key] {
				first = &firstDrop{round(r["uptime"]-t0, 3), r[key], r[tj] / 1000}
				break
			}
		}
		s[key+"_first_drop"] = first
		if len(tail) > 0 {
			s[key+"_tail_median"] = median(column(tail, key))
			temps := column(tail, tj)
			s[tj+"_tail_median_c"] = round(median(temps)/1000, 1)
			sort.Float64s(temps)
			s[tj+"_tail_p90_c"] = round(temps[int(math.Floor(0.9*float64(len(tail))))]/1000, 1)
		}
	}
}

func rowMax(r Row, sensors []string) float64 {
	m := r[sensors[0]]
	for _, h := range sensors[1:] {
		m = math.Max(m, r[h])
	}
	return m
}

func loadPeak(s Summary, sensors []string, load []Row, t0 float64) {
	pk := load[0]
	for _, r := range load[1:] {
		if rowMax(r, sensors) > rowMax(pk, sensors) {
			pk = r
		}
	}
	ph := sensors[0]
	for _, h := range sensors[1:] {
		if pk[h] > pk[ph] {
			ph = h
		}
	}
	s["load_peak_sensor"] = []any{ph, pk[ph] / 1000, round(pk["uptime"]-t0, 2)}
	n := 0
	for _, r := range load {
		if rowMax(r, sensors) >= 105000 {
			n++
		}
	}
	s["load_samples_ge_105c"] = n
}

func tailLeaders(s Summary, sensors []string, tail []Row) error {
	type kv struct {
		h string
		v float64
	}
	med := make([]kv, len(sensors))
	for i, h := range sensors {
		med[i] = kv{h, median(column(tail, h)) / 1000}
	}
	var order []string
	lead := map[string]int{}
	for _, r := range tail {
		for _, grp := range []string{"cpu-1-", "cpu-0-"} {
			var best string
			for _, h := range sensors {
				if (strings.HasPrefix(h, grp) || strings.HasPrefix(h, "cpullc-"+grp[4:5])) && (best == "" || r[h] > r[best]) {
					best = h
				}
			}
			if best == "" {
				return fmt.Errorf("no %s sensors", grp)
			}
			if _, ok := lead[best]; !ok {
				order = append(order, best)
			}
			lead[best]++
		}
	}
	for i := range med {
		med[i].v = round(med[i].v, 1)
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
	s["sensor_tail_median_top"] = top
	s["sensor_tail_leader_counts"] = counts
	return nil
}

// sensorLeaders adds the per-sensor leaders of the load and tail windows (v2 layout only).
func sensorLeaders(s Summary, hdr []string, load, tail []Row, t0 float64) error {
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
		return tailLeaders(s, sensors, tail)
	}
	return nil
}

func dyntjReadback(s Summary, hdr []string, m Meta, load []Row) error {
	if !slices.Contains(hdr, "dyntj") || len(load) == 0 {
		return nil
	}
	s["dyntj_readback_frac_target"] = nil
	str, ok := m.Text["dyntj"]
	if !ok || str == "none" {
		return nil
	}
	tgt, err := parseFloat(str)
	if err != nil {
		return err
	}
	n := 0
	for _, r := range load {
		if r["dyntj"] == tgt {
			n++
		}
	}
	s["dyntj_readback_frac_target"] = round(float64(n)/float64(len(load)), 3)
	return nil
}

func holdRewrites(s Summary, d string) error {
	ls, err := lines(filepath.Join(d, "hold.log"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	for _, k := range []string{"dyntj", "policy6", "hwtrip"} {
		n := 0
		for _, l := range ls {
			if strings.Contains(l, "set "+k) {
				n++
			}
		}
		s["hold_rewrites_"+k] = n
	}
	return nil
}

func releaseTimes(s Summary, rows []Row, t1 float64) {
	for _, key := range []string{"lmh6", "lmh0"} {
		var dt *float64
		for _, r := range rows {
			if r["uptime"] >= t1 && r[key] >= Base[key] {
				v := round(r["uptime"]-t1, 3)
				dt = &v
				break
			}
		}
		s[key+"_release_dt_s"] = dt
	}
}

// loadEnd is load_end, capped at load_start + load_s: loads stop via
// `timeout load_s`, and the recorded load_end can be later because the
// control loop finishes its own iterations first.
func loadEnd(m Meta, t0 float64) (float64, error) {
	end, err := m.Float("load_end")
	if err != nil {
		return 0, err
	}
	limit := 1e9
	if s, ok := m.Text["load_s"]; ok {
		if limit, err = parseFloat(s); err != nil {
			return 0, err
		}
	}
	return math.Min(end, t0+limit), nil
}

func cpuList(m Meta) ([]int, error) {
	s, ok := m.Text["cpus"]
	if !ok {
		return nil, errors.New("meta.txt has no cpus")
	}
	var cpus []int
	for _, c := range strings.Split(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(c))
		if err != nil {
			return nil, err
		}
		cpus = append(cpus, n)
	}
	return cpus, nil
}

func (w Window) cpuWindows(cpus []int, t0, t1 float64) (map[string][]Stats, error) {
	out := map[string][]Stats{}
	for _, c := range cpus {
		if c != 0 && c != 6 && c != 7 {
			continue
		}
		var stats []Stats
		for _, ab := range [][2]float64{{t0 + 0.2, t0 + 1.2}, {t0 + 1.2, t0 + 4.0}, {t1 - 8, t1}} {
			st, err := w.Stats(c, ab[0], ab[1])
			if err != nil {
				return nil, err
			}
			stats = append(stats, st)
		}
		out[strconv.Itoa(c)] = stats
	}
	return out, nil
}

// readWindow reads what the window statistics of a step directory use, and
// the fast.csv header.
func readWindow(d string, m Meta) (w Window, hdr []string, err error) {
	if w.UptimeStart, err = m.Float("uptime_start"); err != nil {
		return w, nil, err
	}
	if w.LoadStart, err = m.Float("load_start"); err != nil {
		return w, nil, err
	}
	if hdr, w.Rows, err = fast(d); err != nil {
		return w, nil, err
	}
	if w.Cycles, err = counters(d, "cpu-cycles"); err != nil {
		return w, nil, err
	}
	if w.Instr, err = counters(d, "instructions"); err != nil {
		return w, nil, err
	}
	w.Events, err = trace(d)
	return w, hdr, err
}

var metaKeys = []string{"label", "cpus", "kind", "fixf", "dyntj", "hwtrip", "abort_tj", "usb", "batt_temp", "aborted", "abort"}

// Summarize summarizes one step directory.
func Summarize(d string) (Summary, error) {
	m, err := ReadMeta(d)
	if err != nil {
		return nil, err
	}
	w, hdr, err := readWindow(d, m)
	if err != nil {
		return nil, err
	}
	t0 := w.LoadStart
	t1, err := loadEnd(m, t0)
	if err != nil {
		return nil, err
	}
	cpus, err := cpuList(m)
	if err != nil {
		return nil, err
	}
	var load, tail []Row
	for _, r := range w.Rows {
		if u := r["uptime"]; t0 <= u && u < t1 {
			load = append(load, r)
			if u >= t1-8 {
				tail = append(tail, r)
			}
		}
	}
	s := Summary{}
	for _, k := range metaKeys {
		if v, ok := m.Text[k]; ok {
			s[k] = v
		} else {
			s[k] = nil
		}
	}
	s["samples"] = len(w.Rows)
	s["load_s"] = round(t1-t0, 2)
	lmhDropAndTail(s, w.Rows, tail, t0)
	if err := sensorLeaders(s, hdr, load, tail, t0); err != nil {
		return nil, err
	}
	if err := dyntjReadback(s, hdr, m, load); err != nil {
		return nil, err
	}
	if slices.Contains(hdr, "p6_max") && len(tail) > 0 {
		s["p6_max_tail_median"] = median(column(tail, "p6_max"))
	}
	if err := holdRewrites(s, d); err != nil {
		return nil, err
	}
	if s["windows"], err = w.cpuWindows(cpus, t0, t1); err != nil {
		return nil, err
	}
	releaseTimes(s, w.Rows, t1)
	return s, nil
}

// Run prints the JSON summary of each step under root.
// Usage: load-thermal ROOT STEP [STEP ...]
func Run(args []string, stdout io.Writer) error {
	if len(args) < 1 {
		return errors.New("usage: load-thermal ROOT STEP [STEP ...]")
	}
	out := []Summary{}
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
	return cli.WriteJSON(stdout, out, " ")
}
