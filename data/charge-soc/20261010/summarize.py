from pathlib import Path
import csv, re, json, statistics as S, hashlib, shutil, struct
repo = Path('/workspace/repos/xiaomi17-thermal-research')
base = Path('/workspace/mounts/data/local/tmp/thermal_work')
roots = [base/'charge-soc-20261010-2027', base/'charge-soc-20261010-2030']
out = repo/'data/charge-soc/20261010'
out.mkdir(parents=True, exist_ok=True)
logs = {}
for root in roots:
    for name in ['dmesg.start.log', 'dmesg.end.log']:
        p = root/name
        if p.exists():
            for line in p.read_text().splitlines():
                m = re.match(r'\[\s*([\d.]+)\]', line)
                if m: logs[(float(m[1]), line.split('] ', 1)[-1])] = line
lines = [v for k,v in sorted(logs.items())]
(out/'charge-kernel.log').write_text('\n'.join(lines)+'\n')
fg, reg = [], []
for line in lines:
    tm = re.search(r'\[(\d\d:\d\d:\d\d):(\d+)-E\]', line)
    if not tm: continue
    wall = tm[1]+'.'+tm[2]
    m = re.search(r'UISOC:(\d+) CURRENT:(-?\d+) RSOC:(\d+) VOLTAGE:(\d+) TEMP:(\d+)', line)
    if m:
        soc,cur,rsoc,volt,temp = map(int,m.groups())
        fg.append(dict(time=wall,soc=soc,rsoc=rsoc,current_uA=cur,voltage_mV=volt,temp_dC=temp,battery_net_W=-cur*volt/1e9))
    m = re.search(r'cur_stage\[(\d+)\].*?vbat: (\d+)/(\d+).*?final_vstep: (-?\d+)', line)
    if m: reg.append(dict(time=wall,stage=int(m[1]),target_mV=int(m[2]),actual_mV=int(m[3]),vstep_mV=int(m[4])))
for name, rows in [('fg.csv',fg),('regulation.csv',reg)]:
    with (out/name).open('w',newline='') as f:
        w=csv.DictWriter(f,fieldnames=list(rows[0])); w.writeheader(); w.writerows(rows)
samples=[]
for root in roots:
    with (root/'samples.csv').open() as f:
        r=csv.reader(f); header=next(r)
        for row in r:
            if len(row)==len(header)+1: row=[row[0]+'.'+row[1]]+row[2:]
            assert len(row)==len(header)
            samples.append(dict(zip(header,row)))
with (out/'samples.csv').open('w',newline='') as f:
    w=csv.DictWriter(f,fieldnames=header); w.writeheader(); w.writerows(samples)
groups=[]
for soc in sorted({r['soc'] for r in fg}):
    rows=[r for r in fg if r['soc']==soc]
    groups.append(dict(soc=soc,n=len(rows),time_start=rows[0]['time'],time_end=rows[-1]['time'],median_current_A=-S.median(r['current_uA'] for r in rows)/1e6,median_battery_net_W=S.median(r['battery_net_W'] for r in rows),temp_C_range=[min(r['temp_dC'] for r in rows)/10,max(r['temp_dC'] for r in rows)/10],rsoc_range=[min(r['rsoc'] for r in rows),max(r['rsoc'] for r in rows)]))
dt={}
for n in ['max_vbat','max_vbat_threshold','qc_taper_soc_thr','drop_fv_cycle','drop_fv_value']:
    b=(roots[1]/'dt'/n).read_bytes(); dt[n]=list(struct.unpack('>'+str(len(b)//4)+'I',b))
for n in ['batt_para_atl','ffc_para_40_48','normal_para_40_48','drop_fcc_para']:
    vals=(roots[1]/'dt'/n).read_bytes().rstrip(b'\0').decode().split('\0'); count=9 if n=='batt_para_atl' else 2 if n=='drop_fcc_para' else 3
    dt[n]=[vals[i:i+count] for i in range(0,len(vals),count)]
summary=dict(source_roots=[str(p) for p in roots],note='First capture timed out after 10s: two sysfs rows retained. Second bounded capture completed. Kernel ring logs are read-only retrospective snapshots; no 79-to-80 crossing captured. Sysfs fields are sequential, not atomic. Timestamp decimal commas normalized in exported CSV.',fg_count=len(fg),regulation_count=len(reg),sysfs_count=len(samples),soc_summary=groups,dt=dt,voltage_targets=sorted({r['target_mV'] for r in reg}),stages=sorted({r['stage'] for r in reg}),module_config_unchanged=hashlib.sha256((roots[1]/'config.start').read_bytes()).hexdigest() in (roots[1]/'config.end.sha256').read_text())
(out/'summary.json').write_text(json.dumps(summary,ensure_ascii=False,indent=2)+'\n')
for name in ['config.start','state.start','state.end','details.log','start.txt','end.txt','config.end.sha256','transition-full.log']:
    shutil.copyfile(roots[1]/name,out/name)
shutil.copyfile('/workspace/mounts/data/local/tmp/eta/charge_soc_readonly_20261010.sh',out/'capture.sh')
shutil.copyfile(__file__,out/'summarize.py')
print(json.dumps(summary,ensure_ascii=False,indent=2))
