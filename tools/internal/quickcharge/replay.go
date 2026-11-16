package quickcharge

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/cli"
	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

// CheckError is a failed replay check.
type CheckError struct {
	Name    string
	Details *pycompat.Obj
}

func (e *CheckError) Error() string {
	return fmt.Sprintf("check failed: %s %s", e.Name, pycompat.Dumps(e.Details, -1, false))
}

// replay runs fixture updates on one ATL table; each check fails the run and
// records its details in cases.
type replay struct {
	ucode, gcode map[uint64]insn
	table        [][]string
	hot, cold    int
	cases        []any
}

func newReplay(ucode, gcode map[uint64]insn, table [][]string) (*replay, error) {
	hot, err := hotIndex(table)
	if err != nil {
		return nil, err
	}
	return &replay{ucode: ucode, gcode: gcode, table: table, hot: hot, cold: hot - 1}, nil
}

// create runs the updater; with seed, its hot row starts as a copy of seed's
// and allocations start at alloc.
func (r *replay) create(ffc bool, cur uint64, seed *update, alloc uint64) (*update, error) {
	u := newUpdate(r.ucode, r.table, r.hot, ffc, [][3]uint64{{4000, cur, 100}}, 0)
	if seed != nil {
		for i := range uint64(72) {
			u.mem[addrT+uint64(r.hot*72)+i] = seed.mem[addrT+uint64(r.hot*72)+i]
		}
		u.nextAlloc = alloc
	}
	return u, u.run()
}

func (r *replay) check(name string, ok bool, details *pycompat.Obj) error {
	if !ok {
		return &CheckError{name, details}
	}
	r.cases = append(r.cases, pycompat.NewObj("name", name, "passed", true, "details", details))
	return nil
}

func (r *replay) gate(u *update, temp int64) (int64, error) {
	res, err := gateFrom(u, r.gcode, temp, r.cold, 0, true)
	if err != nil {
		return 0, err
	}
	v, _ := res.Get("return")
	return v.(int64), nil
}

func (r *replay) field(u *update, offset uint64) uint64 {
	return u.gate.load(addrT+uint64(r.hot*72)+offset, 4)
}

type steps struct {
	r   *replay
	err error
}

func (s *steps) create(ffc bool, cur uint64, seed *update, alloc uint64) *update {
	if s.err != nil {
		return nil
	}
	u, err := s.r.create(ffc, cur, seed, alloc)
	s.err = err
	return u
}

func (s *steps) gate(u *update, temp int64) int64 {
	if s.err != nil {
		return 0
	}
	v, err := s.r.gate(u, temp)
	s.err = err
	return v
}

func (s *steps) check(name string, ok bool, kv ...any) {
	if s.err == nil {
		s.err = s.r.check(name, ok, pycompat.NewObj(kv...))
	}
}

func (s *steps) singleUpdates() (normal, ffc *update) {
	r := s.r
	normal = s.create(false, 1000, nil, 0)
	if s.err != nil {
		return nil, nil
	}
	s.check("normal voltage rows do not change permission current", r.field(normal, 16) == 0, "max_current", r.field(normal, 16))
	g := s.gate(normal, 480)
	s.check("normal-only update still rejects 48C", g == -1, "gate_return", g)
	ffc = s.create(true, 1000, nil, 0)
	if s.err != nil {
		return nil, nil
	}
	s.check("FFC update can change shared max_current", r.field(ffc, 16) == 1000, "max_current", r.field(ffc, 16))
	g = s.gate(ffc, 480)
	s.check("FFC alone leaves normal voltage path missing", g == -1, "gate_return", g, "normal_count", r.field(ffc, 24))
	return normal, ffc
}

func (s *steps) combined() *update {
	both := s.create(false, 1000, nil, 0)
	// Retain this updater's payload and allocator, but copy the first synthetic update's table.
	u := s.create(true, 1000, both, 0x610000)
	for _, temp := range []int64{480, 490, 550, 800} {
		g := s.gate(u, temp)
		s.check("populating zero-current hot tail admits "+pycompat.FloatRepr(float64(temp)/10)+"C", g == 0, "temp_deci_c", temp, "gate_return", g)
	}
	return u
}

func (s *steps) boundsKept(nodes []*update, labels []string) {
	var original []byte
	for _, rw := range s.r.table {
		for _, v := range rw[:4] {
			original = binary.LittleEndian.AppendUint32(original, uint32(atoi(v)))
		}
	}
	for i, u := range nodes {
		var actual []byte
		for row := range s.r.table {
			for j := range 16 {
				actual = append(actual, u.mem[addrT+uint64(row*72+j)])
			}
		}
		same := bytes.Equal(actual, original)
		s.check(labels[i]+" updater keeps all temperature bounds and hysteresis", same, "temperature_and_hysteresis_bytes_unchanged", same)
	}
}

func (s *steps) zeroRestore(u *update) {
	u0 := s.create(true, 0, u, 0x620000)
	g := s.gate(u0, 490)
	if s.err != nil {
		return
	}
	n := s.r.field(u0, 24)
	s.check("zero FCC restores deny but not original voltage memory", g == -1 && n == 1, "gate_return", g, "normal_count_after_restore", n)
}

func writeOutput(path string, v *pycompat.Obj) error {
	return os.WriteFile(path, []byte(pycompat.Dumps(v, 2, false)+"\n"), 0o644)
}

func parseReplayArgs(args []string) (cli.Args, [][]string, string, error) {
	a, err := cli.Parse(args, 3, nil, nil)
	if err != nil {
		return a, nil, "", err
	}
	table, tableSHA, err := readTable(a.Pos[1])
	return a, table, tableSHA, err
}

// RunBAA executes the real BAA updater core followed by the temperature gate.
// Usage: quickcharge-baa KO TABLE OUTPUT.json
func RunBAA(args []string, stdout io.Writer) (err error) {
	defer recoverErr(&err)
	a, table, tableSHA, err := parseReplayArgs(args)
	if err != nil {
		return err
	}
	ucode, err := loadCode(a.Pos[0], "strategy_quickchg_smartchg_update_baa_para")
	if err != nil {
		return err
	}
	gcode, err := loadCode(a.Pos[0], "mca_quick_charge_can_tbat_do_charge")
	if err != nil {
		return err
	}
	r, err := newReplay(ucode, gcode, table)
	if err != nil {
		return err
	}
	s := &steps{r: r}
	normal, ffc := s.singleUpdates()
	u := s.combined()
	if s.err == nil {
		s.boundsKept([]*update{normal, ffc, u}, []string{"normal", "FFC", "combined"})
	}
	if s.zeroRestore(u); s.err != nil {
		return s.err
	}
	writes := make([]any, len(u.writes))
	for i, w := range u.writes {
		writes[i] = w[:]
	}
	out := pycompat.NewObj(
		"scope", "Actual updater/gate instruction windows; synthetic memory and explicit external-call substitutes. Fixture voltage/current values are not device settings; no ioctl or mmap performed.",
		"driver_sha256", Pin, "table_sha256", tableSHA,
		"finding", "BAA interface can mutate shared max_current/voltage rows, but has no own high-temperature boundary or exact rollback guarantee. Raising the open-ended hot tail permits beyond any desired new finite cutoff; unsuitable as a standalone target-B controller.",
		"case_count", len(r.cases), "cases", r.cases, "updater_trace", hexList(u.path), "updater_writes", writes)
	if err := writeOutput(a.Pos[2], out); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "BAA_GATE_REPLAY:", len(r.cases), "PASS; normal-only denies; combined permits open-ended hot tail; finite custom cutoff absent.")
	return nil
}

var gateCases = []struct {
	temp     int64
	hot      bool
	hys      int64
	running  bool
	expected int64
}{
	{479, false, 0, true, 0}, {480, false, 0, true, -1}, {481, false, 0, true, -1}, {484, true, 1, false, -1},
	{479, true, 1, false, -1}, {463, true, 1, false, -1}, {460, true, 1, false, -1}, {459, true, 1, false, 0},
	{450, true, 1, false, 0}, {470, true, 0, false, 0},
}

// RunGate replays the temperature gate on each table case.
// Usage: quickcharge-gate KO TABLE OUTPUT.json
func RunGate(args []string, stdout io.Writer) (err error) {
	defer recoverErr(&err)
	a, table, tableSHA, err := parseReplayArgs(args)
	if err != nil {
		return err
	}
	code, err := loadCode(a.Pos[0], "mca_quick_charge_can_tbat_do_charge")
	if err != nil {
		return err
	}
	hot, err := hotIndex(table)
	if err != nil {
		return err
	}
	cases := []any{}
	for _, c := range gateCases {
		prev := hot - 1
		if c.hot {
			prev = hot
		}
		r, err := newGate(code, table, c.temp, prev, c.hys, c.running).run()
		if err != nil {
			return err
		}
		ret, _ := r.Get("return")
		for _, kv := range [][2]any{{"temp_deci_c", c.temp}, {"previous_index", prev}, {"hys_direction", c.hys}, {"already_running", c.running}, {"expected_return", c.expected}, {"passed", ret == c.expected}} {
			r.Set(kv[0].(string), kv[1])
		}
		if ret != c.expected {
			return errors.New("gate case failed: " + pycompat.Dumps(r, -1, false))
		}
		cases = append(cases, r)
	}
	out := pycompat.NewObj("driver_sha256", Pin, "table_sha256", tableSHA,
		"scope", "Actual captured AArch64 instruction flow, synthetic driver/table memory, explicit external call substitutes; starts after prologue and ends before epilogue; not live state, not full monitor or hardware safety test.",
		"start", "0x83a4", "end_before", "0x84c0", "case_count", len(cases), "cases", cases)
	if err := writeOutput(a.Pos[2], out); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "GATE_INSTRUCTION_REPLAY:", len(cases), "PASS; 480 rejects; hot-hysteresis 460 rejects, 459 accepts.")
	return nil
}
