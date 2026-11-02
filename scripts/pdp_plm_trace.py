#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Offline replay of PLM request, aggregation, target selection and notification.

Uses the fixed PDP image and the bounded Thumb interpreter in pdp_window_trace.
Only synthetic memory is accessed. Mutexes, scheduling and terminal notification/
DVFS callbacks are recorded stubs. PLM arithmetic and selection execute decoded
instructions. The expected results are an independent reference model.
"""
import argparse
import hashlib
import json
import random
import subprocess
import tempfile
from pathlib import Path

from pdp_window_trace import IMAGE_SHA, Replay, WINDOW, FSTATE, WSTATE, parse_disassembly

PLM = 0x813d06a8
CALLBACKS = 0x813d0c38
DOMAIN = 0x2001dc3c
CORE_DESC = 0x2001dc40
REQUEST = 0x200078f8
AGGREGATE = 0x200074a8
TARGET = 0x20007ab8
GATE = 0x2000c0d0
RANGES = {
    'aggregate': (0x200074a8, 0x20007618),
    'request': (0x200078e8, 0x20007a88),
    'target': (0x20007a88, 0x20007b14),
    'notification-gate': (0x2000c0d0, 0x2000c0fa),
    'level-request': (0x20007810, 0x2000788c),
    'llm-status': (0x20002b3c, 0x20002b80),
    'llm-worker': (0x20003008, 0x20003078),
    'window-fsm': (0x200031a4, 0x200032c0),
    'domain-count': (0x20008130, 0x20008140),
    'mapper-cap2phy': (0x20008440, 0x20008490),
    'mapper-phy2cap': (0x200084d4, 0x2000851c),
    'mapper-slide': (0x20008560, 0x200085c4),
    'mapper-bounds': (0x200085c4, 0x20008630),
    'level-read-helper': (0x20006654, 0x20006684),
    'target-publish': (0x20006684, 0x200066a4),
    'level-convert': (0x2000bdb0, 0x2000bdc0),
    'level-get-message': (0x2000beb2, 0x2000bed4),
    'publish-registration': (0x2000626a, 0x200062c0),
    'execution-callback-caller': (0x2000341c, 0x20003498),
    'notification-callback': (0x200066a4, 0x200066f8),
    'protocol-dispatch': (0x2000c12c, 0x2000c17c),
    'perf-dispatch': (0x2000c27e, 0x2000c310),
}


class PLMReplay(Replay):
    def __init__(self, image, ins, requested=0, cores=0x3f):
        super().__init__(image, ins)
        for p in range(PLM, PLM+0x100):
            self.put(p, 0, 1)
        self.put(PLM+1, requested, 1)
        self.put(PLM+0x1c, 29, 1)
        self.put(PLM+0x69, 2, 1)
        self.put(CALLBACKS, 0x200066a5)
        self.put(CALLBACKS+20, 0)
        self.put(DOMAIN, 0)
        self.put(CORE_DESC+12, cores)

    def stub(self, target):
        if target == REQUEST:
            return False
        if target in (0x2000a880, 0x2000a8c8, 0x2000a89c):
            # Assume initialized, uncontended synthetic mutex.
            self.r['r0'] = 1
        elif target == 0x200037a0:
            self.r['r0'] = 3
        elif target == 0x20007720:
            base = self.r['r0']
            self.calls.append({'kind':'notify', 'index':self.get(base+2,1),
                               'source':self.get(base+21,1)})
            self.r['r0'] = 0
        elif target == 0x2000341c:
            self.calls.append({'kind':'execute', 'index':self.r['r0']})
            self.r['r0'] = 0
        else:
            return super().stub(target)
        return True

    def request(self, source, index, sub=0):
        self.r['r1'] = sub
        self.r['r2'] = index
        return self.run(REQUEST, source)

    def aggregate(self):
        self.run(AGGREGATE, PLM)
        target = self.run(TARGET, PLM)
        return {
            'base_limit':self.get(PLM+4,1), 'base_winner':self.get(PLM+20,1),
            'report_limit':self.get(PLM+2,1), 'report_winner':self.get(PLM+21,1),
            'target':target,
            'per_core_limit':[self.get(PLM+6+i,1) for i in range(6)],
            'per_core_winner':[self.get(PLM+22+i,1) for i in range(6)],
        }

    def apply_gate(self, target):
        self.r['r1'] = target
        return self.run(GATE, PLM)


def _bucket_requests(requests):
    """Split (source, sub, index) requests into the three PLM request tables."""
    dual = [[0,0] for _ in range(11)]
    single = [0]*14
    per = [[0]*6 for _ in range(3)]
    for source, sub, index in requests:
        if source <= 10: dual[source][sub] = index
        elif 11 <= source <= 24: single[source-11] = index
        elif 29 <= source <= 31: per[source-29][sub] = index
        else: raise ValueError(source)
    return dual, single, per


def _base_limit(dual, masks):
    """Highest unmasked dual-slot request; winner 255 when none is above zero."""
    base, bw = 0, 255
    for s in range(11):
        if masks[s]: continue
        for v in dual[s]:
            if v > base: base,bw = v,s
    return base, bw


def _report_limit(base, bw, single):
    report, rw = base,bw
    for i,v in enumerate(single):
        if v > report: report,rw = v,11+i
    return report, rw


def _per_core_limits(per, cores):
    """Per-core maximum over sources 29..31; disabled cores keep limit 0, winner 0."""
    pc = [0]*6
    pw = [0]*6
    for c in range(6):
        if not cores & (1<<c): continue
        pw[c] = 255
        for s in range(3):
            if per[s][c] > pc[c]: pc[c],pw[c] = per[s][c],29+s
    return pc, pw


def model(requests, masks, cores, requested):
    dual, single, per = _bucket_requests(requests)
    base, bw = _base_limit(dual, masks)
    report, rw = _report_limit(base, bw, single)
    pc, pw = _per_core_limits(per, cores)
    target = max([requested,base]+[pc[c] for c in range(6) if cores & (1<<c)])
    return {'base_limit':base, 'base_winner':bw, 'report_limit':report,
            'report_winner':rw, 'target':target, 'per_core_limit':pc,
            'per_core_winner':pw}


def load(image, output):
    ins = {}
    with tempfile.TemporaryDirectory(prefix='pdp-plm-') as tmp:
        binary = Path(tmp)/'code0.bin'
        binary.write_bytes(image[0x1000:0x11d7c])
        for name,(start,end) in RANGES.items():
            text = subprocess.run(['objdump','-D','-z','-b','binary','-m','arm',
                '-M','force-thumb','--adjust-vma=0x20000000',
                f'--start-address={start}',f'--stop-address={end}',str(binary)],
                check=True,text=True,capture_output=True).stdout
            ins.update(parse_disassembly(text))
            (output/(name+'.asm.txt')).write_text(text.replace(str(binary),'pdp-code0.bin'))
    return ins


CASES = [
    ('all requests clear',[],0,0x3f,[]),
    ('source3 direct limit',[(3,0,8)],0,0x3f,[]),
    ('source6 direct limit',[(6,0,24)],0,0x3f,[]),
    ('source20 report limit',[(20,0,12)],0,0x3f,[]),
    ('source20 with requested target',[(20,0,12)],4,0x3f,[]),
    ('source3 and source20 different outputs',[(3,0,5),(20,0,12)],0,0x3f,[]),
    ('source6 stricter than source20',[(6,0,24),(20,0,21)],0,0x3f,[]),
    ('source6 release stage with source20',[(6,0,5),(20,0,9)],0,0x3f,[]),
    ('source3 subslot1',[(3,1,8)],0,0x3f,[]),
    ('dual group tie prefers earlier source',[(3,0,9),(6,0,9)],0,0x3f,[]),
    ('cross group tie preserves dual source',[(3,0,9),(20,0,9)],0,0x3f,[]),
    ('single group tie prefers earlier source',[(11,0,9),(20,0,9)],0,0x3f,[]),
    ('masked source3 excluded',[(3,0,9),(6,0,5),(20,0,7)],0,0x3f,[3]),
    ('active per core source direct only',[(29,0,10),(20,0,7)],0,1,[]),
    ('inactive core request excluded',[(29,1,10),(20,0,7)],0,1,[]),
    ('two active cores',[(29,0,4),(30,1,11),(20,0,7)],0,3,[]),
    ('per core tie earlier source',[(29,0,10),(30,0,10)],0,1,[]),
    ('later core highest bit',[(31,5,28)],0,32,[]),
    ('source20 cleared',[(20,0,12),(20,0,0)],0,0x3f,[]),
]
SEED = 0x504c4d
REJECTED = [
    ('reserved source rejected',26,0,4,2),
    ('pstate out of range rejected',3,0,29,2),
    ('dual subslot out of range rejected',3,2,4,2),
    ('core id out of range rejected',29,6,4,2),
    ('inactive PLM rejects request',3,0,4,0)]
# Standard LEVEL_GET reads two firmware-maintained values and clamps.
LEVEL_GET = [
    ('level_get clamps shared target to report cap',28,16,16),
    ('level_get retains lower target',10,16,10),
    ('level_get zero report cap',28,0,0),
    ('level_get bounds high report cap',28,255,28)]


def seeded_requests(rng):
    requests=[]
    for _ in range(25):
        src=rng.choice(list(range(25))+[29,30,31])
        sub=rng.randrange(2) if src<=10 else rng.randrange(6) if src>=29 else 0
        requests.append((src,sub,rng.randrange(29)))
    return requests


def gate_calls(vm):
    return [x for x in vm.calls if x['kind'] in ('notify','execute')]


def aggregate_gate(vm):
    got=vm.aggregate();vm.calls.clear();vm.apply_gate(got['target'])
    return got


class Trace:
    def __init__(self,image,ins):
        self.image=image;self.ins=ins;self.rows=[]

    def vm(self,*args):
        return PLMReplay(self.image,self.ins,*args)

    def check(self,name,requests,requested,cores,masked):
        vm=self.vm(requested,cores)
        for src,sub,index in requests:
            assert vm.request(src,index,sub)==0,(src,sub,index)
        masks=[int(s in masked) for s in range(11)]
        for s,mask in enumerate(masks): vm.put(PLM+90+s,mask,1)
        got=vm.aggregate()
        want=model(requests,masks,cores,requested)
        assert got==want,(name,got,want)
        row={'case':name,'requests':requests,'observed':got,
             'instruction_count':len(vm.visited),
             'path_sha256':hashlib.sha256(','.join(hex(x) for x in vm.visited).encode()).hexdigest()}
        if not name.startswith('seeded selection'):
            row['executed_addresses']=[hex(x) for x in vm.visited]
        self.rows.append(row)
        print('PASS',name,'report',got['report_limit'],'target',got['target'])
        return vm,got

    def selection(self):
        for args in CASES: self.check(*args)
        rng=random.Random(SEED)
        for i in range(100):
            requests=seeded_requests(rng)
            masked=[s for s in range(11) if rng.randrange(8)==0]
            self.check('seeded selection %03d'%i,requests,rng.randrange(29),rng.randrange(64),masked)

    def notification_gate(self):
        rows=self.rows
        # Exercise notification gate against a source20-only report change.
        vm,got=self.check('notification gate source20',[(20,0,12)],0,0x3f,[])
        vm.calls.clear();vm.apply_gate(got['target'])
        assert gate_calls(vm)==[
            {'kind':'notify','index':12,'source':20}]
        rows[-1]['gate_calls']=vm.calls.copy()
        # Same upper bound, different winning source: identity remains local.
        vm.request(20,0);vm.request(3,12)
        got=aggregate_gate(vm)
        assert gate_calls(vm)==[
            {'kind':'execute','index':12}]
        rows.append({'case':'equal report source handoff','observed':got,'gate_calls':vm.calls.copy()})
        # Source6 changes report and direct target together.
        vm,got=self.check('notification gate source6',[(6,0,24)],0,0x3f,[])
        vm.calls.clear();vm.apply_gate(got['target'])
        assert gate_calls(vm)==[
            {'kind':'notify','index':24,'source':6},{'kind':'execute','index':24}]
        rows[-1]['gate_calls']=vm.calls.copy()

    def llm_worker(self):
        rows=self.rows
        # Same synthetic PLM state: real LLM worker -> request store -> aggregate.
        vm=self.vm()
        vm.status(47)  # floor(47*23/90)=12
        vm.run(0x20003008)
        got=aggregate_gate(vm)
        assert got['report_limit']==12 and got['target']==0 and got['report_winner']==20
        rows.append({'case':'integrated LLM worker report','observed':got,'gate_calls':vm.calls.copy()})
        # A host target response is an explicit input, not generated by the emulator.
        assert vm.run(0x20007810,12)==0
        got=aggregate_gate(vm)
        assert got['target']==12 and got['report_limit']==12
        assert vm.calls==[{'kind':'execute','index':12}]
        rows.append({'case':'explicit host target after report','observed':got,'gate_calls':vm.calls.copy()})
        # Source20 relaxation changes the report before the host target changes.
        vm.status(0);vm.run(0x20003008)
        got=aggregate_gate(vm)
        assert got['target']==12 and got['report_limit']==0
        assert vm.calls==[{'kind':'notify','index':0,'source':255}]
        rows.append({'case':'hardware status released host target retained','observed':got,'gate_calls':vm.calls.copy()})
        assert vm.run(0x20007810,0)==0
        got=aggregate_gate(vm)
        assert got['target']==0 and got['report_limit']==0
        assert vm.calls==[{'kind':'execute','index':0}]
        rows.append({'case':'explicit host target recovery','observed':got,'gate_calls':vm.calls.copy()})

    def window(self):
        # Integrate source6 and source20 with the real request entrypoint.
        vm=self.vm()
        vm.status(83);vm.run(0x20003008);vm.run(0x200031a4)
        got=vm.aggregate()
        assert got['report_limit']==24 and got['target']==24 and got['report_winner']==6
        self.rows.append({'case':'integrated window transition first stage','observed':got})
        vm.run(0x20008560,24);vm.run(0x200031a4);vm.status(16);vm.run(0x20003008)
        got=vm.aggregate()
        assert vm.get(WINDOW+4,1)==5 and got['report_limit']==9 and got['target']==5
        self.rows.append({'case':'integrated shifted window split outputs','observed':got})

    def rejections(self):
        for name,src,sub,index,active in REJECTED:
            vm=self.vm();vm.put(PLM+105,active,1)
            before=bytes(vm.get(PLM+i,1) for i in range(106))
            rc=vm.request(src,index,sub)
            assert rc==0xffffffea and before==bytes(vm.get(PLM+i,1) for i in range(106))
            self.rows.append({'case':name,'return_code':-22,'request_table_unchanged':True})
            print('PASS',name)

    def level_get(self):
        rows=self.rows
        for name,stored,cap,want in LEVEL_GET:
            vm=self.vm()
            vm.put(0x17630120,stored);vm.put(0x17630130,cap)
            got=vm.run(0x20006654,0)
            assert got==want,(name,got,want)
            rows.append({'case':name,'stored_level':stored,'cap_level':cap,'returned_level':got})
            print('PASS',name)
        vm=self.vm()
        # Callback converts requested internal index 12 to ascending level 16.
        vm.run(0x20006684,12)
        assert vm.get(0x17630120)==16
        rows.append({'case':'target callback publishes converted index','published_level':16})
        vm.put(0x17630130,9)
        msg=0x20040000
        vm.put(msg+28,0);vm.put(msg+20,4)
        assert vm.run(0x2000beb2,msg)==0
        assert vm.get(msg+28)==0 and vm.get(msg+32)==9 and vm.get(msg+20)==12
        rows.append({'case':'LEVEL_GET response uses clamped shared values','returned_level':9})
        vm=self.vm()
        vm.put(0x2001e1d8+20+5,29,1)
        vm.put(0x17630128,24);vm.put(0x17630138,17)
        assert vm.run(0x20006654,1)==17
        rows.append({'case':'LEVEL_GET selects second domain slots','returned_level':17})

    def static_and_mutation(self):
        image,ins=self.image,self.ins
        # Static cross-checks connect tested helpers to the protocol dispatch.
        assert 0x2000c146+2*image[0xd146+2] == 0x2000c15c
        assert 0x2000c28e+2*image[0xd28e+8] == 0x2000c2f4
        assert ins[0x2000c2f8][1:] == ('b.w','0x2000beb2')
        assert int.from_bytes(image[0x72b8:0x72bc],'little') == 0x20006685
        # Confirm representative incorrect interpretation is detected by the model.
        bad_ins=ins.copy()
        size,m,ops=bad_ins[0x20007abe]
        assert ops=='r0, [r0, #4]'
        bad_ins[0x20007abe]=(size,m,'r0, [r0, #2]')
        bad=PLMReplay(image,bad_ins);bad.request(20,12)
        assert bad.aggregate()['target']==12
        expected=model([(20,0,12)],[0]*11,63,0)
        assert bad.aggregate()!=expected
        return {'site':'0x20007abe','changed_operand':'read report field instead of base field',
                'reference_model_detected':True}


def main():
    p = argparse.ArgumentParser()
    p.add_argument('firmware',type=Path)
    p.add_argument('output',type=Path)
    a = p.parse_args()
    image = a.firmware.read_bytes()
    if hashlib.sha256(image).hexdigest() != IMAGE_SHA:
        raise SystemExit('Image identity mismatch: use the inspected PDP image')
    a.output.mkdir(parents=True,exist_ok=True)
    t = Trace(image,load(image,a.output))
    t.selection()
    t.notification_gate()
    t.llm_worker()
    t.window()
    t.rejections()
    t.level_get()
    mutation = t.static_and_mutation()
    rows = t.rows
    (a.output/'verification.json').write_text(json.dumps({
        'protocol_perf_level_get_dispatch':True,
        'target_callback_registration_pointer':True,
        'semantic_mutation_check':mutation},indent=2)+'\n')
    report={'image_sha256':IMAGE_SHA,'script_sha256':hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),'interpreter_sha256':hashlib.sha256(
        Path(__file__).with_name('pdp_window_trace.py').read_bytes()).hexdigest(),
        'scope':'Synthetic RAM; decoded request, aggregate, target and gate; captured external calls',
        'seed':SEED,'passed':len(rows),'rows':rows}
    (a.output/'replay.json').write_text(json.dumps(report,indent=2)+'\n')
    print('PASS_COUNT',len(rows))

if __name__=='__main__': main()
