from pathlib import Path
import json,hashlib,os,subprocess,collections
O=Path(__file__).parent;R=Path('/workspace/repos/xiaomi17-thermal-research');D=Path('/workspace/mounts/data');H=lambda p:hashlib.sha256(p.read_bytes()).hexdigest()
def size(p):
 files=0;data=0;allocated=0;seen=set();links=[]
 for base,dirs,fs in os.walk(p,followlinks=False):
  for n in fs+dirs:
   f=Path(base)/n;st=f.lstat()
   if f.is_symlink():links.append(str(f));continue
   k=(st.st_dev,st.st_ino)
   if k in seen:continue
   seen.add(k);allocated+=st.st_blocks*512
   if f.is_file():files+=1;data+=st.st_size
 return {'files':files,'logical_bytes':data,'allocated_bytes':allocated,'symlinks':links,'root_dev':p.stat().st_dev,'root_inode':p.stat().st_ino}
clone=Path('/workspace/release-v2.0.14-20261012');sandbox=Path('/workspace/daemon-overhead-sandbox-20261012');comparison=json.loads((O/'sandbox-comparison.json').read_text());assert not comparison['unique_unclassified']
assert not subprocess.check_output(['git','-C',str(clone),'status','--porcelain'],text=True).strip()
clonehead=subprocess.check_output(['git','-C',str(clone),'rev-parse','HEAD'],text=True).strip();assert clonehead=='5f5e7e46a9b3757bd3d2e24a7c0cd385c8074072';subprocess.check_call(['git','-C',str(R),'merge-base','--is-ancestor',clonehead,'origin/main'])
ignored=subprocess.check_output(['git','-C',str(clone),'ls-files','--others','--ignored','--exclude-standard'],text=True).splitlines();uncovered=[]
for n in ignored:
 f=clone/n
 if '__pycache__' in f.parts:continue
 other=R/n
 if other.is_file() and H(other)==H(f):continue
 if f.name.endswith('.sha256') and (f.parent/f.name[:-7]).is_file():
  assert f.read_text().split()[0]==H(f.parent/f.name[:-7]);continue
 uncovered.append(n)
assert not uncovered,uncovered
candidates=[]
for p,why in [(clone,'Clean clone at published commit; no unique commits/changes; build output duplicates retained official package.'),(sandbox,'616 files match current repo, retained copies or tracked baseline; remaining entries are generated Python caches.')]:
 st=size(p);candidates.append({'path':str(p),'classification':'candidate-after-explicit-post-report-approval','reason':why,**st})
 aliases={str(sandbox):str(D/'local/tmp/eta/daemon-overhead-sandbox-20261012')}
 # full leaf manifest guards the exact trees; not a deletion instruction
 files=[]
 for f in sorted(p.rglob('*')):
  if f.is_file() and not f.is_symlink():files.append({'path':str(f.relative_to(p)),'bytes':f.stat().st_size,'sha256':H(f)})
 (O/('candidate-'+p.name+'-files.json')).write_text(json.dumps(files,indent=2))
keep=[]
items=[('daemon-overhead-20261012-1153','First sensor snapshots, baseline/prototype inputs and traces'),('daemon-overhead-20261012-1218','Generated cases include unique historical failures and full-input snapshots; conservative retention until separately archived/reproven'),('daemon-overhead-deploy-20261012-1325','Original deployment/configuration and CPU/state samples'),('power-analysis-20261012-1123','Private Scene database snapshots and original power data; no outward copies'),('release-v2014-20261012-1350','Online provenance, full pre/post directory manifests and exchange scripts'),('module-backup-20261012-132859','Rollback to previous official v2.0.13')]
for n,reason in items:
 p=D/'local/tmp/eta'/n;keep.append({'path':str(p),'classification':'retain','reason':reason,**size(p)})
for p,reason in [(D/'adb/xtc-previous-v2014-20261012-1400','Immediate atomic rollback directory (old candidate)'),(R/'data/charge-soc','26 untracked research files with unique unintegrated work')]:keep.append({'path':str(p),'classification':'retain','reason':reason,**size(p)})
result={'scope':'Only current power/module release session, not workspace-wide cleanup','action':'preview-only; nothing deleted, moved, stopped or renamed','approval':'pending user approval after full report','candidates':candidates,'aliases_not_double_counted':aliases,'candidate_allocated_bytes_total':sum(x['allocated_bytes'] for x in candidates),'retain':keep,'other_projects':'out-of-scope','original_firmware':'out-of-scope, retain'}
(O/'cleanup-preview.json').write_text(json.dumps(result,ensure_ascii=False,indent=2));print(json.dumps({k:v for k,v in result.items() if k not in ['retain']},ensure_ascii=False,indent=2));print('retained categories',len(keep))
