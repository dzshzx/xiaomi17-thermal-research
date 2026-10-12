from pathlib import Path
import csv,re,collections,statistics,json,hashlib,difflib
D=Path(__file__).parent
out={}
for file,key in [('grid.csv','fixture'),('live-grid.csv','live_reads')]:
 rows=list(csv.DictReader((D/file).open()));out[key]={}
 for sec in sorted({x['section'] for x in rows}):
  out[key][sec]={}
  for var in sorted({x['variant'] for x in rows if x['section']==sec}):
   r=[x for x in rows if x['section']==sec and x['variant']==var]
   c=[(float(x['self_ticks'])+float(x['child_ticks']))/100/int(x['n']) for x in r]
   w=[(float(x['end'])-float(x['start']))/int(x['n']) for x in r]
   out[key][sec][var]={'repetitions':len(r),'cpu_s_per_replay':c,'wall_s_per_replay':w,'median_cpu_s':statistics.median(c),'median_wall_s':statistics.median(w)}
 for sec,d in out[key].items():
  if 'baseline' in d and 'combined' in d and d['baseline']['median_cpu_s']:
   d['median_cpu_reduction_fraction']=1-d['combined']['median_cpu_s']/d['baseline']['median_cpu_s']
for name in ['baseline','combined']:
 s=(D/(name+'-process.trace')).read_text();ex=collections.Counter(re.findall(r'execve\("([^"]+)"',s))
 out[name+'_trace']={'executables':dict(ex),'clone_calls':len(re.findall(r'clone\(',s)),'cat_tr_exec_calls':sum(ex[x] for x in ex if x.endswith('/cat') or x.endswith('/tr'))}
assert out['baseline_trace']['cat_tr_exec_calls']==67
assert out['combined_trace']['cat_tr_exec_calls']==0
for sec in ['cpu','temps','tjmax','combined']:
 assert (D/f'result-baseline-{sec}.txt').read_bytes()==(D/f'result-combined-{sec}.txt').read_bytes()
for name in ['mksh','ash']:assert (D/f'differential-{name}.log').read_text().strip()=='DIFFERENTIAL PASS=45 FAIL=0'
l=(D/'layer-bench.csv').read_text().strip().split(',');out['layer_idempotent_recheck']={'wall_s':float(l[2])-float(l[1]),'cpu_s':(int(l[3])+int(l[4]))/100,'state':l[5],'set':l[6],'files':105,'runs':1}
assert l[5:]==['active','nogpu-nochg'];assert not (D/'layer-bench.err').read_text()
R=Path('/workspace/repos/xiaomi17-thermal-research');S=Path('/workspace/daemon-overhead-sandbox-20261012')
out['hashes']={n:hashlib.sha256((D/n).read_bytes()).hexdigest() for n in ['baseline.run.sh','combined.run.sh','baseline.funcs.sh','combined.funcs.sh','bench.sh']}
assert (D/'combined.run.sh').read_bytes()==(S/'module/v2/run.sh').read_bytes()
# Current native source and fetched main differ in comments only for the sampled functions.
a=(Path('/workspace/mounts/data/adb/modules/xiaomi17_charge_thermal/run.sh')).read_text();b=(R/'module/v2/run.sh').read_text()
for n in ['read_temp','calc_body','tj_max','tj_cpu_max']:
 pat=r'^'+n+r'\(\).*?^}\n';assert re.search(pat,a,re.M|re.S)[0]==re.search(pat,b,re.M|re.S)[0]
out['sampled_functions_match_deployed']=True
out['scope']='Partial read-path replay, not entire daemon and not watts. Native mksh, CLK_TCK=100, no frequency pinning; order reversed in middle repetition; time quantization matters for short tasks.'
(D/'summary.json').write_text(json.dumps(out,indent=2))
patch=''.join(difflib.unified_diff((D/'baseline.run.sh').read_text().splitlines(True),(D/'combined.run.sh').read_text().splitlines(True),fromfile='a/module/v2/run.sh',tofile='b/module/v2/run.sh'))
(D/'read-path-prototype.patch').write_text(patch)
print('GATES PASS: baseline detects 67 cat/tr launches, prototype 0; four outputs equal; two native shells 45/45; sandbox identity matches.')
print('FIXTURE',out['fixture']['combined']);print('LIVE',out['live_reads']['combined']);print('LAYER',out['layer_idempotent_recheck'])
