#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Integration coverage matrix for the quickchg shadow-table lifecycle.

Enumerates, from the pinned quickchg/smart ELF text, every instruction that
touches the persistent alias slots D+3064/D+3080/D+3088, every work item, the
BAA writer reachability path and the vendor remove() behaviour, then binds each
access point to one cooperative-protocol obligation of charge_shadow_lifetime.
Static, bounded evidence only: no CFG/data-flow proof, no runtime probe, no
driver modification. adapter_status is reported as not_implemented for every row.
"""
import argparse,hashlib,json,re,subprocess
from pathlib import Path
from audit_charge_lifetime import PIN,SMART_PIN,elf_sections,parse_asm,anchor

ALIAS_SLOTS={3064:'gate_selected_subtable',3080:'parallel_slot_battery0',3088:'parallel_slot_battery1'}
# Entry-register interpretation per function: (register holding D, anchor address, op, arg).
BASE_ANCHORS={
 'mca_quick_charge_get_status':('x2',None,None,None),            # x2 is the driver argument; status has no prologue copy
 'mca_quick_charge_vfc_work':('x0',None,None,None),              # x0 is work pointer D+248; see work_items
 'mca_quick_charge_select_stage':('x19',0x60a8,'mov','x19, x0'),
 'mca_qc_quick_charge_regulation':('x21',0x652c,'mov','x21, x0'),
 'mca_quick_charge_regulation':('x19',0x6948,'mov','x19, x0'),
 'mca_quick_charge_can_tbat_do_charge':('x19',None,None,None),
 'mca_quick_get_parallel_volt_para':('x9',None,None,None),
 'mca_quick_charge_start_charging':('x19',0x97cc,'mov','x19, x0'),
}
# Expected access table. Any drift (new/missing/changed) fails the run.
EXPECTED=[
 ('mca_quick_charge_vfc_work',0x27a0,'ldr','w8, [x0, #3064]','not_alias_D+3064','x0 is the work pointer D+248, so this reads D+3312, not the alias slot; recorded to show the slot-offset collision was examined'),
 ('mca_quick_charge_get_status',0x3a4c,'ldr','x8, [x2, #3064]','reader','status reader of D+3064 (then count at +0 and +16 buffer)'),
 ('mca_quick_charge_select_stage',0x62d4,'ldr','x1, [x19, #3080]','reader','stage selection reads parallel slot 0'),
 ('mca_quick_charge_select_stage',0x630c,'ldr','x1, [x19, #3080]','reader','stage selection reads parallel slot 0'),
 ('mca_quick_charge_select_stage',0x635c,'ldr','x1, [x19, #3080]','reader','stage selection reads parallel slot 0'),
 ('mca_quick_charge_select_stage',0x63cc,'ldr','x1, [x19, #3088]','reader','stage selection reads parallel slot 1'),
 ('mca_quick_charge_select_stage',0x6404,'ldr','x1, [x19, #3088]','reader','stage selection reads parallel slot 1'),
 ('mca_quick_charge_select_stage',0x6454,'ldr','x1, [x19, #3088]','reader','stage selection reads parallel slot 1'),
 ('mca_qc_quick_charge_regulation',0x6538,'ldr','x8, [x0, #3064]','reader','QC regulation reads D+3064 before x21 copy is needed (x0 still D)'),
 ('mca_quick_charge_regulation',0x6958,'ldr','x9, [x0, #3064]','reader','regulation reads D+3064'),
 ('mca_quick_charge_regulation',0x6984,'ldr','x8, [x19, #3064]','reader','regulation reads D+3064'),
 ('mca_quick_charge_regulation',0x6a00,'ldr','x8, [x19, #3064]','reader','regulation reads D+3064'),
 ('mca_quick_charge_regulation',0x6e24,'ldr','x9, [x19, #3080]','reader','regulation reads parallel slot 0'),
 ('mca_quick_charge_regulation',0x6f30,'ldr','x9, [x19, #3088]','reader','regulation reads parallel slot 1'),
 ('mca_quick_charge_regulation',0x7044,'ldr','x9, [x19, #3064]','reader','regulation reads D+3064'),
 ('mca_quick_charge_can_tbat_do_charge',0x8638,'str','x10, [x19, #3064]','alias_store','gate stores the selected subtable address'),
 ('mca_quick_get_parallel_volt_para',0x8800,'str','x8, [x9, #3080]','alias_store','parallel selector stores row+48 into D+3080+8*index (x9=D+8*index)'),
 ('mca_quick_get_parallel_volt_para',0x8844,'str','x8, [x9, #3080]','alias_store','parallel selector stores row+24 into D+3080+8*index (x9=D+8*index)'),
 ('mca_quick_charge_start_charging',0x988c,'ldr','x8, [x19, #3064]','reader','start reads D+3064'),
 ('mca_quick_charge_start_charging',0x998c,'ldr','x8, [x19, #3064]','reader','start reads D+3064'),
]
WORK=[(40,0x1270,0x189c,'mca_quick_charge_monitor_work'),(144,0x12a4,0x2658,'mca_quick_charge_pps_ptf_work'),
      (248,0x12d8,0x2770,'mca_quick_charge_vfc_work'),(352,0x130c,0x2bb0,'mca_quick_charge_delay_enable_pmic_work'),
      (456,0x1340,0x2c2c,'mca_quick_charge_ovp_monitor_work')]
BAA_FN='strategy_quickchg_smartchg_update_baa_para';BAA_ADDR=0xacec
OPS_SYMBOL='g_quickchg_smartchg_if_ops'

def symbols(path):
    out=subprocess.check_output(['aarch64-linux-gnu-objdump','-t',str(path)],text=True);res={}
    for line in out.splitlines():
        m=re.match(r'^([0-9a-f]{16})\s+(\S+)\s+(\S+)\s+(\S+)\s+([0-9a-f]{16})\s+(\S+)$',line)
        if m:res[m[6]]={'address':int(m[1],16),'section':m[4],'size':int(m[5],16)}
    return res

def data_relocs(path):
    out=subprocess.check_output(['aarch64-linux-gnu-objdump','-r','-j','.data',str(path)],text=True);res=[]
    for line in out.splitlines():
        m=re.match(r'^([0-9a-f]{16})\s+(R_AARCH64_\S+)\s+(\S+)$',line)
        if m:res.append((int(m[1],16),m[2],m[3]))
    return res

def x0_intact_until(ins,addr):
    """Linear prologue check: no instruction before addr writes x0/w0 and no branch/call intervenes."""
    for i in ins:
        if i['address']>=addr:return True
        op=i['op'];args=re.split(r',\s*(?![^\[]*\])',i['arg'])
        if op in ('bl','blr','b','ret') or op.startswith('b.') or op in ('cbz','cbnz','tbz','tbnz'):return False
        if args and re.fullmatch('[xw]0',args[0]) and not op.startswith(('str','stp','stur','cmp','cmn','tst')):return False
        if op in ('ldp',) and len(args)>1 and re.fullmatch('[xw]0',args[1]):return False
    return False

def disassemble_pinned(driver,smart,out):
    dp=Path(driver);sp=Path(smart);db=dp.read_bytes();sb=sp.read_bytes()
    if hashlib.sha256(db).hexdigest()!=PIN:raise ValueError('quickchg identity mismatch')
    if hashlib.sha256(sb).hexdigest()!=SMART_PIN:raise ValueError('smart identity mismatch')
    if Path(out).exists():raise ValueError('output must be new')
    da=subprocess.check_output(['aarch64-linux-gnu-objdump','-dr',str(dp)],text=True)
    sa=subprocess.check_output(['aarch64-linux-gnu-objdump','-dr',str(sp)],text=True)
    items,by=parse_asm(da,elf_sections(db));sitems,sby=parse_asm(sa,elf_sections(sb))
    return dp,sp,items,by,sitems,sby

def check_alias_enumeration(items):
    """Exhaustive alias-slot instruction enumeration over the whole text section."""
    found=[]
    for i in items:
        m=re.search(r'\[(x\d+), #(\d+)\]',i['arg'])
        if m and int(m[2]) in ALIAS_SLOTS and i['section']=='.text':
            found.append((i['function'],i['address'],i['op'],i['arg']))
    expected_keys=[(f,a,o,g) for f,a,o,g,_,_ in EXPECTED]
    if sorted(found)!=sorted(expected_keys):
        raise ValueError(('alias slot access drift',sorted(set(found)^set(expected_keys))))

def base_anchor_table(by):
    base_anchors={}
    for fn,(reg,addr,op,arg) in BASE_ANCHORS.items():
        base_anchors[fn]={'driver_register':reg,'prologue_anchor':anchor(by,fn,addr,op,arg) if addr else None}
    return base_anchors

def base_is_driver_pointer(role,base,reg,ins,addr):
    if role=='not_alias_D+3064':return False
    if base==reg:return True
    if base=='x0':return x0_intact_until(ins,addr)
    return False

def access_rows(by):
    rows=[]
    for fn,addr,op,arg,role,note in EXPECTED:
        an=anchor(by,fn,addr,op,arg);slot=int(re.search(r'#(\d+)\]',arg)[1]);base=re.search(r'\[(x\d+)',arg)[1]
        reg=BASE_ANCHORS[fn][0]
        base_is_driver=base_is_driver_pointer(role,base,reg,by[fn],addr)
        if not base_is_driver and role!='not_alias_D+3064':raise ValueError(('base register interpretation failed',fn,hex(addr)))
        rows.append({**an,'slot':slot,'slot_name':ALIAS_SLOTS[slot],'base_register':base,'base_is_driver_pointer':base_is_driver,
                     'role':role,'note':note})
    return rows

def work_items(by):
    """Work items (same anchors as the audit)."""
    work=[]
    for base,store,fnaddress,fn in WORK:
        an=anchor(by,'mca_quick_charge_probe',store,'str',f'x8, [x19, #{base+24}]')
        prev=[i for i in by['mca_quick_charge_probe'] if store-24<=i['address']<store]
        if not any(r['target']=='.text+'+hex(fnaddress) for i in prev for r in i['relocations']):
            raise ValueError('callback relocation mismatch')
        work.append({'driver_offset':base,'callback':fn,'store':an})
    return work

def remove_behaviour(by):
    """Vendor remove(): direct call targets and whether any cancels/flushes work."""
    remove_calls=[]
    for i in by['mca_quick_charge_remove']:
        if i['op']=='bl':
            rel=[r['target'] for r in i['relocations'] if r['type']=='R_AARCH64_CALL26']
            remove_calls.append(rel[0] if rel else i['arg'])
    remove_cancels_work=any(c.startswith(('cancel_','flush_','destroy_workqueue')) for c in remove_calls)
    return remove_calls,remove_cancels_work

def baa_ops_slot(dp):
    qsym=symbols(dp)
    if qsym[BAA_FN]['address']!=BAA_ADDR:raise ValueError('BAA address drift')
    ops=qsym[OPS_SYMBOL];slots=[(off-ops['address'],t) for off,ty,t in data_relocs(dp)
                               if ops['address']<=off<ops['address']+ops['size'] and ty=='R_AARCH64_ABS64']
    baa_slot=[s for s,t in slots if t.startswith('.text+') and int(t[6:],16)==BAA_ADDR]
    if len(baa_slot)!=1:raise ValueError(('BAA ops slot',slots))
    return baa_slot[0]

def baa_slot_caller(fn,ins,k,baa_slot):
    """ldr of the BAA ops slot at ins[k]; dispatch when a blr of the loaded register follows within 16 instructions."""
    i=ins[k]
    m=re.fullmatch(r'(x\d+), \[(x\d+), #%d\]'%baa_slot,i['arg'])
    if not (i['op']=='ldr' and m):return None
    dest=m[1];blr=next((j for j in ins[k+1:k+16] if j['op']=='blr' and j['arg']==dest),None)
    return {'function':fn,'load':hex(i['address']),'blr':hex(blr['address']) if blr else None,
            'kind':'dispatch' if blr else 'null_check_load'}

def baa_indirect_callers(sby,baa_slot):
    callers=[]
    for fn,ins in sby.items():
        for k in range(len(ins)):
            caller=baa_slot_caller(fn,ins,k,baa_slot)
            if caller:callers.append(caller)
    return callers

def baa_reachability(dp,items,by,sby):
    """BAA writer reachability: .data relocation slot in ops table -> smart_charge indirect callers."""
    baa_slot=baa_ops_slot(dp)
    direct_bl=[i for i in items if i['op']=='bl' and (BAA_FN in i['arg'] or any(BAA_FN in r['target'] for r in i['relocations']))]
    callers=baa_indirect_callers(sby,baa_slot)
    dispatch=[c for c in callers if c['kind']=='dispatch']
    if len(dispatch)!=3 or {c['function'] for c in dispatch}!={'smart_charge_file_close'}:
        raise ValueError(('BAA caller shape drift',callers))
    baa={'function':BAA_FN,'address':hex(BAA_ADDR),'ops_symbol':OPS_SYMBOL,'ops_slot_offset':baa_slot,
         'direct_bl_in_quickchg':len(direct_bl),'indirect_callers_in_smart':callers,
         'writes':[anchor(by,BAA_FN,0xaffc,'str','x9, [x28, #16]'),anchor(by,BAA_FN,0xb004,'str','w8, [x28]')],
         'old_array_kfree':anchor(by,BAA_FN,0xb03c,'bl','0 <kfree>'),
         'caller_context':'smart_charge_file_close is a file-release callback; it reaches the writer only through the ops slot and is not synchronized with quickchg readers by any mutex call enumerated in audit.json'}
    return baa,dispatch

def obligation_matrix(fam,work,baa,remove_calls,remove_cancels_work):
    """Matrix rows: each access family -> protocol obligation -> model API -> adapter status."""
    matrix=[
     {'row':'admission_gate','access':fam('alias_store',3064),'obligation':'admission() checked before gate selection; alias D+3064 enrolled via alias_attach on the active epoch only','model_api':['admission','alias_attach'],'adapter_status':'not_implemented'},
     {'row':'parallel_selector','access':fam('alias_store',3080),'obligation':'both parallel slots enrolled as separate aliases D+3080/D+3088; rebind each to stock after confirmed stop','model_api':['alias_attach','alias_rebind_stock'],'adapter_status':'not_implemented'},
     {'row':'status_reader','access':fam('reader',3064,'mca_quick_charge_get_status'),'obligation':'reader_enter(alias) / reader_exit around the 3a4c-3a68 chain; grace blocked while pinned','model_api':['reader_enter','reader_exit','grace_ack'],'adapter_status':'not_implemented'},
     {'row':'start_reader','access':fam('reader',3064,'mca_quick_charge_start_charging'),'obligation':'reader pin across start; start after revoke must observe stock root','model_api':['reader_enter','reader_exit'],'adapter_status':'not_implemented'},
     {'row':'regulation_reader','access':fam('reader',None,'mca_quick_charge_regulation')+fam('reader',None,'mca_qc_quick_charge_regulation'),'obligation':'regulation and QC regulation pin D+3064 and both parallel slots per invocation (monitor worker context)','model_api':['reader_enter','reader_exit','worker_enter','worker_exit'],'adapter_status':'not_implemented'},
     {'row':'stage_reader','access':fam('reader',None,'mca_quick_charge_select_stage'),'obligation':'stage selection pins parallel slots; same drain rule as regulation','model_api':['reader_enter','reader_exit'],'adapter_status':'not_implemented'},
     {'row':'workers','access':work,'obligation':'five work items enrolled with worker_enter; stop cancels only D+248; VFC must not self-cancel; monitor re-queue must be drained explicitly','model_api':['worker_enter','worker_exit','stop_dispatch_context'],'adapter_status':'not_implemented'},
     {'row':'baa_writer','access':baa,'obligation':'writer_enter/writer_exit around affc-b03c; old-array kfree must wait for readers of the previous array; partial update on allocation failure must be modelled as fault','model_api':['writer_enter','writer_exit'],'adapter_status':'not_implemented'},
     {'row':'driver_remove','access':{'remove_calls':remove_calls,'remove_cancels_work':remove_cancels_work},'obligation':'vendor remove() does not cancel or flush work items; adapter must not rely on remove for worker drain; collect() blocked while workers remain','model_api':['worker_exit','collect'],'adapter_status':'not_implemented'},
     {'row':'slot_offset_collision','access':fam('not_alias_D+3064'),'obligation':'vfc_work 27a0 reads work pointer+3064 = D+3312, outside the alias set; excluded from reader obligations','model_api':[],'adapter_status':'not_applicable'},
    ]
    return matrix

def build(driver,smart,out):
    dp,sp,items,by,sitems,sby=disassemble_pinned(driver,smart,out)
    # 1. exhaustive alias-slot instruction enumeration over the whole text section
    check_alias_enumeration(items)
    base_anchors=base_anchor_table(by)
    rows=access_rows(by)
    # 2. work items (same anchors as the audit) and vendor remove behaviour
    work=work_items(by)
    stop_cancel=anchor(by,'mca_quick_charge_stop_charging',0x4edc,'add','x0, x19, #0xf8')
    remove_calls,remove_cancels_work=remove_behaviour(by)
    kfree=[{'function':i['function'],'address':hex(i['address'])} for i in items
           if i['op']=='bl' and any(r['target']=='kfree' for r in i['relocations'])]
    # 3. BAA writer reachability: .data relocation slot in ops table -> smart_charge indirect callers
    baa,dispatch=baa_reachability(dp,items,by,sby)
    # 4. matrix rows: each access family -> protocol obligation -> model API -> adapter status
    def fam(role,slot=None,fn=None):
        return [r for r in rows if r['role']==role and (slot is None or r['slot']==slot) and (fn is None or r['function']==fn)]
    matrix=obligation_matrix(fam,work,baa,remove_calls,remove_cancels_work)
    report={'scope':'Exhaustive #3064/#3080/#3088 instruction enumeration over pinned quickchg .text, verified byte-for-byte; work-item relocations; BAA reachability via .data relocation slot and smart_charge indirect blr. Linear base-register interpretation uses explicit prologue anchors; no CFG proof, no runtime observation, no adapter implemented.',
            'quickchg_sha256':PIN,'smart_sha256':SMART_PIN,'instruction_counts':{'quickchg':len(items),'smart':len(sitems)},
            'alias_slots':{str(k):v for k,v in ALIAS_SLOTS.items()},'base_anchors':base_anchors,'access_points':rows,
            'work_items':work,'stop_cancels':stop_cancel,'remove':{'calls':remove_calls,'cancels_work':remove_cancels_work},
            'kfree_sites':kfree,'baa':baa,'matrix':matrix,
            'counts':{'alias_access_points':len(rows),'reader_points':len(fam('reader')),'alias_stores':len(fam('alias_store')),
                      'work_items':len(work),'baa_indirect_dispatch_sites':len(dispatch),'matrix_rows':len(matrix),
                      'rows_not_implemented':sum(r['adapter_status']=='not_implemented' for r in matrix)},
            'limits':['Register interpretation is anchored at prologue copies; intervening clobbers between anchor and access are not proven absent by this tool.',
                      'Callers of readers (process_event, sysfs, notifier) are outside this enumeration.',
                      'BAA caller list covers ldr-from-ops-slot followed by blr within 16 instructions in smart_charge; other dispatch shapes would be missed.',
                      'No lock order, RCU or runtime behaviour is observed.']}
    o=Path(out);o.mkdir(parents=True)
    (o/'matrix.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n')
    print('INTEGRATION_MATRIX:',len(rows),'access points;',len(matrix),'rows;',report['counts']['rows_not_implemented'],'not_implemented; verified',len(items)+len(sitems),'instructions')
    return report

if __name__=='__main__':
    a=argparse.ArgumentParser();a.add_argument('driver');a.add_argument('smart_driver');a.add_argument('output');p=a.parse_args()
    build(p.driver,p.smart_driver,p.output)
