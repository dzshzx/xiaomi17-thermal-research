#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Pinned ELF static evidence collector. Linear conservative register tracking;
not a CFG/data-flow proof, caller coverage proof or runtime concurrency test.
"""
import argparse,hashlib,json,re,struct,subprocess
from pathlib import Path

PIN='5a6ecc2235540296c1adf1f2356e075f4797ca2f960d1ca1714a703e12911a18'
SMART_PIN='e3d1084fac9bb906b9463bf5769cde4b0aa23d8256232c48a2584eb734705f64'
FUNCTIONS=[
'mca_quick_charge_probe','mca_quick_charge_remove','mca_quick_charge_monitor_work',
'mca_quick_charge_vfc_work','mca_quick_charge_pps_ptf_work',
'mca_quick_charge_delay_enable_pmic_work','mca_quick_charge_ovp_monitor_work',
'mca_quick_charge_can_tbat_do_charge','mca_quick_get_parallel_volt_para',
'mca_quick_charge_start_charging','mca_quick_charge_stop_charging',
'mca_quick_charge_get_status','mca_quick_charge_select_stage',
'mca_quick_charge_regulation','mca_qc_quick_charge_regulation',
'mca_quick_charge_update_work_mode_para','strategy_quickchg_smartchg_update_baa_para']

# Explicit ABI assumptions traced to entry instructions/probe initialization.
SEEDS={name:{'x0':0} for name in FUNCTIONS}
SEEDS['mca_quick_charge_probe']={}
SEEDS['mca_quick_charge_remove']={}
SEEDS['mca_quick_charge_get_status']={'x2':0}
for name,offset in [('mca_quick_charge_monitor_work',40),('mca_quick_charge_pps_ptf_work',144),
                    ('mca_quick_charge_vfc_work',248),('mca_quick_charge_delay_enable_pmic_work',352),
                    ('mca_quick_charge_ovp_monitor_work',456)]:
    SEEDS[name]={'x0':offset}
WATCH_FIELDS={2328,2336,2344,2352,2360,2368,2716,2816,2840,2844,3064,3072,3080,3088,3096,3104,3136,3512}

def elf_sections(data):
    if data[:6]!=b'\x7fELF\x02\x01':raise ValueError('ELF64 little-endian only')
    off=struct.unpack_from('<Q',data,40)[0];es,n,si=struct.unpack_from('<HHH',data,58)
    if es!=64 or n>4096:raise ValueError('section table')
    ss=[struct.unpack_from('<IIQQQQIIQQ',data,off+i*es) for i in range(n)]
    names=data[ss[si][4]:ss[si][4]+ss[si][5]]
    return {names[s[0]:].split(b'\0',1)[0].decode():data[s[4]:s[4]+s[5]] for s in ss}

def parse_asm(text,sections):
    section=None;function=None;items=[];by={};instructions={}
    for line in text.splitlines():
        m=re.match(r'Disassembly of section (.+):',line)
        if m:section=m[1];continue
        m=re.match(r'^([0-9a-f]+) <([^>]+)>:',line)
        if m:function=m[2];by.setdefault(function,[]);continue
        m=re.match(r'\s*([0-9a-f]+):\s+([0-9a-f]{8})\s+(\S+)\s*(.*)',line)
        if m:
            address=int(m[1],16);b=bytes.fromhex(m[2])[::-1]
            if sections.get(section,b'')[address:address+4]!=b:raise ValueError('instruction/ELF byte mismatch')
            item={'section':section,'function':function,'address':address,'bytes':m[2],
                  'op':m[3],'arg':m[4].split('//')[0].strip(),'relocations':[],'line':line.strip()}
            items.append(item);by.setdefault(function,[]).append(item);instructions[(section,address)]=item
            continue
        m=re.match(r'\s*([0-9a-f]+):\s+(R_AARCH64_\S+)\s+(.+)',line)
        if m:
            item=instructions.get((section,int(m[1],16)))
            if item is not None:item['relocations'].append({'type':m[2],'target':m[3].strip()})
    return items,by

def offset(reg,regs):return regs.get(reg) if reg.startswith('x') else None

def call_target(i):
    rel=[r['target'] for r in i['relocations'] if r['type']=='R_AARCH64_CALL26']
    if rel:return rel[0]
    if i['op']=='bl':
        m=re.search(r'<([^>]+)>',i['arg']);return m[1] if m else i['arg']
    return 'indirect:'+i['arg']

def track_call(i,regs,calls):
    calls.append({'address':hex(i['address']),'target':call_target(i),
                  'x0_driver_offset':regs.get('x0'),'x2_driver_offset':regs.get('x2')})
    # AAPCS caller-saved destruction; no assumptions about callee return.
    for j in range(19):regs.pop('x'+str(j),None)

def track_mov(args,regs):
    value=offset(args[1],regs)
    if value is not None:regs[args[0]]=value
    else:regs.pop(args[0],None)

def track_add_sub(op,args,regs):
    base=offset(args[1],regs)
    if base is not None and re.fullmatch(r'#[0-9a-fx]+',args[2]):
        delta=int(args[2][1:],0);regs[args[0]]=base+(delta if op=='add' else -delta)
    else:regs.pop(args[0],None)

def track_memory_operand(i,op,mem,regs,events):
    m=re.fullmatch(r'\[(x\d+)(?:, #(0x[0-9a-f]+|\d+))?\](!?)',mem)
    if not (m and m[1] in regs):return
    addr=regs[m[1]]+int(m[2] or '0',0)
    events.append({'address':hex(i['address']),'driver_offset':addr,
                   'kind':'read' if op.startswith(('ld','ldu')) else 'write',
                   'instruction':i['line']})
    if m[3]:regs[m[1]]=addr

def track_memory(i,op,args,regs,events):
    mem=next((a for a in args if a.startswith('[')),None)
    if mem:track_memory_operand(i,op,mem,regs,events)
    if op.startswith(('ldr','ldur','ldp')):
        for dest in args[:2 if op=='ldp' else 1]:
            if re.fullmatch('[xw]\\d+',dest):regs.pop('x'+dest[1:],None)

def is_branch(op):
    return op=='b' or op.startswith('b.') or op in ('cbz','cbnz','tbz','tbnz')

def track_step(i,regs,events,calls):
    op,arg=i['op'],i['arg'];args=re.split(r',\s*(?![^\[]*\])',arg)
    if op in ('bl','blr'):
        track_call(i,regs,calls)
    elif op=='mov' and len(args)==2 and args[0].startswith('x'):
        track_mov(args,regs)
    elif op in ('add','sub') and len(args)==3 and args[0].startswith('x'):
        track_add_sub(op,args,regs)
    elif op.startswith(('ldr','str','ldur','stur','ldp','stp')):
        track_memory(i,op,args,regs,events)
    # Once a branch creates multiple paths, discard facts: linear scan is only
    # a hint extractor. New mov/add from still valid registers may rebuild facts.
    elif is_branch(op):
        regs.clear()
    elif args and re.fullmatch('[xw]\\d+',args[0]) and op not in ('cmp','cmn','tst','nop'):
        regs.pop('x'+args[0][1:],None)

def track(items,seed):
    regs=dict(seed);events=[];calls=[]
    for i in items:track_step(i,regs,events,calls)
    return calls,events

def anchor(by,fn,address,op,arg):
    hits=[i for i in by.get(fn,[]) if i['address']==address]
    if len(hits)!=1 or hits[0]['op']!=op or hits[0]['arg']!=arg:
        raise ValueError(('anchor mismatch',fn,hex(address),op,arg,hits))
    return {'function':fn,'address':hex(address),'op':op,'arg':arg,'machine_word':hits[0]['bytes']}

def load_pinned(driver,smart,out):
    """Pinned identities checked before objdump; returns (path, instructions, by function) per ELF."""
    dp=Path(driver);sp=Path(smart);db=dp.read_bytes();sb=sp.read_bytes()
    if hashlib.sha256(db).hexdigest()!=PIN:raise ValueError('quickchg identity mismatch')
    if hashlib.sha256(sb).hexdigest()!=SMART_PIN:raise ValueError('smart identity mismatch')
    if Path(out).exists():raise ValueError('output must be new')
    da=subprocess.check_output(['aarch64-linux-gnu-objdump','-dr',str(dp)],text=True)
    sa=subprocess.check_output(['aarch64-linux-gnu-objdump','-dr',str(sp)],text=True)
    items,by=parse_asm(da,elf_sections(db));sitems,sby=parse_asm(sa,elf_sections(sb))
    return (dp,items,by),(sp,sitems,sby)

def fixed_anchors(by):
    anchors=[]
    for fn,a,op,arg in [
      ('mca_quick_charge_monitor_work',0x18bc,'sub','x20, x0, #0x28'),
      ('mca_quick_charge_monitor_work',0x1ee4,'mov','x0, x20'),
      ('mca_quick_charge_stop_charging',0x4edc,'add','x0, x19, #0xf8'),
      ('mca_quick_charge_can_tbat_do_charge',0x8638,'str','x10, [x19, #3064]'),
      ('mca_quick_charge_can_tbat_do_charge',0x85e0,'ldr','w8, [x10, #24]!'),
      ('mca_quick_charge_can_tbat_do_charge',0x85c8,'ldr','w11, [x10, #48]!'),
      ('strategy_quickchg_smartchg_update_baa_para',0xaffc,'str','x9, [x28, #16]'),
      ('strategy_quickchg_smartchg_update_baa_para',0xb004,'str','w8, [x28]'),
      ('mca_quick_charge_get_status',0x3a4c,'ldr','x8, [x2, #3064]'),
      ('mca_quick_charge_get_status',0x3a60,'ldr','x8, [x8, #16]'),
      ('mca_quick_charge_start_charging',0x988c,'ldr','x8, [x19, #3064]'),
      ('mca_quick_charge_start_charging',0x98a0,'ldr','x8, [x8, #16]'),
      ('mca_quick_charge_regulation',0x6958,'ldr','x9, [x0, #3064]'),
      ('mca_quick_charge_regulation',0x696c,'ldr','x9, [x9, #16]'),
      ('mca_quick_get_parallel_volt_para',0x8800,'str','x8, [x9, #3080]'),
      ('mca_quick_get_parallel_volt_para',0x8844,'str','x8, [x9, #3080]'),
    ]:anchors.append(anchor(by,fn,a,op,arg))
    return anchors

def work_mappings(by):
    work=[]
    for base,store,fnaddress,fn in [(40,0x1270,0x189c,'mca_quick_charge_monitor_work'),
       (144,0x12a4,0x2658,'mca_quick_charge_pps_ptf_work'),
       (248,0x12d8,0x2770,'mca_quick_charge_vfc_work'),
       (352,0x130c,0x2bb0,'mca_quick_charge_delay_enable_pmic_work'),
       (456,0x1340,0x2c2c,'mca_quick_charge_ovp_monitor_work')]:
        an=anchor(by,'mca_quick_charge_probe',store,'str',f'x8, [x19, #{base+24}]')
        prev=[i for i in by['mca_quick_charge_probe'] if store-24<=i['address']<store]
        if not any(r['target']=='.text+'+hex(fnaddress) for i in prev for r in i['relocations']):
            raise ValueError('callback relocation mismatch')
        work.append({'driver_offset':base,'callback':fn,'callback_section_address':hex(fnaddress),
                     'function_pointer_offset':base+24,'store':an})
    return work

def selected_functions(by):
    results={}
    for name in FUNCTIONS:
        if name not in by:continue
        calls,events=track(by[name],SEEDS[name])
        results[name]={'linear_hint_seed':SEEDS[name],
            'calls':calls,'driver_access_hints':[e for e in events if e['driver_offset'] in WATCH_FIELDS],
            'direct_mutex_call_count':sum(c['target'] in ('mutex_lock','mutex_unlock') for c in calls)}
    return results

def direct_calls(by):
    allcalls=[];allmutex=[]
    for fn,ins in by.items():
        calls,_=track(ins,SEEDS.get(fn,{}))
        for c in calls:
            if c['target'].split('+')[0] in FUNCTIONS:
                allcalls.append({'source':fn,**c})
            if c['target'] in ('mutex_lock','mutex_unlock'):allmutex.append({'source':fn,**c})
    return allcalls,allmutex

def write_evidence(out,report,dp,by,sp,sby):
    output=Path(out);output.mkdir(parents=True)
    (output/'audit.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n')
    for fn in FUNCTIONS:
        if fn not in by:continue
        asm=subprocess.check_output(['aarch64-linux-gnu-objdump','-dr','--disassemble='+fn,str(dp)],text=True)
        (output/(fn+'.asm.txt')).write_text(asm)
    for fn in ['smart_charge_file_open','smart_charge_file_close','smart_charge_ioctl','smart_charge_mmap']:
        if fn in sby:
            asm=subprocess.check_output(['aarch64-linux-gnu-objdump','-dr','--disassemble='+fn,str(sp)],text=True)
            (output/(fn+'.asm.txt')).write_text(asm)

def audit(driver,smart,out):
    (dp,items,by),(sp,sitems,sby)=load_pinned(driver,smart,out)
    anchors=fixed_anchors(by);work=work_mappings(by)
    results=selected_functions(by);allcalls,allmutex=direct_calls(by)
    # Direct caller graph and fixed anchors supplement conservative hints, not replace CFG.
    report={'scope':'Pinned full quickchg/smart ELF text verified against objdump bytes; explicit anchors and callback relocations. Linear D-offset hints discard state at branches. No complete alias/CFG/concurrency proof.',
      'quickchg_sha256':PIN,'smart_sha256':SMART_PIN,'instruction_counts':{'quickchg':len(items),'smart':len(sitems)},
      'work_items':work,'stop_cancelled_work_driver_offset':248,
      'monitor_work_driver_offset':40,'stop_self_cancel_for_existing_monitor':False,
      'gate_retained_alias_driver_offset':3064,'parallel_retained_alias_driver_offsets':[3080,3088],
      'root_pointer_swap_alone_is_lifetime_solution':False,
      'direct_calls_into_selected_functions':allcalls,'quickchg_direct_mutex_calls':allmutex,
      'selected_functions':results,'anchors':anchors,
      'limits':['D-offset seeds are explicit ABI interpretations, not runtime structure reads.','No mutex calls in selected reader/updater does not prove callers or other synchronization are absent.','Every indirect call and untracked data-flow remains outside completeness claims.','No live race/UAF/deadlock observed or injected.']}
    write_evidence(out,report,dp,by,sp,sby)
    print('ACCESS_AUDIT:',len(anchors),'anchors;',len(work),'work mappings; verified',len(items)+len(sitems),'instructions')
    return report

if __name__=='__main__':
    a=argparse.ArgumentParser();a.add_argument('driver');a.add_argument('smart_driver');a.add_argument('output');p=a.parse_args()
    audit(p.driver,p.smart_driver,p.output)
