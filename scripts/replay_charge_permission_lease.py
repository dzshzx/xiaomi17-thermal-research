#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Real pinned MCA instructions + explicitly hypothetical lease dispatcher.
No device access. Outputs never imply a kernel implementation or CP hardware test.
--require-baa-contract deliberately exits 1 when BAA alone violates the contract.
"""
import argparse
import dataclasses
import hashlib
import json
from pathlib import Path
import subprocess
import sys
from charge_permission_lease import Policy, Sample, PermissionLease
from replay_quickcharge_baa import Update, load_code, gate_from, SMART_PIN
from replay_quickcharge_gate import Gate, PIN

TABLE_PINS={
    'local':'297391617852fec475655522a22b740f9da7a73acbb636be53ab3d9fca545054',
    'global':'f52192a72e0c47f169e8161cac4dc5323c73c45b67abbe2990dc27ce9ce492c6'}
# Mandatory-model fixture, not a proposed deployment configuration.
P=Policy(503,483,850,800,1000,100,1000)


def snapshot(node):
    return bytes(node.mem.get(node.T+i,0) for i in range(len(node.table)*72))


def prepare(ucode,table,current=1000,fail_normal=False,fail_ffc=False):
    hot=len(table)-1
    normal=Update(ucode,table,hot,False,[(4000,current,100)],
                  allocation_fail_at=1 if fail_normal else None)
    normal_result=normal.run()
    combined=Update(ucode,table,hot,True,[(4000,current,100)],
                    allocation_fail_at=1 if fail_ffc else None)
    # Every byte here is synthetic. This preserves the first update's row buffer.
    combined.mem=dict(normal.mem)
    # Restore the second payload and synthetic ABI registers without touching row.
    for j,v in enumerate([0,1,hot,0,0,1]): combined.put(combined.payload+j*4,v,4)
    for j,v in enumerate([4000,current,100]): combined.put(combined.payload+24+j*4,v,4)
    combined.next_alloc=0x610000
    ffc_result=combined.run()
    row=combined.T+hot*72
    valid=(combined.load(row+16,4)==current
           and combined.load(row+24,4)==1 and combined.load(row+48,4)==1
           and combined.load(row+40,8)!=0 and combined.load(row+64,8)!=0)
    return combined,valid,normal_result,ffc_result


class Dispatch:
    def __init__(self,ucode,gcode,table,identity,policy=P):
        self.table=table;self.gcode=gcode;self.hot=len(table)-1
        self.stock=Gate(gcode,table,490,self.hot-1,0,True)
        self.stock.table=table
        self.stock_snapshot=snapshot(self.stock)
        self.shadow,valid,_,_=prepare(ucode,table,policy.current_limit_ma)
        if not valid: raise ValueError('shadow verification failed')
        self.guard=PermissionLease(identity,'synthetic-boot')
        self.token=self.guard.acquire('synthetic-controller',policy,0,0,identity)
        self.identity=identity
        self.previous=self.hot-1;self.hys=0
        self.source='stock'

    def step(self,now,temp,cp=400,**kwargs):
        decision=self.guard.evaluate(now,Sample(temp,now),Sample(cp,now),self.identity,**kwargs)
        # Stock is immutable. A future adapter must make this selection atomic.
        use_shadow=decision.use_shadow and type(temp) is int and temp>=480
        self.source='shadow' if use_shadow else 'stock'
        if decision.stop_pending:
            result={'return':-1,'new_index':self.previous,'new_hys_direction':self.hys,
                    'calls':[],'addresses':[]}
        elif temp is None or type(temp) is not int:
            # Sensor failure is fail-closed here, not fed as an invented FG reading.
            result={'return':-1,'new_index':self.previous,'new_hys_direction':self.hys,
                    'calls':[],'addresses':[]}
        else:
            image=self.shadow if use_shadow else self.stock
            result=gate_from(image,self.gcode,temp,self.previous,self.hys,True)
            self.previous=result['new_index'];self.hys=result['new_hys_direction']
            if use_shadow and result['return']==0:
                self.guard.mark_admitted(decision.token)
        if snapshot(self.stock)!=self.stock_snapshot:
            raise AssertionError('immutable stock changed')
        return {'source':self.source,'gate_return':result['return'],
                'reason':decision.reason,'status':self.guard.status()}


def audit(driver,smart,out):
    if hashlib.sha256(Path(smart).read_bytes()).hexdigest()!=SMART_PIN:
        raise ValueError('smart driver identity mismatch')
    findings={}
    for path,fn in [(driver,'strategy_quickchg_smartchg_update_baa_para'),
                    (driver,'mca_quick_charge_can_tbat_do_charge'),
                    (driver,'mca_quick_charge_monitor_work'),
                    (driver,'mca_quick_charge_start_charging'),
                    (driver,'mca_quick_charge_stop_charging'),
                    (smart,'smart_charge_file_close')]:
        text=subprocess.check_output(['aarch64-linux-gnu-objdump','-dr','--disassemble='+fn,str(path)],text=True)
        (out/(fn+'.asm.txt')).write_text(text)
        calls=[]
        for line in text.splitlines():
            if 'R_AARCH64_CALL26' in line: calls.append(line.strip())
        findings[fn]={'call_relocations':calls,'sha256':hashlib.sha256(text.encode()).hexdigest()}
    names=subprocess.check_output(['aarch64-linux-gnu-nm',str(smart)],text=True)
    findings['smart_timer_related_symbols']=[l for l in names.splitlines()
             if any(s in l for s in ('timer','ktime','delayed_work'))]
    findings['scope']='Read selected full functions and direct call relocations only. Smart driver has unrelated timers; no whole-driver absence claim. Indirect callees/liveness/runtime hooks remain unverified.'
    return findings


def parse_args():
    ap=argparse.ArgumentParser()
    ap.add_argument('driver');ap.add_argument('table');ap.add_argument('output_dir')
    ap.add_argument('--smart-driver');ap.add_argument('--require-baa-contract',action='store_true')
    return ap.parse_args()


def load_table(path):
    blob=Path(path).read_bytes();digest=hashlib.sha256(blob).hexdigest()
    table_name=next((k for k,v in TABLE_PINS.items() if v==digest),None)
    if table_name is None: raise ValueError('table identity mismatch')
    vals=blob.decode().rstrip('\0').split('\0')
    if len(vals)%9: raise ValueError('table shape')
    table=[vals[i:i+9] for i in range(0,len(vals),9)]
    hot=len(table)-1
    if int(table[hot][0])!=48 or int(table[hot][4])!=0: raise ValueError('unexpected hot tail')
    return table,digest,table_name


def baa_violations(ucode,gcode,table):
    hot=len(table)-1
    combined,valid,_,_=prepare(ucode,table)
    if not valid: raise AssertionError('fixture preparation')
    violations=[]
    for label,temp,now in [('finite cutoff',503,1),('deadline after controller death',490,1000)]:
        r=gate_from(combined,gcode,temp,hot-1,0,True)
        if r['return']!=-1:
            violations.append({'contract':label,'temp_deci_c':temp,'synthetic_time_ms':now,
                               'required_return':-1,'actual_return':r['return'],
                               'note':'Existing gate has no lease clock argument; no updater runs after simulated controller death.'})
    return violations


class Cases:
    def __init__(self,ucode,gcode,table,identity):
        self.ucode=ucode;self.gcode=gcode;self.table=table;self.identity=identity
        self.hot=len(table)-1;self.rows=[]

    def check(self,name,ok,details):
        if not ok: raise AssertionError((name,details))
        self.rows.append({'name':name,'passed':True,'details':details})

    def dispatch(self,*policy):
        return Dispatch(self.ucode,self.gcode,self.table,self.identity,*policy)

    def cutoffs(self):
        for cutoff in [491,503,517]:
            policy=dataclasses.replace(P,battery_cutoff_deci_c=cutoff,battery_rearm_deci_c=cutoff-20)
            d=self.dispatch(policy)
            r=d.step(1,cutoff-1)
            self.check('below fixture cutoff '+str(cutoff),r['source']=='shadow' and r['gate_return']==0,r)
            r=d.step(2,cutoff)
            self.check('exact fixture cutoff '+str(cutoff),r['source']=='stock' and r['gate_return']==-1 and r['status']['stop_pending'],r)

    def band_and_deadline(self):
        for temp in [550,800]:
            d=self.dispatch();r=d.step(1,temp)
            self.check('out of fixture band '+str(temp),r['gate_return']==-1 and r['source']=='stock',r)
        for time in [999,1000,100000]:
            d=self.dispatch();r=d.step(time,490)
            self.check('deadline '+str(time),(r['gate_return']==0)==(time<1000),r)

    def expiry_and_withdrawal(self):
        d=self.dispatch();d.step(1,490)
        d.guard.kernel_tick(1000)
        self.check('expiry callback independent of user process',d.guard.lease is None and d.guard.stop_pending,d.guard.status())
        r=d.step(1001,450)
        self.check('pending CP stop cannot restart stock',r['gate_return']==-1,r)
        d.guard.stop_ack(d.token,True);r=d.step(1002,450)
        self.check('verified stop allows stock evaluation',r['source']=='stock' and r['gate_return']==0,r)
        self.check('stock bytes preserved after withdrawal',snapshot(d.stock)==d.stock_snapshot,{'stock_sha256':hashlib.sha256(d.stock_snapshot).hexdigest()})

    def faults(self):
        for flags in [{'enabled':False},{'charge_enabled':False},{'withdraw':True},{'current_cap_verified':False}]:
            d=self.dispatch();d.step(1,490);r=d.step(2,490,**flags)
            self.check('fault '+str(flags),r['source']=='stock' and r['gate_return']==-1 and r['status']['stop_pending'],r)
        for temp,cp in [(None,400),(490,None),(490,850)]:
            d=self.dispatch();d.step(1,490);r=d.step(2,temp,cp)
            self.check('sensor/CP fault '+str((temp,cp)),r['gate_return']==-1 and r['status']['stop_pending'],r)

    def stock_differential(self):
        # Differential stock behavior below original hot entry, including stock hot hysteresis.
        hot=self.hot;total=0
        for previous,hys in [(hot-1,0),(hot,1)]:
            for temp in range(130,480):
                d=self.dispatch();d.previous=previous;d.hys=hys
                r=d.step(1,temp)
                reference=gate_from(d.stock,self.gcode,temp,previous,hys,True)
                if r['gate_return']!=reference['return'] or r['source']!='stock':
                    raise AssertionError(('stock differential',temp,previous,hys,r,reference))
                total+=1
        self.check('stock differential',total==700,{'comparisons':total,'previous_states':[hot-1,hot],'temp_deci_c_inclusive':[130,479]})
        return total

    def allocation_failures(self):
        # Actual updater failure handling: successful return does not mean both buffers changed.
        hot=self.hot
        for fail_normal,fail_ffc in [(True,False),(False,True),(True,True)]:
            partial,good,nr,fr=prepare(self.ucode,self.table,fail_normal=fail_normal,fail_ffc=fail_ffc)
            r=gate_from(partial,self.gcode,490,hot-1,0,True)
            self.check('allocation failure '+str((fail_normal,fail_ffc)),not good and nr['return']==0 and fr['return']==0 and r['return']==-1,
                  {'normal_return':nr['return'],'ffc_return':fr['return'],'complete_shadow':good,
                   'gate_return':r['return'],'changed_permission_current':partial.load(partial.T+hot*72+16,4)})

    def old_buffer_freed(self):
        # Show why saving original pointer bytes is not an exact rollback strategy.
        row=self.hot-1;u=Update(self.ucode,self.table,row,False,[(4000,1000,100)])
        original_ptr=0x680000;u.put(u.T+row*72+24,1,4);u.put(u.T+row*72+40,original_ptr,8)
        for j,v in enumerate([4100,2000,100]): u.put(original_ptr+j*4,v,4)
        u.run()
        self.check('old buffer freed by updater',original_ptr in u.frees and u.load(u.T+row*72+40,8)!=original_ptr,
              {'freed_original_pointer':hex(original_ptr),'kfree_arguments':[hex(x) for x in u.frees],
               'note':'kfree is an explicit substitute; observed call arguments, not actual use-after-free execution.'})


def main():
    a=parse_args()
    out=Path(a.output_dir)
    if out.exists(): raise ValueError('output must be new')
    table,digest,table_name=load_table(a.table)
    ucode=load_code(a.driver,'strategy_quickchg_smartchg_update_baa_para')
    gcode=load_code(a.driver,'mca_quick_charge_can_tbat_do_charge')
    violations=baa_violations(ucode,gcode,table)
    out.mkdir(parents=True)
    if a.require_baa_contract:
        (out/'baa-contract.json').write_text(json.dumps({'violations':violations,'scope':'Actual pinned updater/gate on synthetic memory; injected contract time is not read by the real gate.'},indent=2)+'\n')
        print('BAA_CONTRACT:',len(violations),'VIOLATIONS')
        return 1 if violations else 0
    c=Cases(ucode,gcode,table,PIN+':'+digest)
    c.cutoffs();c.band_and_deadline();c.expiry_and_withdrawal();c.faults()
    total=c.stock_differential()
    c.allocation_failures();c.old_buffer_freed()
    cases=c.rows
    report={'scope':'Pinned real updater/gate instructions on synthetic memory. Lease dispatcher/timer/stop acknowledgements are a new offline specification, NOT existing kernel capabilities or hardware confirmation.',
            'driver_sha256':PIN,'table_sha256':digest,'table':table_name,
            'fixture_policy':dataclasses.asdict(P),'fixture_policy_not_approved_for_deployment':True,
            'baa_contract_violations':violations,'case_count':len(cases),'cases':cases,
            'stock_differential_comparisons':total,
            'baa_path_alone_sufficient':False,
            'kernel_adapter_implemented':False,
            'live_stop_or_restore_validated':False}
    if a.smart_driver: report['static_audit']=audit(a.driver,a.smart_driver,out)
    (out/'report.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n')
    print('LEASE_INSTRUCTION_REPLAY:',len(cases),'PASS;',total,'stock comparisons; BAA-only violations',len(violations))
    return 0
if __name__=='__main__': sys.exit(main())
