// Package quickcharge replays captured AArch64 instruction windows of the
// pinned quick-charge KO offline: the temperature gate
// (mca_quick_charge_can_tbat_do_charge, .text+0x83a4..0x84c0) and the BAA
// updater (strategy_quickchg_smartchg_update_baa_para, 0xad1c..0xb0dc)
// followed by the gate. Memory is synthetic; temperature, logging, FG
// fast-charge, allocation, copy and free calls have explicit substitutes. No
// device nodes are read or written; this is not a live hardware test or a
// full charging model.
package quickcharge

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Pin is the SHA-256 of the only quick-charge KO the replay was checked against.
const Pin = "5a6ecc2235540296c1adf1f2356e075f4797ca2f960d1ca1714a703e12911a18"

// val is an integer as the replay sees it: the 64-bit pattern, and whether
// the value is negative (an immediate or a sign-extended shift result).
// Registers and memory hold only the low 64 bits; comparisons of raw values
// need the sign.
type val struct {
	u   uint64
	neg bool
}

func unsigned(u uint64) val { return val{u: u} }
func signedVal(i int64) val { return val{u: uint64(i), neg: i < 0} }

func (a val) less(b val) bool {
	switch {
	case a.neg != b.neg:
		return a.neg
	case a.neg:
		return int64(a.u) < int64(b.u)
	}
	return a.u < b.u
}

// signed is the two's-complement value of the low n bits.
func signed(u uint64, n uint) int64 {
	if n == 64 {
		return int64(u)
	}
	u &= 1<<n - 1
	if u&(1<<(n-1)) != 0 {
		return int64(u) - 1<<n
	}
	return int64(u)
}

type insn struct{ op, arg string }

type cmpState struct {
	x, y  val
	width uint
}

// gate is the register and memory state of one replay.
type gate struct {
	code  map[uint64]insn
	temp  int64
	r     map[string]uint64
	mem   map[uint64]byte
	path  []uint64
	calls []gateCall
	cmp   cmpState
	// err is the first operand or call the replay could not execute; the
	// run stops after the instruction that set it.
	err error
	// sxtw lets a shift operand sign-extend a word (the updater needs it).
	sxtw bool
	// record, when set, sees every memory write.
	record func(a uint64, n int, v uint64)
}

// Synthetic addresses of the driver structure, the temperature table and the stack.
const (
	addrD = 0x100000
	addrT = 0x200000
	addrS = 0x300000
)

// tableRow is the part of a temperature table row the replay uses: the
// temperature bounds and hysteresis (0..3) and the maximum current (4).
type tableRow [5]int64

// row is table[i]; a negative i counts from the end.
func row(table []tableRow, i int) tableRow {
	if i < 0 {
		i += len(table)
	}
	return table[i]
}

func newGate(code map[uint64]insn, table []tableRow, temp int64, previous int, hys int64, running bool) *gate {
	g := &gate{code: code, temp: temp, r: map[string]uint64{}, mem: map[uint64]byte{}, cmp: cmpState{width: 64}}
	g.set("sp", unsigned(addrS))
	g.set("x19", unsigned(addrD))
	g.set("x20", signedVal(int64(previous)))
	g.set("x23", unsigned(addrT))
	g.set("w22", unsigned(b2u(!running)))
	g.put(addrD+2328, uint64(len(table)), 4)
	g.put(addrD+2336, addrT, 8)
	g.put(addrD+2816, uint64(previous), 4)
	g.put(addrD+2580, uint64(hys), 4)
	g.put(addrD+2716, uint64(row(table, previous)[4]), 4)
	g.put(addrD+2568, 0, 4)
	for i, rw := range table {
		base := uint64(addrT + i*72)
		for j := range 5 {
			g.put(base+uint64(j*4), uint64(rw[j]), 4)
		}
		// Minimal usable normal volt table, no FFC; the volt contents aren't read here.
		v := uint64(0)
		if rw[4] != 0 {
			v = 0x400000
		}
		g.put(base+24, v, 4)
	}
	return g
}

func b2u(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// fail records the first error of the run.
func (g *gate) fail(format string, a ...any) {
	if g.err == nil {
		g.err = fmt.Errorf(format, a...)
	}
}

func (g *gate) get(k string) val {
	if strings.HasPrefix(k, "#") {
		return g.immediate(k[1:])
	}
	switch {
	case k == "xzr" || k == "wzr":
		return val{}
	case strings.HasPrefix(k, "w"):
		return unsigned(g.r["x"+k[1:]] & 0xffffffff)
	}
	return unsigned(g.r[k])
}

// immediate parses an operand literal: optional sign, then decimal or
// 0x-prefixed hexadecimal digits.
func (g *gate) immediate(s string) val {
	neg := strings.HasPrefix(s, "-")
	t := strings.TrimPrefix(strings.TrimPrefix(s, "-"), "+")
	base := 10
	if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") {
		base, t = 16, t[2:]
	}
	u, err := strconv.ParseUint(t, base, 64)
	if err != nil {
		g.fail("immediate %q: %w", s, err)
		return val{}
	}
	if neg && u != 0 {
		return val{u: -u, neg: true}
	}
	return unsigned(u)
}

func (g *gate) set(k string, v val) {
	switch {
	case k == "xzr" || k == "wzr":
	case strings.HasPrefix(k, "w"):
		g.r["x"+k[1:]] = v.u & 0xffffffff
	default:
		g.r[k] = v.u
	}
}

func (g *gate) put(a, v uint64, n int) {
	for i := range n {
		g.mem[a+uint64(i)] = byte(v >> (8 * i))
	}
	if g.record != nil {
		g.record(a, n, v)
	}
}

func (g *gate) load(a uint64, n int) uint64 {
	var v uint64
	for i := range n {
		v |= uint64(g.mem[a+uint64(i)]) << (8 * i)
	}
	return v
}

var addressRE = regexp.MustCompile(`^\[([^]]+)\](!?)$`)

func (g *gate) address(s string) uint64 {
	m := addressRE.FindStringSubmatch(s)
	if m == nil {
		g.fail("address operand %q", s)
		return 0
	}
	parts := operands(m[1])
	v := g.get(parts[0]).u
	if len(parts) > 1 {
		delta := g.get(parts[1])
		if len(parts) > 2 {
			delta = g.shift(delta, parts[2])
		}
		v += delta.u
	}
	if m[2] != "" {
		g.set(parts[0], unsigned(v))
	}
	return v
}

func (g *gate) shift(v val, s string) val {
	if s == "sxtw" && g.sxtw {
		return signedVal(signed(v.u, 32))
	}
	f := strings.Fields(s)
	if len(f) != 2 {
		g.fail("shift %q", s)
		return v
	}
	n := g.immediate(strings.TrimLeft(f[1], "#")).u
	switch f[0] {
	case "lsl":
		return unsigned(v.u << n)
	case "lsr":
		return unsigned(v.u >> n)
	case "asr":
		return signedVal(int64(v.u) >> n)
	}
	g.fail("shift %q", s)
	return v
}

// operands splits an operand list on the commas outside brackets.
func operands(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] != ',' || insideBrackets(s[i+1:]) {
			continue
		}
		out = append(out, s[start:i])
		j := i + 1
		for j < len(s) && strings.ContainsRune(" \t\n\r\f\v", rune(s[j])) {
			j++
		}
		start, i = j, j-1
	}
	return append(out, s[start:])
}

// insideBrackets reports a ']' before any '[' in rest.
func insideBrackets(rest string) bool {
	for _, c := range rest {
		switch c {
		case '[':
			return false
		case ']':
			return true
		}
	}
	return false
}

func (g *gate) branchTarget(s string) uint64 {
	f := strings.Fields(s)
	if len(f) == 0 {
		g.fail("branch target %q", s)
		return 0
	}
	u, err := strconv.ParseUint(f[0], 16, 64)
	if err != nil {
		g.fail("branch target %q: %w", s, err)
	}
	return u
}

var calleeRE = regexp.MustCompile(`<([^>]+)>`)

func (g *gate) callee(arg string) string {
	m := calleeRE.FindStringSubmatch(arg)
	if m == nil {
		g.fail("call without symbol: %q", arg)
		return ""
	}
	return m[1]
}

func splitArg(arg string) []string {
	head, _, _ := strings.Cut(arg, "//")
	return operands(strings.TrimSpace(head))
}

// widthUnlessW is 32 for a w register and 64 otherwise; widthIfX is 64 for
// an x register and 32 otherwise (the gate and the updater differ on xzr/wzr
// and sp only in which spelling they test).
func widthUnlessW(reg string) uint {
	if strings.HasPrefix(reg, "w") {
		return 32
	}
	return 64
}

func widthIfX(reg string) uint {
	if strings.HasPrefix(reg, "x") {
		return 64
	}
	return 32
}

// Gate opcode handlers; each returns the branch target, or ok=false to fall through.
type gateOp func(g *gate, op, arg string, a []string) (uint64, bool)

var gateOps = map[string]gateOp{
	"bl": (*gate).opBL, "adrp": (*gate).opZero, "mov": (*gate).opMov, "movk": (*gate).opMovk,
	"add": (*gate).opAddSub, "sub": (*gate).opAddSub, "ldr": (*gate).opLoad, "ldrb": (*gate).opLoad, "ldrsw": (*gate).opLoad,
	"str": (*gate).opStore, "strb": (*gate).opStore, "cmp": (*gate).opCmp, "smull": (*gate).opSmull, "smaddl": (*gate).opSmaddl,
	"lsr": (*gate).opShift, "asr": (*gate).opShift, "lsl": (*gate).opShift,
	"b": (*gate).opB, "b.": (*gate).opBCond, "cbz": (*gate).opCbz, "cbnz": (*gate).opCbz, "tbz": (*gate).opTbz, "tbnz": (*gate).opTbz,
}

// run executes the gate window and returns its result.
func (g *gate) run() (gateResult, error) {
	pc := uint64(0x83a4)
	for range 600 {
		if pc == 0x84c0 {
			return g.result(), nil
		}
		g.path = append(g.path, pc)
		in, ok := g.code[pc]
		if !ok {
			return gateResult{}, fmt.Errorf("no instruction at %#x", pc)
		}
		key := in.op
		if strings.HasPrefix(key, "b.") {
			key = "b."
		}
		h := gateOps[key]
		if h == nil {
			return gateResult{}, fmt.Errorf("unsupported %#x %s %s", pc, in.op, in.arg)
		}
		target, jump := h(g, in.op, in.arg, splitArg(in.arg))
		if g.err != nil {
			return gateResult{}, g.err
		}
		if jump {
			pc = target
		} else {
			pc += 4
		}
	}
	return gateResult{}, errors.New("budget exceeded")
}

func hexList(xs []uint64) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = fmt.Sprintf("0x%x", x)
	}
	return out
}

// gateCall is one call of the FG fast-charge substitute.
type gateCall struct {
	Name  string `json:"name"`
	Value uint64 `json:"value"`
}

// gateResult is the state the gate window leaves: its return value, the
// temperature it read, the new table index and hysteresis direction, the
// executed addresses and the substituted fast-charge calls.
type gateResult struct {
	Return          int64      `json:"return"`
	DegreesC        int64      `json:"degrees_c"`
	NewIndex        int64      `json:"new_index"`
	NewHysDirection uint64     `json:"new_hys_direction"`
	Addresses       []string   `json:"addresses"`
	Calls           []gateCall `json:"calls"`
}

func (g *gate) result() gateResult {
	calls := g.calls
	if calls == nil {
		calls = []gateCall{}
	}
	return gateResult{
		Return: signed(g.get("w0").u, 32), DegreesC: signed(g.load(addrS+4, 4), 32),
		NewIndex: signed(g.load(addrD+2816, 4), 32), NewHysDirection: g.load(addrD+2580, 4),
		Addresses: hexList(g.path), Calls: calls,
	}
}

func (g *gate) opBL(_, arg string, _ []string) (uint64, bool) {
	// Explicit substitutes for the external calls; anything else is out of scope.
	switch name := g.callee(arg); name {
	case "strategy_class_fg_ops_get_temperature":
		g.put(g.get("x0").u, uint64(g.temp), 4)
	case "strategy_class_fg_set_fastcharge":
		g.calls = append(g.calls, gateCall{name, g.get("w0").u})
	case "__mca_log_info", "__mca_log_err":
	default:
		g.fail("unsubstituted call %s", name)
	}
	g.set("w0", val{})
	return 0, false
}

func (g *gate) opZero(_, _ string, a []string) (uint64, bool) {
	g.set(a[0], val{})
	return 0, false
}

func (g *gate) opMov(_, _ string, a []string) (uint64, bool) {
	g.set(a[0], g.get(a[1]))
	return 0, false
}

func (g *gate) opMovk(_, _ string, a []string) (uint64, bool) {
	sh := uint64(0)
	if len(a) > 2 {
		_, n, _ := strings.Cut(a[2], "#")
		sh = g.immediate(strings.TrimSpace(n)).u
	}
	g.set(a[0], unsigned(g.get(a[0]).u&^(0xffff<<sh)|g.get(a[1]).u<<sh))
	return 0, false
}

func (g *gate) arith(op string, a []string) (left, v val) {
	v = g.get(a[2])
	if len(a) > 3 {
		v = g.shift(v, a[3])
	}
	left = g.get(a[1])
	if op == "add" {
		g.set(a[0], unsigned(left.u+v.u))
	} else {
		g.set(a[0], unsigned(left.u-v.u))
	}
	return left, v
}

func (g *gate) opAddSub(op, _ string, a []string) (uint64, bool) {
	g.arith(op, a)
	return 0, false
}

func loadSize(op, dest string) int {
	switch {
	case op == "ldrb":
		return 1
	case op == "ldrsw" || strings.HasPrefix(dest, "w"):
		return 4
	}
	return 8
}

func (g *gate) loadOp(op string, a []string) {
	addr := g.address(a[1])
	v := g.load(addr, loadSize(op, a[0]))
	if op == "ldrsw" {
		g.set(a[0], signedVal(signed(v, 32)))
	} else {
		g.set(a[0], unsigned(v))
	}
}

func (g *gate) opLoad(op, _ string, a []string) (uint64, bool) {
	g.loadOp(op, a)
	return 0, false
}

func storeSize(op, src string) int {
	switch {
	case op == "strb":
		return 1
	case strings.HasPrefix(src, "w"):
		return 4
	}
	return 8
}

func (g *gate) storeOp(op string, a []string) {
	addr := g.address(a[1])
	g.put(addr, g.get(a[0]).u, storeSize(op, a[0]))
}

func (g *gate) opStore(op, _ string, a []string) (uint64, bool) {
	g.storeOp(op, a)
	return 0, false
}

func (g *gate) opCmp(_, _ string, a []string) (uint64, bool) {
	g.cmp = cmpState{g.get(a[0]), g.get(a[1]), widthUnlessW(a[0])}
	return 0, false
}

func (g *gate) opSmull(_, _ string, a []string) (uint64, bool) {
	g.set(a[0], signedVal(signed(g.get(a[1]).u, 32)*signed(g.get(a[2]).u, 32)))
	return 0, false
}

func (g *gate) opSmaddl(_, _ string, a []string) (uint64, bool) {
	p := signed(g.get(a[1]).u, 32) * signed(g.get(a[2]).u, 32)
	g.set(a[0], unsigned(uint64(p)+g.get(a[3]).u))
	return 0, false
}

func (g *gate) opShift(op, _ string, a []string) (uint64, bool) {
	g.set(a[0], g.shift(g.get(a[1]), op+" "+a[2]))
	return 0, false
}

func (g *gate) opB(_, arg string, _ []string) (uint64, bool) { return g.branchTarget(arg), true }

func (g *gate) opBCond(op, arg string, _ []string) (uint64, bool) {
	x, y := signed(g.cmp.x.u, g.cmp.width), signed(g.cmp.y.u, g.cmp.width)
	var ok bool
	switch op[2:] {
	case "eq":
		ok = x == y
	case "ne":
		ok = x != y
	case "lt":
		ok = x < y
	case "ge":
		ok = x >= y
	case "le":
		ok = x <= y
	default:
		g.fail("condition %s", op)
	}
	return g.branchTarget(arg), ok
}

func (g *gate) opCbz(op, _ string, a []string) (uint64, bool) {
	return g.branchTarget(a[1]), (g.get(a[0]).u == 0) == (op == "cbz")
}

func (g *gate) opTbz(op, _ string, a []string) (uint64, bool) {
	bit := g.immediate(a[1][1:]).u
	on := g.get(a[0]).u&(1<<bit) != 0
	return g.branchTarget(a[2]), on == (op == "tbnz")
}

// ---- inputs ----

func textSection(blob []byte) ([]byte, error) {
	f, err := elf.NewFile(bytes.NewReader(blob))
	if err != nil {
		return nil, err
	}
	s := f.Section(".text")
	if s == nil {
		return nil, errors.New("no .text section")
	}
	return s.Data()
}

var (
	objdumpRE  = regexp.MustCompile(`^\s*([0-9a-f]+):\s+([0-9a-f]{8})\s+(\S+)\s*(.*)`)
	functionRE = regexp.MustCompile(`^[0-9a-f]+ <(.+)>:$`)
)

// loadCode disassembles the pinned KO once with objdump and returns the
// instructions of each named function, in order, every instruction word
// checked against the .text bytes.
func loadCode(path string, functions ...string) ([]map[uint64]insn, error) {
	blob, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if sum := sha256.Sum256(blob); hex.EncodeToString(sum[:]) != Pin {
		return nil, errors.New("driver identity mismatch")
	}
	text, err := textSection(blob)
	if err != nil {
		return nil, err
	}
	out, err := exec.Command("aarch64-linux-gnu-objdump", "-dr", path).Output()
	if err != nil {
		return nil, fmt.Errorf("aarch64-linux-gnu-objdump: %w", err)
	}
	codes := make([]map[uint64]insn, len(functions))
	var code map[uint64]insn
	for _, line := range strings.Split(string(out), "\n") {
		if m := functionRE.FindStringSubmatch(line); m != nil {
			code = nil
			if i := slices.Index(functions, m[1]); i >= 0 {
				codes[i] = map[uint64]insn{}
				code = codes[i]
			}
			continue
		}
		m := objdumpRE.FindStringSubmatch(line)
		if m == nil || code == nil {
			continue
		}
		a, _ := strconv.ParseUint(m[1], 16, 64)
		word, _ := hex.DecodeString(m[2])
		if a+4 > uint64(len(text)) || !reversedEqual(text[a:a+4], word) {
			return nil, errors.New("disassembly bytes mismatch")
		}
		code[a] = insn{m[3], m[4]}
	}
	for i, c := range codes {
		if c == nil {
			return nil, fmt.Errorf("no function %s in the disassembly", functions[i])
		}
	}
	return codes, nil
}

func reversedEqual(a, b []byte) bool {
	for i := range a {
		if a[i] != b[len(b)-1-i] {
			return false
		}
	}
	return true
}

// readTable reads a captured NUL-separated temperature table of rows of
// nine values, of which the replay uses the first five, and its SHA-256.
func readTable(path string) ([]tableRow, string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	vals := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
	var table []tableRow
	for i := 0; i < len(vals); i += 9 {
		var rw tableRow
		for j := range rw {
			if i+j >= len(vals) {
				return nil, "", fmt.Errorf("table row %d has %d values", i/9, len(vals)-i)
			}
			if rw[j], err = strconv.ParseInt(strings.TrimSpace(vals[i+j]), 10, 64); err != nil {
				return nil, "", fmt.Errorf("table value %q: %w", vals[i+j], err)
			}
		}
		table = append(table, rw)
	}
	sum := sha256.Sum256(b)
	return table, hex.EncodeToString(sum[:]), nil
}

// hotIndex is the index of the 48 C row.
func hotIndex(table []tableRow) (int, error) {
	for i, t := range table {
		if t[0] == 48 {
			return i, nil
		}
	}
	return 0, errors.New("table has no 48 C row")
}
