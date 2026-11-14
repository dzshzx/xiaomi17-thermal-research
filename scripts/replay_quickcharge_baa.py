#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""Offline bounded execution of the real MCA BAA updater and temperature gate.
Uses synthetic memory and explicit allocation/log/copy/free substitutes. Never opens
or writes smart_charge_cdev, sysfs, a live driver, or a partition. Fixture currents
are algorithm inputs, not approved charging settings or device deployment values.
"""
import argparse
import hashlib
import json
import pathlib
import re
import subprocess

from replay_quickcharge_gate import PIN, Gate, operands, section, signed

SMART_PIN='e3d1084fac9bb906b9463bf5769cde4b0aa23d8256232c48a2584eb734705f64'

# Updater opcode -> Update.update_<handler>; b.<cond> is decoded separately, anything else is unsupported.
UPDATE_OPS={'bl':'call','mrs':'mrs','adrp':'adrp','mov':'mov',
            **dict.fromkeys(('add','sub','subs'),'arith'),**dict.fromkeys(('ldr','ldrb','ldrsw','ldur'),'load'),
            **dict.fromkeys(('str','strb','stur'),'store'),**dict.fromkeys(('ldp','stp'),'pair'),'cmp':'cmp',
            **dict.fromkeys(('cset','csel'),'select'),**dict.fromkeys(('lsr','asr','lsl'),'shift'),'umulh':'umulh',
            **dict.fromkeys(('umaddl','smaddl'),'multiply_add'),'and':'and',
            **dict.fromkeys(('cbz','cbnz'),'compare_branch'),**dict.fromkeys(('tbz','tbnz'),'test_branch'),
            'b':'branch','nop':'nop'}

def load_code(path, function):
    blob=pathlib.Path(path).read_bytes()
    if hashlib.sha256(blob).hexdigest()!=PIN: raise ValueError('driver identity mismatch')
    text=section(blob,'.text')
    out=subprocess.check_output(['aarch64-linux-gnu-objdump','-dr','--disassemble='+function,str(path)],text=True)
    code={}
    for l in out.splitlines():
        m=re.match(r'\s*([0-9a-f]+):\s+([0-9a-f]{8})\s+(\S+)\s*(.*)',l)
        if m:
            a=int(m[1],16)
            if text[a:a+4]!=bytes.fromhex(m[2])[::-1]:raise ValueError('disassembly bytes mismatch')
            code[a]=(m[3],m[4])
    return code

class Update(Gate):
    def __init__(self,code,table,index,ffc,rows,allocation_fail_at=None):
        super().__init__(code,table,480,len(table)-2,0,True)
        self.set('x0',self.D); self.set('x1',0x500000)
        self.set('w2',1); self.set('w3',0); self.set('x29',self.S+0xd0)
        self.next_alloc=0x600000;self.writes=[];self.frees=[]
        self.allocations=0;self.allocation_fail_at=allocation_fail_at;self.table=table
        self.payload=0x500000
        for j,v in enumerate([0,int(ffc),index,0,0,len(rows)]):self.put(self.payload+j*4,v,4)
        for i,row in enumerate(rows):
            for j,v in enumerate(row):self.put(self.payload+24+i*12+j*4,v,4)
        self.put(0x700000+1808,0,8)
    def put(self,a,v,n):
        super().put(a,v,n)
        if hasattr(self,'writes'):self.writes.append((a,n,v))
    def run(self):
        pc=0xad1c;steps=0
        while steps<4000:
            if pc==0xb0dc: return {'return':0,'steps':steps,'writes':self.writes,'frees':self.frees}
            if pc in (0xb118,0xb11c):raise ValueError('driver guard rejected synthetic payload')
            self.path.append(pc);steps+=1
            pc=self.update_step(pc)
        raise ValueError('updater instruction budget exhausted')
    def update_step(self,pc):
        """Execute the updater instruction at pc and return the next pc."""
        op,arg=self.code[pc];a=operands(arg.split('//')[0].strip());nxt=pc+4
        if op.startswith('b.'):
            return int(arg.split()[0],16) if self.condition(op[2:]) else nxt
        handler=UPDATE_OPS.get(op)
        if handler is None:raise ValueError(('unsupported updater opcode',hex(pc),op,arg))
        return getattr(self,'update_'+handler)(op,a,arg,nxt)
    def update_call(self,op,a,arg,nxt):
        name=re.search(r'<([^>]+)>',arg)[1]
        if name in ('__mca_log_info','__mca_log_err','__mca_log_debug'):self.set('w0',0)
        elif name=='memcpy':self.substitute_memcpy()
        elif name=='__kmalloc_noprof':self.substitute_kmalloc()
        elif name=='kfree':self.frees.append(self.get('x0'));self.set('x0',0)
        else:raise ValueError('unsubstituted call '+name)
        return nxt
    def substitute_memcpy(self):
        dst,src,n=(self.get(x) for x in ('x0','x1','x2'))
        if n>96:raise ValueError('copy budget')
        b=[self.load(src+i,1) for i in range(n)]
        for i,v in enumerate(b):self.put(dst+i,v,1)
        self.set('x0',dst)
    def substitute_kmalloc(self):
        n=self.get('x0')
        if not 1<=n<=96:raise ValueError('allocation fixture out of scope')
        self.allocations+=1
        if self.allocations==self.allocation_fail_at:
            self.set('x0',0);return
        addr=self.next_alloc;self.next_alloc+=256
        for i in range(n):self.put(addr+i,0,1)
        self.set('x0',addr)
    def update_mrs(self,op,a,arg,nxt):
        self.set(a[0],0x700000);return nxt
    def update_adrp(self,op,a,arg,nxt):
        self.set(a[0],0);return nxt
    def update_mov(self,op,a,arg,nxt):
        self.set(a[0],self.get(a[1]));return nxt
    def update_arith(self,op,a,arg,nxt):
        v=self.get(a[2]);v=self.shift(v,a[3]) if len(a)>3 else v
        left=self.get(a[1]);self.set(a[0],left+v if op=='add' else left-v)
        if op=='subs':self.cmp=(left,v,64 if a[0].startswith('x') else 32)
        return nxt
    def update_load(self,op,a,arg,nxt):
        n=1 if op=='ldrb' else 4 if op=='ldrsw' or a[0].startswith('w') else 8
        v=self.load(self.address(a[1]),n);self.set(a[0],signed(v,32) if op=='ldrsw' else v)
        return nxt
    def update_store(self,op,a,arg,nxt):
        n=1 if op=='strb' else 4 if a[0].startswith('w') else 8
        self.put(self.address(a[1]),self.get(a[0]),n)
        return nxt
    def update_pair(self,op,a,arg,nxt):
        n=4 if a[0].startswith('w') else 8;addr=self.address(a[2])
        for i,k in enumerate(a[:2]):
            if op=='ldp':self.set(k,self.load(addr+i*n,n))
            else:self.put(addr+i*n,self.get(k),n)
        return nxt
    def update_cmp(self,op,a,arg,nxt):
        self.cmp=(self.get(a[0]),self.get(a[1]),32 if a[0].startswith('w') else 64);return nxt
    def update_select(self,op,a,arg,nxt):
        if op=='cset':self.set(a[0],int(self.condition(a[1])))
        else:self.set(a[0],self.get(a[1]) if self.condition(a[3]) else self.get(a[2]))
        return nxt
    def update_shift(self,op,a,arg,nxt):
        self.set(a[0],self.shift(self.get(a[1]),op+' '+a[2]));return nxt
    def update_umulh(self,op,a,arg,nxt):
        self.set(a[0],((self.get(a[1])*self.get(a[2]))>>64));return nxt
    def update_multiply_add(self,op,a,arg,nxt):
        u,v=self.get(a[1])&0xffffffff,self.get(a[2])&0xffffffff
        if op=='smaddl':u,v=signed(u,32),signed(v,32)
        self.set(a[0],u*v+self.get(a[3]))
        return nxt
    def update_and(self,op,a,arg,nxt):
        self.set(a[0],self.get(a[1])&self.get(a[2]));return nxt
    def update_compare_branch(self,op,a,arg,nxt):
        return int(a[1].split()[0],16) if (self.get(a[0])==0)==(op=='cbz') else nxt
    def update_test_branch(self,op,a,arg,nxt):
        on=bool(self.get(a[0])&(1<<int(a[1][1:],0)))
        return int(a[2].split()[0],16) if on==(op=='tbnz') else nxt
    def update_branch(self,op,a,arg,nxt):
        return int(arg.split()[0],16)
    def update_nop(self,op,a,arg,nxt):
        return nxt
    def shift(self,v,s):
        if s=='sxtw':return signed(v,32)
        return super().shift(v,s)
    def condition(self,c):
        u,v,n=self.cmp;a,b=signed(u,n),signed(v,n)
        return {'eq':u==v,'ne':u!=v,'lt':a<b,'ge':a>=b,'le':a<=b,'gt':a>b,'cc':u<v,'cs':u>=v}[c]

def gate_from(updater, gatecode, temp, previous, hys, running):
    g=Gate(gatecode,updater.table,temp,previous,hys,running)
    # All copied memory is synthetic; preserve updater's new voltage tables.
    g.mem=dict(updater.mem)
    g.put(g.D+2816,previous,4);g.put(g.D+2580,hys,4)
    g.set('x20',previous);g.set('x23',g.T);g.set('w22',int(not running))
    return g.run()

class Replay:
    """Fixture updates on one ATL table; each check raises on failure and records its details in cases."""
    def __init__(self,ucode,gcode,table):
        self.ucode,self.gcode,self.table=ucode,gcode,table
        self.hot=next(i for i,r in enumerate(table) if int(r[0])==48);self.cold=self.hot-1;self.cases=[]
    def create(self,ffc,cur=1000,seed=None,alloc=None):
        """Run the updater; with seed, its hot row starts as a copy of seed's and allocations start at alloc."""
        u=Update(self.ucode,self.table,self.hot,ffc,[(4000,cur,100)]);u.table=self.table
        if seed is not None:
            for i in range(72):u.mem[u.T+self.hot*72+i]=seed.mem.get(seed.T+self.hot*72+i,0)
            u.next_alloc=alloc
        u.run();return u
    def check(self,name,condition,details):
        if not condition:raise AssertionError((name,details))
        self.cases.append({'name':name,'passed':True,'details':details})
    def gate(self,node,temp):return gate_from(node,self.gcode,temp,self.cold,0,True)
    def field(self,node,offset):return node.load(node.T+self.hot*72+offset,4)
    def single_updates(self):
        normal=self.create(False)
        self.check('normal voltage rows do not change permission current',self.field(normal,16)==0,{'max_current':self.field(normal,16)})
        r=self.gate(normal,480)
        self.check('normal-only update still rejects 48C',r['return']==-1,{'gate_return':r['return']})
        ffc=self.create(True)
        self.check('FFC update can change shared max_current',self.field(ffc,16)==1000,{'max_current':self.field(ffc,16)})
        r=self.gate(ffc,480)
        self.check('FFC alone leaves normal voltage path missing',r['return']==-1,{'gate_return':r['return'],'normal_count':self.field(ffc,24)})
        return normal,ffc
    def combined(self):
        both=self.create(False)
        # Retain this updater's payload and allocator, but copy the first synthetic update's table.
        u=self.create(True,seed=both,alloc=0x610000)
        for temp in [480,490,550,800]:
            r=self.gate(u,temp)
            self.check('populating zero-current hot tail admits '+str(temp/10)+'C',r['return']==0,{'temp_deci_c':temp,'gate_return':r['return']})
        return u
    def bounds_kept(self,nodes):
        table=self.table
        for node,label in nodes:
            original=b''.join(int(v).to_bytes(4,'little',signed=True) for row in table for v in row[:4])
            actual=b''.join(bytes(node.mem.get(node.T+i*72+j,0) for j in range(16)) for i in range(len(table)))
            self.check(label+' updater keeps all temperature bounds and hysteresis',actual==original,{'temperature_and_hysteresis_bytes_unchanged':actual==original})
    def zero_restore(self,u):
        u0=self.create(True,cur=0,seed=u,alloc=0x620000);r=self.gate(u0,490)
        self.check('zero FCC restores deny but not original voltage memory',r['return']==-1 and self.field(u0,24)==1,{'gate_return':r['return'],'normal_count_after_restore':self.field(u0,24)})

def main():
    p=argparse.ArgumentParser();p.add_argument('driver');p.add_argument('table');p.add_argument('output');args=p.parse_args()
    tablevals=pathlib.Path(args.table).read_bytes().decode().rstrip('\0').split('\0')
    table=[tablevals[i:i+9] for i in range(0,len(tablevals),9)]
    ucode=load_code(args.driver,'strategy_quickchg_smartchg_update_baa_para');gcode=load_code(args.driver,'mca_quick_charge_can_tbat_do_charge')
    replay=Replay(ucode,gcode,table)
    normal,ffc=replay.single_updates()
    u=replay.combined()
    replay.bounds_kept([(normal,'normal'),(ffc,'FFC'),(u,'combined')])
    replay.zero_restore(u)
    cases=replay.cases
    output={'scope':'Actual updater/gate instruction windows; synthetic memory and explicit external-call substitutes. Fixture voltage/current values are not device settings; no ioctl or mmap performed.','driver_sha256':PIN,'table_sha256':hashlib.sha256(pathlib.Path(args.table).read_bytes()).hexdigest(),'finding':'BAA interface can mutate shared max_current/voltage rows, but has no own high-temperature boundary or exact rollback guarantee. Raising the open-ended hot tail permits beyond any desired new finite cutoff; unsuitable as a standalone target-B controller.','case_count':len(cases),'cases':cases,'updater_trace':[hex(a) for a in u.path],'updater_writes':u.writes}
    pathlib.Path(args.output).write_text(json.dumps(output,ensure_ascii=False,indent=2)+'\n')
    print('BAA_GATE_REPLAY:',len(cases),'PASS; normal-only denies; combined permits open-ended hot tail; finite custom cutoff absent.')
if __name__=='__main__':main()
