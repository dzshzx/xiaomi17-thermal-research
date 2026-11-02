#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Guarded cleanup of the two exact directories approved after the closeout report.
No service control, no repository cleanup, no wildcard deletion.
"""
from pathlib import Path
import os,stat,json,hashlib,subprocess,shutil,datetime,sys
R=Path('/workspace/repos/xiaomi17-thermal-research')
O=Path('/workspace/mounts/data/local/tmp/eta/neat-freak-20261012-v2014')
C=R/'data/knowledge-closeout/20261012-v2.0.14'
ROOTS=['/workspace/release-v2.0.14-20261012','/workspace/daemon-overhead-sandbox-20261012']
H=lambda p:hashlib.sha256(p.read_bytes()).hexdigest()
def now():return datetime.datetime.now(datetime.timezone(datetime.timedelta(hours=8))).isoformat()
def save(n,obj):
 p=O/n;t=p.with_suffix(p.suffix+'.tmp');t.write_text(json.dumps(obj,ensure_ascii=False,indent=2)+'\n');os.replace(t,p)
def git(*args):return subprocess.check_output(['git','-C',str(R),*args],text=True).strip()
def inventory(root,hash_files=True):
 st=root.lstat();assert stat.S_ISDIR(st.st_mode) and not root.is_symlink() and not os.path.ismount(root),root
 files=[];dirs=[];allocated=0;seen=set()
 for base,subdirs,leaves in os.walk(root,followlinks=False):
  for name in subdirs+leaves:
   p=Path(base)/name;s=p.lstat();assert not p.is_symlink(),('unexpected symlink',str(p))
   assert s.st_dev==st.st_dev and not os.path.ismount(p),('nested filesystem',str(p))
   assert stat.S_ISREG(s.st_mode) or stat.S_ISDIR(s.st_mode),('special entry',str(p))
   key=(s.st_dev,s.st_ino)
   if key not in seen:allocated+=s.st_blocks*512;seen.add(key)
   rel=str(p.relative_to(root))
   if p.is_file():files.append({'path':rel,'bytes':s.st_size,'sha256':H(p) if hash_files else ''})
   else:dirs.append(rel)
 return {'dev':st.st_dev,'inode':st.st_ino,'files':sorted(files,key=lambda x:x['path']),'directories':sorted(dirs),'allocated_bytes':allocated}
def hash_tree(inv):return hashlib.sha256(json.dumps(inv['files'],sort_keys=True).encode()).hexdigest()
def candidates():
 preview=json.loads((C/'cleanup-preview.json').read_text());assert [x['path'] for x in preview['candidates']]==ROOTS
 refs=json.loads((C/'cleanup-leaf-manifests.json').read_text());byname={Path(x['device_file']).name:x for x in refs};records=[]
 for item in preview['candidates']:
  p=Path(item['path']);key='candidate-'+p.name+'-files.json';ref=byname[key];mf=O/key
  assert H(mf)==ref['sha256'] and mf.stat().st_size==ref['bytes']
  inv=inventory(p);assert (inv['dev'],inv['inode'])==(item['root_dev'],item['root_inode'])
  expected=sorted(json.loads(mf.read_text()),key=lambda x:x['path']);assert inv['files']==expected,('tree changed since user preview',str(p))
  assert len(inv['files'])==item['files']
  records.append({'path':str(p),'dev':inv['dev'],'inode':inv['inode'],'files':len(inv['files']),'allocated_bytes':inv['allocated_bytes'],'files_digest':hash_tree(inv)})
 clone=Path(ROOTS[0]);assert not subprocess.check_output(['git','-C',str(clone),'status','--porcelain'],text=True).strip()
 commit=subprocess.check_output(['git','-C',str(clone),'rev-parse','HEAD'],text=True).strip();assert commit=='5f5e7e46a9b3757bd3d2e24a7c0cd385c8074072'
 subprocess.check_call(['git','-C',str(R),'merge-base','--is-ancestor',commit,'origin/main'])
 alias=Path(next(iter(preview['aliases_not_double_counted'].values())));s=Path(ROOTS[1]);assert (alias.stat().st_dev,alias.stat().st_ino)==(s.stat().st_dev,s.stat().st_ino)
 return preview,records,alias
act=sys.argv[1]
if act=='preflight':
 assert not (O/'cleanup-result.json').exists(),'outcome already exists: inspect instead of rerunning'
 pre,rows,alias=candidates();retained=[]
 for item in pre['retain']:
  p=Path(item['path']);inv=inventory(p);assert (inv['dev'],inv['inode'])==(item['root_dev'],item['root_inode']);retained.append({'path':str(p),'dev':inv['dev'],'inode':inv['inode'],'files':len(inv['files']),'files_digest':hash_tree(inv)})
 live=Path('/workspace/mounts/data/adb/modules/xiaomi17_charge_thermal');li=inventory(live);retained.append({'path':str(live),'dev':li['dev'],'inode':li['inode'],'files':len(li['files']),'files_digest':hash_tree(li)})
 config=Path('/workspace/mounts/data/adb/xiaomi_charge_thermal/config.conf');report={'time':now(),'status':'all exact preconditions passed','candidates':rows,'alias':str(alias),'retain':retained,'config_sha256':H(config),'run_sha256':H(live/'run.sh'),'head':git('rev-parse','HEAD'),'remote_head':git('rev-parse','origin/main')};save('cleanup-preflight.json',report);print(json.dumps({'status':report['status'],'candidates':rows,'retained_roots':len(retained)},indent=2))
elif act=='delete':
 assert not (O/'cleanup-result.json').exists(),'result exists; inspect state before retry'
 approval=json.loads((C/'approval.json').read_text());assert approval['authorized_actions']==['commit_push_knowledge_closeout','delete_two_listed_duplicate_directories'];assert approval['user_response']=='可以';assert approval['after_full_report'] is True
 pre=json.loads((O/'cleanup-preflight.json').read_text());_,current,alias=candidates();assert current==pre['candidates']
 assert not git('diff','--name-only') and not git('diff','--cached','--name-only'),'knowledge must be committed before deletion'
 assert git('rev-parse','HEAD')==git('rev-parse','origin/main'),'knowledge must be pushed before deletion'
 result={'started_at':now(),'authorization':'approval.json','knowledge_commit':git('rev-parse','HEAD'),'targets':[],'status':'in_progress'};save('cleanup-result.json',result)
 try:
  for item in current:
   p=Path(item['path']);st=p.lstat();assert (st.st_dev,st.st_ino)==(item['dev'],item['inode']);assert not p.is_symlink() and not os.path.ismount(p)
   # Narrow irreversible action: only exact two approved roots, after all guards passed.
   shutil.rmtree(p)
   assert not p.exists();result['targets'].append({**item,'deleted':True,'completed_at':now()});save('cleanup-result.json',result)
  assert not alias.exists();result['alias_absent']=str(alias)
  preserved=[]
  for item in pre['retain']:
   p=Path(item['path']);inv=inventory(p);assert (inv['dev'],inv['inode'])==(item['dev'],item['inode']);assert hash_tree(inv)==item['files_digest'],('retained tree changed',str(p));preserved.append({'path':str(p),'files':len(inv['files']),'unchanged':True})
  config=Path('/workspace/mounts/data/adb/xiaomi_charge_thermal/config.conf');assert H(config)==pre['config_sha256'];result.update(status='completed',finished_at=now(),retained_verified=preserved,config_sha256=H(config),allocated_bytes_of_removed_trees=sum(x['allocated_bytes'] for x in current),space_note='Allocation sum before deletion; actual filesystem free-space gain not isolated from concurrent device writes.',service_actions=0)
  save('cleanup-result.json',result);print(json.dumps(result,ensure_ascii=False,indent=2))
 except Exception as e:
  result.update(status='partial_or_verification_failed',error=str(e),finished_at=now());save('cleanup-result.json',result);raise
else:raise SystemExit('use preflight or delete')
