from pathlib import Path
import csv,json,statistics,hashlib,subprocess
D=Path(__file__).parent;out={'candidate':json.loads((D/'candidate.json').read_text()),'scope':'Isolated full-loop replay excluding sleep/startup; hardware reads/writes use regular copies. No deployed effect or energy saving claimed.'}
rows=list(csv.reader((D/'full-grid.csv').open()));out['full_loop']={}
for v in ['full-baseline','full-candidate']:
 r=[x for x in rows if x[0]!='due' and x[1]==v]
 c=[(int(x[6])+int(x[7]))/100/int(x[2]) for x in r];w=[(float(x[5])-float(x[4]))/int(x[2]) for x in r]
 out['full_loop'][v]={'cpu_s':c,'wall_s':w,'median_cpu_s':statistics.median(c),'median_wall_s':statistics.median(w)}
for x in rows:
 if x[0]=='due':out['full_loop'][x[1]+'_due']={'wall_s':float(x[5])-float(x[4]),'cpu_s':(int(x[6])+int(x[7]))/100}
rows=list(csv.reader((D/'layer-grid-final.csv').open()));out['layer_steady']={}
for v in ['baseline','candidate']:
 r=[x for x in rows if x[1]==v];c=[(int(x[5])+int(x[6]))/100 for x in r];w=[float(x[4])-float(x[3]) for x in r]
 out['layer_steady'][v]={'cpu_s':c,'wall_s':w,'median_cpu_s':statistics.median(c),'median_wall_s':statistics.median(w)}
def state(v):return {k:val for line in (D/('full-'+v)/'data/state.txt').read_text().splitlines() for k,val in [line.split('=',1)] if k not in ['ts','ts_epoch']}
a,b=state('baseline'),state('candidate');assert a==b;out['state_fields_equal_excluding_timestamps']=len(a)
for x in ['full-grid.err','layer-grid-final.err']:assert not (D/x).read_text()
out['existing']=json.loads((D/'existing-summary.json').read_text())
out['checks']=(D/'check-status.txt').read_text().strip();assert out['checks']=='check=0 safety=0 tj=0 webui=0 deploy=0 overhead=0'
out['native']={n:(D/n).read_text().strip() for n in ['native-mksh3.log','native-ash3.log','values-mksh.log','values-ash.log','temp-mksh.log','temp-ash.log']};assert all('FAIL=0' in x for x in out['native'].values())
out['hashes']={n:hashlib.sha256((D/n).read_bytes()).hexdigest() for n in ['candidate.run.sh','full-baseline.sh','full-candidate.sh','layer-baseline.sh','layer-candidate.sh']}
assert out['candidate']['run_sha256']==out['hashes']['candidate.run.sh']
(D/'summary-final.json').write_text(json.dumps(out,ensure_ascii=False,indent=2));print(json.dumps(out,ensure_ascii=False,indent=2))
