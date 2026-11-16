package quickcharge

import (
	"errors"
	"fmt"
	"math/bits"
	"strings"

	"github.com/dzshzx/xiaomi17-thermal-research/tools/internal/pycompat"
)

// update runs the BAA updater on synthetic memory. Fixture currents are
// algorithm inputs, not approved charging settings or device values.
type update struct {
	*gate
	table            [][]string
	nextAlloc        uint64
	writes           [][3]uint64
	frees            []uint64
	allocations      int
	allocationFailAt int // 0: never
}

const payload = 0x500000

func newUpdate(code map[uint64]insn, table [][]string, index int, ffc bool, rows [][3]uint64, allocationFailAt int) *update {
	g := newGate(code, table, 480, len(table)-2, 0, true)
	g.sxtw = true
	u := &update{gate: g, table: table, nextAlloc: 0x600000, allocationFailAt: allocationFailAt}
	g.set("x0", unsigned(addrD))
	g.set("x1", unsigned(payload))
	g.set("w2", unsigned(1))
	g.set("w3", unsigned(0))
	g.set("x29", unsigned(addrS+0xd0))
	u.writes = [][3]uint64{}
	g.record = func(a uint64, n int, v uint64) { u.writes = append(u.writes, [3]uint64{a, uint64(n), v}) }
	for j, v := range []uint64{0, b2u(ffc), uint64(index), 0, 0, uint64(len(rows))} {
		g.put(payload+uint64(j*4), v, 4)
	}
	for i, r := range rows {
		for j, v := range r {
			g.put(payload+24+uint64(i*12+j*4), v, 4)
		}
	}
	g.put(0x700000+1808, 0, 8)
	return u
}

var errGuard = errors.New("driver guard rejected synthetic payload")

func (u *update) run() (err error) {
	defer recoverErr(&err)
	pc := uint64(0xad1c)
	for steps := 0; steps < 4000; steps++ {
		if pc == 0xb0dc {
			return nil
		}
		if pc == 0xb118 || pc == 0xb11c {
			return errGuard
		}
		u.path = append(u.path, pc)
		if pc, err = u.step(pc); err != nil {
			return err
		}
	}
	return errors.New("updater instruction budget exhausted")
}

type updateOp func(u *update, op string, a []string, arg string, next uint64) uint64

var updateOps = map[string]updateOp{
	"bl": (*update).call, "mrs": (*update).mrs, "adrp": (*update).zero, "mov": (*update).mov,
	"add": (*update).arith, "sub": (*update).arith, "subs": (*update).arith,
	"ldr": (*update).load, "ldrb": (*update).load, "ldrsw": (*update).load, "ldur": (*update).load,
	"str": (*update).store, "strb": (*update).store, "stur": (*update).store,
	"ldp": (*update).pair, "stp": (*update).pair, "cmp": (*update).compare,
	"cset": (*update).sel, "csel": (*update).sel, "lsr": (*update).shiftOp, "asr": (*update).shiftOp, "lsl": (*update).shiftOp,
	"umulh": (*update).umulh, "umaddl": (*update).mulAdd, "smaddl": (*update).mulAdd, "and": (*update).and,
	"cbz": (*update).cbz, "cbnz": (*update).cbz, "tbz": (*update).tbz, "tbnz": (*update).tbz,
	"b": (*update).branch, "nop": (*update).nop,
}

// step executes the updater instruction at pc and returns the next pc.
func (u *update) step(pc uint64) (uint64, error) {
	in, ok := u.code[pc]
	if !ok {
		return 0, fmt.Errorf("no instruction at %#x", pc)
	}
	next := pc + 4
	if strings.HasPrefix(in.op, "b.") {
		if u.condition(in.op[2:]) {
			return branchTarget(in.arg), nil
		}
		return next, nil
	}
	h := updateOps[in.op]
	if h == nil {
		return 0, fmt.Errorf("unsupported updater opcode %#x %s %s", pc, in.op, in.arg)
	}
	return h(u, in.op, splitArg(in.arg), in.arg, next), nil
}

func (u *update) call(_ string, _ []string, arg string, next uint64) uint64 {
	switch name := callee(arg); name {
	case "__mca_log_info", "__mca_log_err", "__mca_log_debug":
		u.set("w0", val{})
	case "memcpy":
		u.memcpy()
	case "__kmalloc_noprof":
		u.kmalloc()
	case "kfree":
		u.frees = append(u.frees, u.get("x0").u)
		u.set("x0", val{})
	default:
		panic(fmt.Errorf("unsubstituted call %s", name))
	}
	return next
}

func (u *update) memcpy() {
	dst, src, n := u.get("x0").u, u.get("x1").u, u.get("x2").u
	if n > 96 {
		panic(errors.New("copy budget"))
	}
	b := make([]uint64, n)
	for i := range b {
		b[i] = u.gate.load(src+uint64(i), 1)
	}
	for i, v := range b {
		u.put(dst+uint64(i), v, 1)
	}
	u.set("x0", unsigned(dst))
}

func (u *update) kmalloc() {
	n := u.get("x0").u
	if n < 1 || n > 96 {
		panic(errors.New("allocation fixture out of scope"))
	}
	u.allocations++
	if u.allocations == u.allocationFailAt {
		u.set("x0", val{})
		return
	}
	addr := u.nextAlloc
	u.nextAlloc += 256
	for i := range n {
		u.put(addr+i, 0, 1)
	}
	u.set("x0", unsigned(addr))
}

func (u *update) mrs(_ string, a []string, _ string, next uint64) uint64 {
	u.set(a[0], unsigned(0x700000))
	return next
}

func (u *update) zero(_ string, a []string, _ string, next uint64) uint64 {
	u.set(a[0], val{})
	return next
}

func (u *update) mov(_ string, a []string, _ string, next uint64) uint64 {
	u.set(a[0], u.get(a[1]))
	return next
}

func (u *update) arith(op string, a []string, _ string, next uint64) uint64 {
	left, v := u.gate.arith(op, a)
	if op == "subs" {
		u.cmp = cmpState{left, v, widthIfX(a[0])}
	}
	return next
}

func (u *update) load(op string, a []string, _ string, next uint64) uint64 {
	u.loadOp(op, a)
	return next
}

func (u *update) store(op string, a []string, _ string, next uint64) uint64 {
	u.storeOp(op, a)
	return next
}

func (u *update) pair(op string, a []string, _ string, next uint64) uint64 {
	n := 8
	if strings.HasPrefix(a[0], "w") {
		n = 4
	}
	addr := u.address(a[2])
	for i, k := range a[:2] {
		at := addr + uint64(i*n)
		if op == "ldp" {
			u.set(k, unsigned(u.gate.load(at, n)))
		} else {
			u.put(at, u.get(k).u, n)
		}
	}
	return next
}

func (u *update) compare(_ string, a []string, _ string, next uint64) uint64 {
	u.cmp = cmpState{u.get(a[0]), u.get(a[1]), widthUnlessW(a[0])}
	return next
}

func (u *update) sel(op string, a []string, _ string, next uint64) uint64 {
	switch {
	case op == "cset":
		u.set(a[0], unsigned(b2u(u.condition(a[1]))))
	case u.condition(a[3]):
		u.set(a[0], u.get(a[1]))
	default:
		u.set(a[0], u.get(a[2]))
	}
	return next
}

func (u *update) shiftOp(op string, a []string, _ string, next uint64) uint64 {
	u.set(a[0], u.shift(u.get(a[1]), op+" "+a[2]))
	return next
}

func (u *update) umulh(_ string, a []string, _ string, next uint64) uint64 {
	hi, _ := bits.Mul64(u.get(a[1]).u, u.get(a[2]).u)
	u.set(a[0], unsigned(hi))
	return next
}

func (u *update) mulAdd(op string, a []string, _ string, next uint64) uint64 {
	x, y := u.get(a[1]).u&0xffffffff, u.get(a[2]).u&0xffffffff
	p := x * y
	if op == "smaddl" {
		p = uint64(signed(x, 32) * signed(y, 32))
	}
	u.set(a[0], unsigned(p+u.get(a[3]).u))
	return next
}

func (u *update) and(_ string, a []string, _ string, next uint64) uint64 {
	u.set(a[0], unsigned(u.get(a[1]).u&u.get(a[2]).u))
	return next
}

func (u *update) cbz(op string, a []string, _ string, next uint64) uint64 {
	if (u.get(a[0]).u == 0) == (op == "cbz") {
		return branchTarget(a[1])
	}
	return next
}

func (u *update) tbz(op string, a []string, _ string, next uint64) uint64 {
	on := u.get(a[0]).u&(1<<immediate(a[1][1:]).u) != 0
	if on == (op == "tbnz") {
		return branchTarget(a[2])
	}
	return next
}

func (u *update) branch(_ string, _ []string, arg string, _ uint64) uint64 { return branchTarget(arg) }

func (u *update) nop(_ string, _ []string, _ string, next uint64) uint64 { return next }

func (u *update) condition(c string) bool {
	x, y, n := u.cmp.x, u.cmp.y, u.cmp.width
	a, b := signed(x.u, n), signed(y.u, n)
	switch c {
	case "eq":
		return x == y
	case "ne":
		return x != y
	case "lt":
		return a < b
	case "ge":
		return a >= b
	case "le":
		return a <= b
	case "gt":
		return a > b
	case "cc":
		return x.less(y)
	case "cs":
		return !x.less(y)
	}
	panic(fmt.Errorf("condition %s", c))
}

// gateFrom runs the gate on a copy of the updater's memory.
func gateFrom(up *update, code map[uint64]insn, temp int64, previous int, hys int64, running bool) (*pycompat.Obj, error) {
	g := newGate(code, up.table, temp, previous, hys, running)
	// All copied memory is synthetic; preserve updater's new voltage tables.
	g.mem = make(map[uint64]byte, len(up.mem))
	for k, v := range up.mem {
		g.mem[k] = v
	}
	g.put(addrD+2816, uint64(previous), 4)
	g.put(addrD+2580, uint64(hys), 4)
	g.set("x20", signedVal(int64(previous)))
	g.set("x23", unsigned(addrT))
	g.set("w22", unsigned(b2u(!running)))
	return g.run()
}
