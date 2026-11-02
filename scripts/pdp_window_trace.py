#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Bounded offline replay of selected PDP Thumb routines with synthetic RAM.

objdump decodes a hash-pinned image. The subset interpreter stops on unsupported
instructions or calls. MMIO is synthetic; work scheduling, PLM submission, log
output and mapper refresh are captured stubs. This tests the selected routines,
not the hardware controller or the whole firmware.
"""
import argparse
import hashlib
import json
import re
import struct
import subprocess
import tempfile
from pathlib import Path

IMAGE_SHA = '44dc25da055c6f2bec7a34463a48f748fcdcc8292a2f5d99cd9a2f0d5b626360'
BASE = 0x20000000
WINDOW = 0x2001e2e4
FSTATE = 0x2001d5d8
WSTATE = 0x2001d598
LIMIT_WORD = 0x181c0b90
END = 0xfefefefe
MASK = 0xffffffff
RANGES = {
    'llm-status': (0x20002b3c, 0x20002b80),
    'llm-worker': (0x20003008, 0x20003078),
    'window-fsm': (0x200031a4, 0x200032c0),
    'domain-count': (0x20008130, 0x20008140),
    'mapper-cap2phy': (0x20008440, 0x20008490),
    'mapper-phy2cap': (0x200084d4, 0x2000851c),
    'mapper-slide': (0x20008560, 0x200085c4),
    'mapper-bounds': (0x200085c4, 0x20008630),
    'mapper-init': (0x20008630, 0x2000869c),
}


CONDITIONS = ('eq','ne','cs','cc','hi','ls','gt','le','ge','lt')
# Mnemonics whose IT-body form carries a condition suffix (e.g. moveq, ldrne).
PREDICATED = ('mov','mvn','add','sub','mla','ldr','ldrb','str','strb','and','orr','bic','lsl','lsr')
# Mnemonic -> Replay.op_<handler>; anything absent is unsupported and stops the replay.
OPS = {
    'b': 'branch', 'cbz': 'compare_branch', 'cbnz': 'compare_branch', 'bl': 'call', 'bx': 'branch_register',
    **dict.fromkeys(('push', 'stmdb', 'pop', 'ldmia'), 'stack'),
    **dict.fromkeys(('ldr','ldrb','str','strb','ldrd','strd'), 'memory'),
    'mrs': 'mrs', 'msr': 'msr',
    'cmp': 'compare', 'cmn': 'compare',
    **dict.fromkeys(('mov','movs','movw','uxth','uxtb'), 'move'),
    **dict.fromkeys(('add','adds','sub','subs','mul','muls','udiv','and','ands','adc','rsb','rsbs','lsl','lsls','lsr','lsrs'), 'alu'),
    **dict.fromkeys(('rbit', 'clz', 'negs', 'mvn', 'mvns'), 'unary'),
    'mla': 'mla', 'ubfx': 'ubfx',
}


def parse_disassembly(text):
    out = {}
    for line in text.splitlines():
        m = re.match(r'^\s*([0-9a-f]+):\s+((?:[0-9a-f]{4}(?:\s+|$)){1,2})\s*(\S+)\s*(.*)$', line)
        if m:
            out[int(m[1], 16)] = (len(m[2].split()) * 2, m[3], m[4].split('@')[0].strip())
    return out


class Replay:
    def __init__(self, image, ins, count=29, width=24, offset=0, valid=True, raw=0, state=0):
        self.image, self.ins = image, ins
        self.mem, self.calls, self.visited = {}, [], []
        self.r = {f'r{i}': 0 for i in range(16)}
        self.z = self.n = self.c = self.v = False
        self.put(0x2001db2c, 0x2000d544)
        self.put(0x2001dc3c, 0)
        self.put(0x2001e1d8 + 5, count, 1)
        self.put(WINDOW, 0)
        self.put(WINDOW + 4, offset, 1)
        self.put(WINDOW + 5, count, 1)
        self.put(WINDOW + 6, width, 1)
        self.put(FSTATE, 1)
        self.put(FSTATE + 4, state, 1)
        self.put(FSTATE + 8, 0)
        self.put(WSTATE, 1)
        self.put(WSTATE + 4, 0)
        self.put(WSTATE + 8, 0, 8)
        self.status(raw, valid)

    def status(self, raw, valid=True):
        self.put(LIMIT_WORD, (int(valid) << 16) | raw)

    @staticmethod
    def reg(x):
        return {'sp': 'r13', 'lr': 'r14', 'pc': 'r15', 'sl': 'r10', 'fp': 'r11', 'ip': 'r12'}.get(x, x)

    def val(self, x):
        x = x.strip()
        if x.startswith('#') or x.startswith('0x'):
            return int(x.lstrip('#'), 0) & MASK
        return self.r[self.reg(x)]

    def set(self, name, val):
        self.r[self.reg(name)] = val & MASK

    def get(self, addr, n=4):
        result = 0
        for i in range(n):
            p = addr + i
            if p in self.mem:
                value = self.mem[p]
            elif BASE <= p < BASE + 0x10d7c:
                value = self.image[p - BASE + 0x1000]
            else:
                raise AssertionError(f'uninitialized synthetic memory {p:#x}')
            result |= value << (8*i)
        return result

    def put(self, addr, value, n=4):
        for i in range(n):
            self.mem[addr+i] = (value >> (8*i)) & 255

    def cond(self, suffix):
        return {'eq': self.z, 'ne': not self.z, 'cs': self.c, 'cc': not self.c,
                'hi': self.c and not self.z, 'ls': not self.c or self.z,
                'gt': not self.z and self.n == self.v, 'le': self.z or self.n != self.v,
                'ge': self.n == self.v, 'lt': self.n != self.v}[suffix]

    def compare(self, a, b):
        value = (a-b) & MASK
        self.z, self.n, self.c = value == 0, bool(value >> 31), a >= b
        self.v = bool(((a ^ b) & (a ^ value)) >> 31)

    def addr(self, expr, pc):
        parts = [x.strip() for x in expr.strip('[]').split(',')]
        base = ((pc+4) & ~3) if parts[0] == 'pc' else self.val(parts[0])
        offset = self.val(parts[1]) if len(parts) > 1 else 0
        if len(parts) > 2:
            shift, amount = parts[2].split()
            assert shift == 'lsl'
            offset <<= self.val(amount)
        return (base + offset) & MASK

    def stub(self, target):
        if target == 0x200078f8:
            self.calls.append({'kind': 'plm', 'source': self.r['r0'], 'id': self.r['r1'], 'index': self.r['r2']})
            self.r['r0'] = 0
        elif target == 0x20009654:
            self.calls.append({'kind': 'schedule', 'delay_word': self.r['r2']})
            self.r['r0'] = 0
        elif target == 0x20008490:
            self.calls.append({'kind': 'mapper_refresh', 'offset': self.get(WINDOW+4, 1)})
            self.r['r0'] = 0
        elif target == 0x20001770:
            self.r['r0'] = self.r['r1'] = 0
        elif target == 0x2000b2ac:
            self.calls.append({'kind': 'log', 'format_address': hex(self.r['r0'])})
            self.r['r0'] = 0
        else:
            return False
        return True

    def run(self, entry, arg=0x2001d5e8):
        self.r.update(r0=arg, r13=0x20030000, r14=END)
        pc = entry
        for _ in range(2000):
            if pc == END:
                return self.r['r0']
            self.visited.append(pc)
            pc = self.step(pc)
        raise AssertionError('instruction budget exceeded')

    def step(self, pc):
        """Execute the instruction at pc and return the next pc."""
        size, m, operands = self.ins[pc]
        nxt = pc+size
        m = m.removesuffix('.w').removesuffix('.n')
        if m.startswith('it') or m in ('dmb', 'dsb', 'isb', 'nop'):
            return nxt
        # objdump spells predicates for every Thumb IT-body instruction.
        if m[-2:] in CONDITIONS and m[:-2] in PREDICATED:
            if not self.cond(m[-2:]):
                return nxt
            m = m[:-2]
        if m.startswith('b') and m[1:] in CONDITIONS:
            return int(operands, 0) if self.cond(m[1:]) else nxt
        handler = getattr(self, 'op_' + OPS.get(m, 'unsupported'))
        return handler(m, operands, pc, nxt)

    def op_branch(self, m, operands, pc, nxt):
        return int(operands, 0)

    def op_compare_branch(self, m, operands, pc, nxt):
        reg, dest = operands.split(',')
        return int(dest, 0) if (self.val(reg) == 0) == (m == 'cbz') else nxt

    def op_call(self, m, operands, pc, nxt):
        target = int(operands, 0)
        self.set('lr', nxt)
        if self.stub(target):
            return nxt
        assert target in self.ins, hex(target)
        return target

    def op_branch_register(self, m, operands, pc, nxt):
        return self.val(operands)

    def op_stack(self, m, operands, pc, nxt):
        regs = re.search(r'\{(.*)\}', operands)[1].split(', ')
        regs = [self.reg(x) for x in regs]
        push = m in ('push', 'stmdb')
        sp = self.r['r13'] - 4*len(regs) if push else self.r['r13']
        for i, reg in enumerate(regs):
            if push:
                self.put(sp+4*i, self.r[reg])
                continue
            value = self.get(sp+4*i)
            if reg == 'r15': nxt = value
            else: self.r[reg] = value
        self.r['r13'] = sp if push else sp+4*len(regs)
        return nxt

    def op_memory(self, m, operands, pc, nxt):
        regs, expr = operands.split('[', 1)
        regs = [x.strip() for x in regs.rstrip(', ').split(',')]
        match = re.fullmatch(r'([^\]]+)\](!)?(?:,\s*(.+))?', expr)
        assert match, expr
        addr = self.addr('['+match[1]+']', pc)
        base_reg = match[1].split(',')[0].strip()
        updated = addr if match[2] else None
        if match[3]: updated = self.val(base_reg)+self.val(match[3])
        n = 1 if m.endswith('b') else 4
        for i, reg in enumerate(regs):
            if m.startswith('ldr'): self.set(reg, self.get(addr+4*i, n))
            else: self.put(addr+4*i, self.val(reg), n)
        if updated is not None: self.set(base_reg, updated)
        return nxt

    def op_mrs(self, m, operands, pc, nxt):
        reg, special = operands.split(', ')
        assert special == 'BASEPRI'
        self.set(reg, getattr(self, 'basepri', 0))
        return nxt

    def op_msr(self, m, operands, pc, nxt):
        special, reg = operands.split(', ')
        assert special in ('BASEPRI', 'BASEPRI_MAX')
        self.basepri = self.val(reg)
        return nxt

    @staticmethod
    def parts(operands):
        return [x.strip() for x in operands.split(',')]

    def set_nz(self, value):
        self.z, self.n = (value & MASK)==0, bool((value & MASK)>>31)

    def op_compare(self, m, operands, pc, nxt):
        parts = self.parts(operands)
        b = self.val(parts[1]); self.compare(self.val(parts[0]), b if m == 'cmp' else (-b & MASK))
        return nxt

    def op_move(self, m, operands, pc, nxt):
        parts = self.parts(operands)
        value = self.val(parts[1])
        if m == 'uxth': value &= 65535
        if m == 'uxtb': value &= 255
        self.set(parts[0], value)
        if m == 'movs': self.z, self.n = value == 0, bool(value >> 31)
        return nxt

    def alu_operands(self, parts):
        if len(parts) == 2: a, b = self.val(parts[0]), self.val(parts[1])
        else: a, b = self.val(parts[1]), self.val(parts[2])
        if len(parts) == 4:
            shift, amt = parts[3].split()
            assert shift in ('lsr', 'lsl')
            b = b >> self.val(amt) if shift == 'lsr' else (b << self.val(amt)) & MASK
        return a, b

    def alu_rsb(self, m, a, b):
        if m == 'rsbs': self.compare(b,a)
        return b-a

    def alu_lsl(self, m, a, b):
        if m == 'lsls' and b: self.c = bool(a & (1 << (32-b))) if b <= 32 else False
        return (a << b) if b < 32 else 0

    def alu_lsr(self, m, a, b):
        if m == 'lsrs' and b: self.c = bool(a & (1 << (b-1))) if b <= 32 else False
        return a >> b if b < 32 else 0

    def alu_sub(self, m, a, b):
        if m == 'subs': self.compare(a,b)
        return a-b

    def alu_add(self, m, a, b):
        value = a+b
        if m == 'adds':
            self.c = value > MASK
            self.v = bool((~(a ^ b) & (a ^ (value & MASK))) & 0x80000000)
        return value

    def alu_adc(self, m, a, b):
        return a+b+int(self.c)

    def alu_mul(self, m, a, b):
        return a*b

    def alu_udi(self, m, a, b):
        return a//b

    def alu_and(self, m, a, b):
        return a & b

    def op_alu(self, m, operands, pc, nxt):
        parts = self.parts(operands)
        a, b = self.alu_operands(parts)
        # The first three letters select the family: add/adds, sub/subs, rsb/rsbs, lsl/lsls,
        # lsr/lsrs, mul/muls, adc, udiv ('udi') and and/ands.
        value = getattr(self, 'alu_' + m[:3])(m, a, b)
        self.set(parts[0], value)
        if m.endswith('s') and m != 'subs': self.set_nz(value)
        return nxt

    def op_unary(self, m, operands, pc, nxt):
        parts = self.parts(operands)
        a = self.val(parts[1])
        if m == 'rbit': value = int(f'{a:032b}'[::-1], 2)
        elif m == 'clz': value = 32-a.bit_length()
        elif m == 'negs': value = -a; self.compare(0,a)
        else: value = ~a
        self.set(parts[0], value)
        if m == 'mvns': self.set_nz(value)
        return nxt

    def op_mla(self, m, operands, pc, nxt):
        parts = self.parts(operands)
        self.set(parts[0], self.val(parts[1])*self.val(parts[2])+self.val(parts[3]))
        return nxt

    def op_ubfx(self, m, operands, pc, nxt):
        parts = self.parts(operands)
        self.set(parts[0], (self.val(parts[1]) >> self.val(parts[2])) & ((1 << self.val(parts[3]))-1))
        return nxt

    def op_unsupported(self, m, operands, pc, nxt):
        raise AssertionError(f'unsupported {pc:#x}: {m} {operands}')


def main():
    p = argparse.ArgumentParser()
    p.add_argument('firmware', type=Path)
    p.add_argument('output', type=Path)
    a = p.parse_args()
    image = a.firmware.read_bytes()
    if hashlib.sha256(image).hexdigest() != IMAGE_SHA:
        raise SystemExit('Image identity mismatch: use the inspected PDP image')
    a.output.mkdir(parents=True, exist_ok=True)
    ins = {}
    with tempfile.TemporaryDirectory(prefix='pdp-window-') as tmp:
        f = Path(tmp)/'code0.bin'; f.write_bytes(image[0x1000:0x11d7c])
        for name,(start,end) in RANGES.items():
            text = subprocess.run(['objdump','-D','-z','-b','binary','-m','arm','-M','force-thumb',
                '--adjust-vma=0x20000000',f'--start-address={start}',f'--stop-address={end}',str(f)],
                check=True,text=True,capture_output=True).stdout
            ins.update(parse_disassembly(text))
            (a.output/(name+'.asm.txt')).write_text(text.replace(str(f), 'pdp-code0.bin'))
    rows=[]
    def check(name, vm, entry, expected, arg=0x2001d5e8):
        vm.run(entry,arg)
        got={'state':vm.get(FSTATE+4,1),'offset':vm.get(WINDOW+4,1),
             'width':vm.get(WINDOW+6,1),'plm':[(c['source'],c['index']) for c in vm.calls if c['kind']=='plm']}
        assert all(got[k]==v for k,v in expected.items()), (name, got, expected)
        rows.append({'case':name,'observed':got,'executed_addresses':[hex(x) for x in vm.visited]})
        print('PASS',name,got)
    check('init clamps physical width to 24',Replay(image,ins,width=0),0x20008630,{'width':24,'offset':0})
    check('init smaller domain width',Replay(image,ins,count=20,width=0),0x20008630,{'width':20})
    check('source6 q=20 stays in state0',Replay(image,ins,raw=79),0x200031a4,{'state':0,'plm':[]})
    check('source6 q=21 requests window shift',Replay(image,ins,raw=83),0x200031a4,{'state':1,'plm':[(6,24)]})
    check('source6 invalid holds state0',Replay(image,ins,valid=False,raw=83),0x200031a4,{'state':0,'plm':[]})
    check('source6 pending keeps request',Replay(image,ins,state=1),0x200031a4,{'state':1,'plm':[]})
    check('mapper slides near lower-frequency edge',Replay(image,ins),0x20008560,{'offset':5},arg=24)
    check('source6 shifted window moves to state2',Replay(image,ins,state=1,offset=5),0x200031a4,{'state':2,'plm':[(6,5)]})
    check('source6 q=4 holds state2',Replay(image,ins,state=2,offset=5,raw=16),0x200031a4,{'state':2,'plm':[]})
    check('source6 q=3 releases request',Replay(image,ins,state=2,offset=5,raw=12),0x200031a4,{'state':0,'plm':[(6,0)]})
    check('source20 adds virtual window offset',Replay(image,ins,offset=5,raw=16),0x20003008,{'plm':[(20,9)]})
    vm=Replay(image,ins,offset=5,raw=0);vm.put(WSTATE+4,9)
    check('source20 valid zero releases',vm,0x20003008,{'plm':[(20,0)]})
    vm=Replay(image,ins,offset=5,valid=False);vm.put(WSTATE+4,9)
    check('source20 invalid retains last request',vm,0x20003008,{'plm':[]})
    assert vm.get(WSTATE+4)==9
    vm=Replay(image,ins);vm.put(WSTATE,0);vm.put(WSTATE+4,9)
    check('source20 explicit disable releases',vm,0x20003008,{'plm':[(20,0)]})
    vm=Replay(image,ins,offset=5,raw=16);vm.put(WSTATE+4,9)
    check('source20 unchanged index skips duplicate',vm,0x20003008,{'plm':[]})
    check('source20 saturates raw status to last slot',Replay(image,ins,offset=5,raw=65535),0x20003008,{'plm':[(20,28)]})
    check('source6 invalid holds state2',Replay(image,ins,state=2,offset=5,valid=False),0x200031a4,{'state':2,'plm':[]})
    check('mapper recenters toward upper-frequency edge',Replay(image,ins,offset=5),0x20008560,{'offset':0},arg=0)
    vm=Replay(image,ins,raw=83)
    check('sequence phase1 request',vm,0x200031a4,{'state':1,'plm':[(6,24)]})
    vm.calls.clear();vm.run(0x20008560,24);vm.calls.clear()
    check('sequence phase2 shifted window',vm,0x200031a4,{'state':2,'offset':5,'plm':[(6,5)]})
    vm.calls.clear();vm.status(12)
    check('sequence phase3 release',vm,0x200031a4,{'state':0,'offset':5,'plm':[(6,0)]})
    report={'image_sha256':IMAGE_SHA,'scope':'Decoded instruction replay with synthetic RAM and captured external calls',
            'synthetic_domain_count':29,'passed':len(rows),'rows':rows}
    (a.output/'replay.json').write_text(json.dumps(report,indent=2)+'\n')
    print('PASS_COUNT',len(rows))

if __name__=='__main__':
    main()
