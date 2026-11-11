#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""Bounded offline replay of captured AArch64 quick-charge temperature gate instructions.
Executes .text+0x83a4..0x86a8 using synthetic driver/table memory, captured DT strings,
and explicit substitutes for temperature, logging and FG fast-charge calls.
No device nodes are read or written; not a live hardware test or full charging model.
"""
import argparse
import hashlib
import json
import pathlib
import re
import struct
import subprocess
from typing import ClassVar

PIN='5a6ecc2235540296c1adf1f2356e075f4797ca2f960d1ca1714a703e12911a18'
MASK=(1<<64)-1
def signed(v,n=64):
    v &= (1<<n)-1
    return v-(1<<n) if v&(1<<(n-1)) else v
def section(data,name):
    off=struct.unpack_from('<Q',data,40)[0];es,n,si=struct.unpack_from('<HHH',data,58)
    ss=[struct.unpack_from('<IIQQQQIIQQ',data,off+i*es) for i in range(n)]
    s=ss[si]; names=data[s[4]:s[4]+s[5]]
    s=next(s for s in ss if names[s[0]:].split(b'\0',1)[0].decode()==name)
    return data[s[4]:s[4]+s[5]]
def operands(s): return re.split(r',\s*(?![^\[]*\])',s)
def branch_target(s): return int(s.split()[0],16)
class Gate:
    D=0x100000; T=0x200000; S=0x300000
    def __init__(self,code,table,temp,previous,hys,already_running):
        self.code=code;self.temp=temp;self.r={};self.mem={};self.path=[];self.calls=[];self.cmp=(0,0,64)
        self.set('sp',self.S);self.set('x19',self.D);self.set('x20',previous);self.set('x23',self.T);self.set('w22',int(not already_running))
        self.put(self.D+2328,len(table),4);self.put(self.D+2336,self.T,8)
        self.put(self.D+2816,previous,4);self.put(self.D+2580,hys,4)
        self.put(self.D+2716,int(table[previous][4]),4);self.put(self.D+2568,0,4)
        for i,row in enumerate(table):
            for j in range(5): self.put(self.T+i*72+j*4,int(row[j]),4)
            # Minimal usable normal volt table, no FFC; the volt contents aren't read here.
            self.put(self.T+i*72+24,0x400000 if int(row[4]) else 0,4)
    def get(self,k):
        if k.startswith('#'): return int(k[1:],0)
        if k in ('xzr','wzr'):return 0
        if k.startswith('w'):return self.r.get('x'+k[1:],0)&0xffffffff
        return self.r.get(k,0)
    def set(self,k,v):
        if k in ('xzr','wzr'):return
        self.r['x'+k[1:] if k.startswith('w') else k]=v&((1<<32)-1 if k.startswith('w') else MASK)
    def put(self,a,v,n):
        for i,b in enumerate((v&((1<<(n*8))-1)).to_bytes(n,'little')): self.mem[a+i]=b
    def load(self,a,n): return int.from_bytes(bytes(self.mem.get(a+i,0) for i in range(n)),'little')
    def address(self,s):
        m=re.fullmatch(r'\[([^]]+)\](!?)',s);assert m,s
        parts=operands(m[1]);base=parts[0];v=self.get(base)
        if len(parts)>1:
            delta=self.get(parts[1])
            if len(parts)>2: delta=self.shift(delta,parts[2])
            v+=delta
        if m[2]:self.set(base,v)
        return v
    def shift(self,v,s):
        typ,n=s.split();n=int(n.lstrip('#'),0)
        if typ=='lsl': return (v<<n)&MASK
        if typ=='lsr': return (v&MASK)>>n
        if typ=='asr': return signed(v)>>n
        raise RuntimeError(s)
    # Opcode -> handler. Each handler gets (op, arg, operands) and returns the branch
    # target, or None to fall through to pc+4. All conditional branches share one handler.
    OPS:ClassVar[dict[str,str]]={'bl':'_op_bl','adrp':'_op_adrp','mov':'_op_mov','movk':'_op_movk','add':'_op_add_sub','sub':'_op_add_sub',
         'ldr':'_op_load','ldrb':'_op_load','ldrsw':'_op_load','str':'_op_store','strb':'_op_store','cmp':'_op_cmp',
         'smull':'_op_smull','smaddl':'_op_smaddl','lsr':'_op_shift','asr':'_op_shift','lsl':'_op_shift',
         'b':'_op_b','b.':'_op_b_cond','cbz':'_op_cbz','cbnz':'_op_cbz','tbz':'_op_tbz','tbnz':'_op_tbz'}
    def run(self):
        pc=0x83a4
        for _ in range(600):
            if pc==0x84c0: return self._result()
            self.path.append(pc);op,arg=self.code[pc];a=operands(arg.split('//')[0].strip())
            handler=self.OPS.get('b.' if op.startswith('b.') else op)
            if handler is None: raise RuntimeError(('unsupported',hex(pc),op,arg))
            target=getattr(self,handler)(op,arg,a)
            pc=pc+4 if target is None else target
        raise RuntimeError('budget exceeded')
    def _result(self):
        return {'return':signed(self.get('w0'),32),'degrees_c':signed(self.load(self.S+4,4),32),'new_index':signed(self.load(self.D+2816,4),32),'new_hys_direction':self.load(self.D+2580,4),'addresses':[hex(x) for x in self.path],'calls':self.calls}
    def _op_bl(self,op,arg,a):
        # Explicit substitutes for the external calls; anything else is out of scope.
        name=re.search(r'<([^>]+)>',arg)[1]
        if name=='strategy_class_fg_ops_get_temperature':self.put(self.get('x0'),self.temp,4)
        elif name=='strategy_class_fg_set_fastcharge':self.calls.append({'name':name,'value':self.get('w0')})
        elif name not in ('__mca_log_info','__mca_log_err'):raise RuntimeError(('unsubstituted call',name))
        self.set('w0',0)
    def _op_adrp(self,op,arg,a):self.set(a[0],0)
    def _op_mov(self,op,arg,a):self.set(a[0],self.get(a[1]))
    def _op_movk(self,op,arg,a):
        sh=int(a[2].split('#')[1]) if len(a)>2 else 0;self.set(a[0],(self.get(a[0])&~(0xffff<<sh))|(self.get(a[1])<<sh))
    def _op_add_sub(self,op,arg,a):
        v=self.get(a[2]);v=self.shift(v,a[3]) if len(a)>3 else v
        self.set(a[0],self.get(a[1])+v if op=='add' else self.get(a[1])-v)
    def _op_load(self,op,arg,a):
        dest=a[0];addr=self.address(a[1]);size=1 if op=='ldrb' else 4 if op=='ldrsw' or dest.startswith('w') else 8
        v=self.load(addr,size);self.set(dest,signed(v,32) if op=='ldrsw' else v)
    def _op_store(self,op,arg,a):
        size=1 if op=='strb' else 4 if a[0].startswith('w') else 8;self.put(self.address(a[1]),self.get(a[0]),size)
    def _op_cmp(self,op,arg,a):self.cmp=(self.get(a[0]),self.get(a[1]),32 if a[0].startswith('w') else 64)
    def _op_smull(self,op,arg,a):self.set(a[0],signed(self.get(a[1]),32)*signed(self.get(a[2]),32))
    def _op_smaddl(self,op,arg,a):self.set(a[0],signed(self.get(a[1]),32)*signed(self.get(a[2]),32)+self.get(a[3]))
    def _op_shift(self,op,arg,a):self.set(a[0],self.shift(self.get(a[1]),op+' '+a[2]))
    def _op_b(self,op,arg,a):return branch_target(arg)
    def _op_b_cond(self,op,arg,a):
        x,y,w=self.cmp;x=signed(x,w);y=signed(y,w);c=op[2:]
        ok={'eq':x==y,'ne':x!=y,'lt':x<y,'ge':x>=y,'le':x<=y}[c]
        return branch_target(arg) if ok else None
    def _op_cbz(self,op,arg,a):
        return branch_target(a[1]) if (self.get(a[0])==0)==(op=='cbz') else None
    def _op_tbz(self,op,arg,a):
        bit=int(a[1][1:],0);on=bool(self.get(a[0])&(1<<bit))
        return branch_target(a[2]) if on==(op=='tbnz') else None
def main():
    p=argparse.ArgumentParser();p.add_argument('driver');p.add_argument('table');p.add_argument('output');a=p.parse_args()
    binary=pathlib.Path(a.driver).read_bytes();assert hashlib.sha256(binary).hexdigest()==PIN
    asm=subprocess.check_output(['aarch64-linux-gnu-objdump','-dr','--disassemble=mca_quick_charge_can_tbat_do_charge',a.driver],text=True)
    text=section(binary,'.text');code={}
    for line in asm.splitlines():
        m=re.match(r'\s*([0-9a-f]+):\s+([0-9a-f]{8})\s+(\S+)\s*(.*)',line)
        if m:
            addr=int(m[1],16);assert text[addr:addr+4]==bytes.fromhex(m[2])[::-1]
            code[addr]=(m[3],m[4])
    vals=pathlib.Path(a.table).read_bytes().decode().rstrip('\0').split('\0');table=[vals[i:i+9] for i in range(0,len(vals),9)]
    hot=next(i for i,t in enumerate(table) if int(t[0])==48);cold=hot-1
    cases=[]
    for temp,prev,hys,run,expected in [(479,cold,0,True,0),(480,cold,0,True,-1),(481,cold,0,True,-1),(484,hot,1,False,-1),(479,hot,1,False,-1),(463,hot,1,False,-1),(460,hot,1,False,-1),(459,hot,1,False,0),(450,hot,1,False,0),(470,hot,0,False,0)]:
        r=Gate(code,table,temp,prev,hys,run).run();r.update({'temp_deci_c':temp,'previous_index':prev,'hys_direction':hys,'already_running':run,'expected_return':expected,'passed':r['return']==expected});assert r['passed'],r;cases.append(r)
    out={'driver_sha256':PIN,'table_sha256':hashlib.sha256(pathlib.Path(a.table).read_bytes()).hexdigest(),'scope':'Actual captured AArch64 instruction flow, synthetic driver/table memory, explicit external call substitutes; starts after prologue and ends before epilogue; not live state, not full monitor or hardware safety test.','start':'0x83a4','end_before':'0x84c0','case_count':len(cases),'cases':cases}
    pathlib.Path(a.output).write_text(json.dumps(out,ensure_ascii=False,indent=2)+'\n')
    print('GATE_INSTRUCTION_REPLAY:',len(cases),'PASS; 480 rejects; hot-hysteresis 460 rejects, 459 accepts.')
if __name__=='__main__':main()
