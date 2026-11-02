#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Read-only symptom detector for captured module samples; exit 1 means observed symptoms."""
import argparse, json, re, sys
p=argparse.ArgumentParser()
p.add_argument('log')
p.add_argument('--json-out')
a=p.parse_args()
text=open(a.log,encoding='utf-8',errors='replace').read()
samples=[]
for block in re.split(r'(?m)^=== sample=',text)[1:]:
    m=re.match(r'(\d+) time=([^\n]+) ===',block)
    if not m or 'battery_status=' not in block: continue
    vals=dict(re.findall(r'(?m)^([a-zA-Z0-9_]+)=(.*)$',block))
    vals['sample']=int(m[1]); vals['time']=m[2]
    vals['policies']={n: {'min':int(lo),'max':int(hi),'cur':int(cur)} for n,lo,hi,cur in re.findall(r'/policy([06]) min=(\d+) max=(\d+) cur=(\d+)',block)}
    vm=re.search(r'curr_max: effective=([^\n]+)',block)
    vals['effective_live']=vm[1] if vm else ''
    samples.append(vals)
cpu=[]; low=[]; recovered=[]
for s in samples:
    targets={k:int(v) for k,v in re.findall(r'p([06]):(\d+)',s.get('rt_desc',''))}
    if s.get('mode')=='ARMED' and s.get('rt_active')=='1':
        for n,d in s['policies'].items():
            if n in targets and d['max']<targets[n]:
                cpu.append({'sample':s['sample'],'time':s['time'],'policy':n,'target_khz':targets[n],'live_max_khz':d['max'],'module_state_max_khz':s.get('p'+n+'_max'),'cdev_state':s.get('cdev0' if n=='0' else 'cdev1'),'body_deci_c':s.get('body'),'battery_deci_c':s.get('batt')})
    try: cur=int(s.get('battery_current_now',''))
    except ValueError: continue
    item={'sample':s['sample'],'time':s['time'],'battery_current_ua':cur,'battery_deci_c':s.get('batt'),'effective_live':s.get('effective_live'),'ch_mode':s.get('ch_mode')}
    if s.get('usb')=='1' and s.get('ch_mode')=='bypass' and abs(cur)<1000000: low.append(item)
    if s.get('usb')=='1' and cur<=-7000000: recovered.append(item)
result={'signal':'OBSERVED' if cpu or low else 'NOT_OBSERVED','sample_count':len(samples),'first_time':samples[0]['time'] if samples else None,'last_time':samples[-1]['time'] if samples else None,'cpu_cap_below_target_count':len(cpu),'cpu_cap_below_target':cpu,'low_net_battery_current_count':len(low),'low_net_battery_current':low,'high_charging_current_count':len(recovered),'high_charging_current':recovered,'scope':'Sequential samples: read-back cap versus module target; battery current is net, not input power or causation.'}
if a.json_out:
    with open(a.json_out,'w',encoding='utf-8') as f: json.dump(result,f,ensure_ascii=False,indent=2); f.write('\n')
print(f"{result['signal']}: samples={len(samples)} interval={result['first_time']}..{result['last_time']}")
print(f"CPU cap below target: {len(cpu)} observations")
for row in cpu[-6:]: print(json.dumps(row,ensure_ascii=False))
print(f"Low net battery current with USB online and bypass: {len(low)}; <=-7A samples: {len(recovered)}")
for row in low[-3:]+recovered[-3:]: print(json.dumps(row,ensure_ascii=False))
sys.exit(1 if cpu or low else 0)
