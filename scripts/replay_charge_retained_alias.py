#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Pinned real gate + status-reader instruction windows; synthetic memory only.
Shows why a root-only swap doesn't release a selected subtable alias. Never frees
kernel memory. --require-root-only-contract intentionally returns 1 on failure.
"""
import argparse,hashlib,json,sys
from pathlib import Path
from replay_quickcharge_baa import load_code
from replay_quickcharge_gate import Gate,operands
from replay_charge_permission_lease import prepare,TABLE_PINS
from charge_shadow_lifetime import Lifetime


def _register(reg):
    # wN is the low half of xN; both names share one 64-bit slot.
    return 'x'+reg[1:] if reg.startswith('w') else reg


def _sign32(value):return value-(1<<32) if value&(1<<31) else value


class _StatusCore:
    """Register file and read log for the pinned status-reader window."""
    def __init__(self,memory,driver):
        self.memory=memory;self.registers={'x2':driver};self.reads=[]

    def get(self,reg):
        if reg.startswith('#'):return int(reg[1:],0)
        return self.registers.get(_register(reg),0)

    def put(self,reg,value):self.registers[_register(reg)]=value&((1<<32)-1 if reg.startswith('w') else (1<<64)-1)

    def ldr(self,pc,args):
        m=args[1].strip('[]').split(', ');address=self.get(m[0])+int(m[1][1:],0) if len(m)>1 else self.get(m[0])
        size=4 if args[0].startswith('w') else 8
        missing=[a for a in range(address,address+size) if a not in self.memory]
        if missing:raise ValueError('unmapped synthetic status read')
        self.reads.append({'instruction':hex(pc),'address':hex(address),'bytes':size})
        self.put(args[0],int.from_bytes(bytes(self.memory[address+i] for i in range(size)),'little'))

    def arith(self,op,args):
        """Register-only ops; returns False for an unhandled mnemonic."""
        if op=='sub':self.put(args[0],self.get(args[1])-self.get(args[2]))
        elif op=='mov':self.put(args[0],self.get(args[1]))
        elif op=='smaddl':
            self.put(args[0],_sign32(self.get(args[1])&0xffffffff)*_sign32(self.get(args[2])&0xffffffff)+self.get(args[3]))
        else:return False
        return True


def status_reader(code,memory,driver):
    # Actual pinned 3a4c..3a6c status-value reader path, not the full dispatch.
    core=_StatusCore(memory,driver);pc=0x3a4c
    while pc<=0x3a68:
        op,arg=code[pc];args=operands(arg.split('//')[0].strip())
        if op=='ldr':core.ldr(pc,args)
        elif op=='cbz':
            if core.get(args[0])==0:return {'path':'count-zero fallback (not executed here)','reads':core.reads}
        elif not core.arith(op,args):raise ValueError(('unhandled status instruction',hex(pc),op,arg))
        pc+=4
    return {'path':'real nonzero-count instruction core','raw_row_value':core.get('w8'),'reads':core.reads}


def main():
    a=argparse.ArgumentParser();a.add_argument('driver');a.add_argument('table');a.add_argument('output')
    a.add_argument('--require-root-only-contract',action='store_true');p=a.parse_args()
    if Path(p.output).exists():raise ValueError('output must be new')
    blob=Path(p.table).read_bytes();digest=hashlib.sha256(blob).hexdigest()
    if digest not in TABLE_PINS.values():raise ValueError('table pin')
    vals=blob.decode().rstrip('\0').split('\0');table=[vals[i:i+9] for i in range(0,len(vals),9)]
    hot=len(table)-1
    ucode=load_code(p.driver,'strategy_quickchg_smartchg_update_baa_para')
    gcode=load_code(p.driver,'mca_quick_charge_can_tbat_do_charge')
    scode=load_code(p.driver,'mca_quick_charge_get_status')
    shadow,good,_,_=prepare(ucode,table)
    if not good:raise AssertionError('shadow fixture')
    g=Gate(gcode,table,490,hot-1,0,True);g.mem=dict(shadow.mem);first=g.run()
    expected=g.T+hot*72+24
    if first['return']!=0 or g.load(g.D+3064,8)!=expected:raise AssertionError('gate did not publish expected alias')
    stock=Gate(gcode,table,490,hot,1,True);stock_root=0x900000;second_shadow_root=0xa00000
    merged=dict(g.mem)
    for i in range(len(table)*72):
        merged[stock_root+i]=stock.mem.get(stock.T+i,0)
        merged[second_shadow_root+i]=g.mem.get(g.T+i,0)
    # Withdraw extension by changing root and rerunning the real gate at 49C.
    withdrawn=Gate(gcode,table,490,first['new_index'],first['new_hys_direction'],True)
    withdrawn.mem=dict(merged);withdrawn.set('x23',stock_root);withdrawn.put(withdrawn.D+2336,stock_root,8)
    withdrawn.put(withdrawn.D+2816,first['new_index'],4);withdrawn.put(withdrawn.D+2580,first['new_hys_direction'],4)
    denied=withdrawn.run();retained=withdrawn.load(withdrawn.D+3064,8)
    status=status_reader(scode,withdrawn.mem,withdrawn.D)
    if denied['return']!=-1 or retained!=expected:raise AssertionError('unexpected withdrawal fixture path')
    table_read=[r for r in status['reads'] if int(r['address'],16)>=g.T and int(r['address'],16)<g.T+len(table)*72]
    if len(table_read)!=2:raise AssertionError(('status reader no retained table reads',status))
    # A subsequent same-index gate evaluation with another shadow root can skip
    # 8638 and continue using the first generation's selected row alias.
    replacement=Gate(gcode,table,490,first['new_index'],first['new_hys_direction'],True)
    replacement.mem=dict(merged);replacement.set('x23',second_shadow_root)
    replacement.put(replacement.D+2336,second_shadow_root,8)
    replacement.put(replacement.D+2816,first['new_index'],4);replacement.put(replacement.D+2580,first['new_hys_direction'],4)
    replaced=replacement.run()
    old_alias=replacement.load(replacement.D+3064,8)
    if replaced['return']!=0 or old_alias!=expected:raise AssertionError('same-index fixture path changed')
    violations=[
      {'contract':'root withdrawal makes old shadow unreachable','gate_return':denied['return'],
       'new_root':hex(stock_root),'retained_alias':hex(retained),'status_reader_reads':status['reads'],
       'status_raw_value':status.get('raw_row_value'),'violation':'status reader still follows selected alias into the old shadow'},
      {'contract':'new shadow root rebinds same-index selected alias','gate_return':replaced['return'],
       'new_root':hex(second_shadow_root),'retained_alias':hex(old_alias),
       'alias_publication_address_executed':'0x8638' in replaced['addresses'],
       'violation':'same-index successful path retains previous generation alias'}]
    # A cooperative model pins enrolled aliases and existing reader handles.
    life=Lifetime();epoch=life.prepare(True,True);life.publish(epoch,'synthetic-owner')
    life.alias_attach(epoch,'D+3064');reader=life.reader_enter(epoch,'D+3064')
    life.revoke(epoch);life.stop_ack(epoch,True,True)
    try:life.collect(epoch);raise AssertionError('unsafe early collect permitted')
    except ValueError:early_collect_refused=True
    life.alias_rebind_stock(epoch,'D+3064')
    try:life.grace_ack(epoch);raise AssertionError('reader drain bypassed')
    except ValueError:reader_pin_refused=True
    life.reader_exit(reader);life.grace_ack(epoch);life.collect(epoch)
    report={'scope':'Actual pinned gate and selected status-reader core; synthetic addresses/memory. No kernel frees or actual race injected. Cooperative lifecycle is a separate hypothetical specification.',
      'table_sha256':digest,'root_only_contract_violations':violations,
      'model_early_collect_refused':early_collect_refused,'model_reader_pin_blocks_grace':reader_pin_refused,
      'model_final_state':life.status(epoch),
      'hardware_stop_ack_verified':False,'actual_readers_enrolled':False,
      'evidence_counts':{'real_gate_paths':3,'root_only_violations':2,'status_table_reads':len(table_read)},
      'admission_gate_addresses':first['addresses'],'withdraw_gate_addresses':denied['addresses'],
      'same_index_gate_addresses':replaced['addresses']}
    Path(p.output).write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n')
    print('RETAINED_ALIAS_REPLAY: 2 root-only violations; actual status read follows old shadow; cooperative model refuses early free')
    return 1 if p.require_root_only_contract else 0
if __name__=='__main__':sys.exit(main())
