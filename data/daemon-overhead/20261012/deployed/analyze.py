from pathlib import Path
import csv,statistics,json,re,os
O=Path(__file__).parent
out={'cpu_units':'CLK_TCK=100; own+waited/reaped child time; 100% means one fully occupied core, not total-device power','runs':{}}
for tag in ['before','after','extended']:
 p=O/(tag+'.tsv')
 if not p.exists():continue
 rows=list(csv.DictReader(p.open(),delimiter='\t'))
 if len(rows)<2:continue
 assert len({x['pid'] for x in rows})==1
 assert len({x['start_ticks'] for x in rows})==1
 a,b=rows[0],rows[-1];duration=float(b['uptime_s'])-float(a['uptime_s'])
 own=(int(b['self_ticks'])-int(a['self_ticks']))/100;child=(int(b['reaped_ticks'])-int(a['reaped_ticks']))/100
 timestamps=[]
 for x in rows:
  e=int(x['state_epoch'])
  if not timestamps or e!=timestamps[-1]:timestamps.append(e)
 gaps=[b-a for a,b in zip(timestamps,timestamps[1:])]
 t=[float(x['uptime_s']) for x in rows];volts=[float(x['voltage_uv'])/1e6 for x in rows];power=[float(x['current_ua'])*v/1e6 for x,v in zip(rows,volts)]
 integ=sum((a+b)/2*(y-x) for a,b,x,y in zip(power,power[1:],t,t[1:]))
 q=(int(rows[0]['charge_uah'])-int(rows[-1]['charge_uah']))/1000
 sub=[]
 for i in range(0,len(rows)-5,5):
  x,y=rows[i],rows[i+5];dt=float(y['uptime_s'])-float(x['uptime_s']);c=sum(int(y[k])-int(x[k]) for k in ['self_ticks','reaped_ticks'])/100;sub.append(100*c/dt)
 r={'pid':a['pid'],'samples':len(rows),'duration_s':duration,'own_cpu_s':own,'reaped_cpu_s':child,'cpu_percent_one_core':100*(own+child)/duration,'cpu_percent_eight_core_capacity':100*(own+child)/duration/8,'subwindow_percent_one_core':sub,'distinct_state_updates':len(timestamps),'state_gaps_s':gaps,'max_state_gap_s':max(gaps,default=0),'mode_values':sorted({x['mode'] for x in rows}),'layer_values':sorted({x['layer']+'/'+x['layer_set'] for x in rows}),'tj_states':sorted({x['tj_state'] for x in rows}),'trip_bad_values':sorted({x['trip_bad'] for x in rows}),'state_conf_shas':sorted({x['state_conf_sha'] for x in rows}),'max_freq_pairs':sorted({(x['p0_max'],x['p6_max']) for x in rows}),'batt_start_end_deciC':[a['batt_deciC'],b['batt_deciC']],'tj_max_range_mC':[min(int(x['tj_max']) for x in rows),max(int(x['tj_max']) for x in rows)],'usb_values':sorted({x['usb'] for x in rows}),'mean_IV_W':integ/duration,'charge_counter_delta_mAh':q,'counter_equiv_mean_W':q*3600/duration*statistics.mean(volts)/1000}
 for f in ['start','end']:
  p=O/(tag+'-power-'+f+'.txt')
  if p.exists():r['power_'+f]=[l.strip() for l in p.read_text().splitlines() if any(v in l for v in ['mWakefulness=','mLastWakeTime=','mLastSleepTime=','PARTIAL_WAKE_LOCK'])]
 out['runs'][tag]=r
 print(tag, 'duration',round(duration,2),'cpu',round(r['cpu_percent_one_core'],3),'own+child',own,child,'state_gap',r['max_state_gap_s'],'freq',r['max_freq_pairs'],'IV',round(r['mean_IV_W'],3),'counter',round(r['counter_equiv_mean_W'],3))
if 'before' in out['runs'] and 'after' in out['runs']:
 out['before_after_cpu_reduction_fraction']=1-out['runs']['after']['cpu_percent_one_core']/out['runs']['before']['cpu_percent_one_core'];print('CPU reduction',out['before_after_cpu_reduction_fraction'])
(O/'summary.json').write_text(json.dumps(out,ensure_ascii=False,indent=2))
