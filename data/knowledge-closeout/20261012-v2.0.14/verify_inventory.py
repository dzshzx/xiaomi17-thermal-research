from pathlib import Path
import json,hashlib,zipfile,subprocess,os,stat,collections
R=Path('/workspace/repos/xiaomi17-thermal-research');O=Path(__file__).parent;D=Path('/workspace/mounts/data');M=D/'adb/modules/xiaomi17_charge_thermal';P=D/'local/tmp/eta/release-v2014-20261012-1350';h=lambda p:hashlib.sha256(p.read_bytes()).hexdigest()
rel=json.loads((O/'release-live.json').read_text());ci=json.loads((O/'ci-live.json').read_text());assert rel['tag_name']=='v2.0.14' and not rel['draft'] and not rel['prerelease'];assert ci['conclusion']=='success' and ci['headSha']=='5f5e7e46a9b3757bd3d2e24a7c0cd385c8074072'
asset=next(x for x in rel['assets'] if x['name']=='xiaomi17_charge_thermal_v2.0.14.zip');Z=P/'online'/asset['name'];assert asset['digest']=='sha256:'+h(Z);assert h(Z)=='20bf52fabcdaf7d74e1d569e07f7b62cd237170c770eaa8e2b4404c77291c193'
with zipfile.ZipFile(Z) as z:
 assert z.testzip() is None;names=set(z.namelist())-{'customize.sh'};actual={str(x.relative_to(M)) for x in M.rglob('*') if x.is_file()};assert names==actual
 differences=[n for n in names if z.read(n)!=(M/n).read_bytes()];assert not differences
 for n in names:
  f=M/n;assert f.stat().st_uid==0 and f.stat().st_gid==0
  assert stat.S_IMODE(f.stat().st_mode)==(0o755 if n.endswith('.sh') else 0o644)
  assert os.getxattr(f,'security.selinux').rstrip(b'\x00')==b'u:object_r:system_file:s0'
 assert z.read('run.sh')==(R/'module/v2/run.sh').read_bytes()
 assert z.read('webroot/index.html')==(R/'module/v2/webroot/index.html').read_bytes()
conf=D/'adb/xiaomi_charge_thermal/config.conf';assert conf.read_bytes()==(P/'config.pre-atomic').read_bytes();count=0
for l in (M/'thermal-nogpu-nochg/manifest.txt').read_text().splitlines():
 n,s,out=l.split();assert h(Path('/workspace/mounts/odm/etc')/n)==s;assert h(M/'thermal-nogpu-nochg'/n)==out;assert h(D/'vendor/thermal/config'/n)==out;count+=1
prepared=json.loads((P/'prepared.json').read_text());B=D/'adb/xtc-previous-v2014-20261012-1400';assert M.stat().st_ino==prepared['stage_id']['inode'] and B.stat().st_ino==prepared['old_id']['inode']
for name,item in prepared['old_tree'].items():
 if item['kind']=='file':assert h(B/name)==item['sha256']
unrelated=json.loads((P/'unrelated-before.json').read_text());assert all(h(R/p)==v for p,v in unrelated.items())
# Audit integrity manifests but don't alter their evidence here.
issues=[];checked=0
for root in [R/'data/daemon-overhead',R/'data/releases/v2.0.14']:
 for manifest in root.rglob('SHA256SUMS'):
  for l in manifest.read_text().splitlines():
   sha,name=l.split(None,1);name=name.lstrip('* ');f=manifest.parent/name;checked+=1
   if not f.is_file() or h(f)!=sha:issues.append({'manifest':str(manifest.relative_to(R)),'path':name,'kind':'missing' if not f.is_file() else 'changed'})
report={'head':subprocess.check_output(['git','-C',str(R),'rev-parse','HEAD'],text=True).strip(),'tag':'v2.0.14','tag_commit':ci['headSha'],'ci_id':ci['databaseId'],'ci_success':True,'latest_asset_id':asset['id'],'asset_uploader':asset['uploader']['login'],'zip_sha256':h(Z),'runtime_verified_files':len(names),'live_layer_hash_matches':count*3,'config_sha256':h(conf),'pid':28612,'live_inode':M.stat().st_ino,'backup_inode':B.stat().st_ino,'unrelated_unchanged_files':len(unrelated),'integrity_manifest_entries_checked':checked,'integrity_manifest_mismatches':issues,'ui_scope':'WebUI bytes match release; ctl snapshot alive/version/state fresh. No new GUI save test in knowledge closeout.'}
(O/'live-verification.json').write_text(json.dumps(report,ensure_ascii=False,indent=2));print(json.dumps(report,ensure_ascii=False,indent=2))
# Compare the isolated sandbox to repo or retained input copies; unknown unique files prohibit deletion.
S=Path('/workspace/daemon-overhead-sandbox-20261012');matches=[];other=[]
for f in sorted(S.rglob('*')):
 if not f.is_file() or f.is_symlink():continue
 n=str(f.relative_to(S));v=h(f);dest=R/n
 if '__pycache__' in f.parts:matches.append({'path':n,'kind':'generated-cache'});continue
 if dest.is_file() and h(dest)==v:matches.append({'path':n,'kind':'exact-current'});continue
 candidates=[Path('/workspace/release-v2.0.14-20261012')/n,D/'local/tmp/eta/daemon-overhead-20261012-1218'/f.name]
 target=next((x for x in candidates if x.is_file() and h(x)==v),None)
 if target:matches.append({'path':n,'kind':'exact-retained-copy','copy':str(target)});continue
 old=None
 try:old=subprocess.check_output(['git','-C',str(R),'show','56060c0:'+n],stderr=subprocess.DEVNULL)
 except subprocess.CalledProcessError:pass
 if old is not None and hashlib.sha256(old).hexdigest()==v:matches.append({'path':n,'kind':'tracked-baseline-56060c0'})
 else:other.append({'path':n,'sha256':v,'bytes':f.stat().st_size})
(O/'sandbox-comparison.json').write_text(json.dumps({'root':str(S),'alias':str(D/'local/tmp/eta/daemon-overhead-sandbox-20261012'),'same_dev_inode':S.stat().st_ino==(D/'local/tmp/eta/daemon-overhead-sandbox-20261012').stat().st_ino,'matched':matches,'unique_unclassified':other},indent=2));print('SANDBOX',len(matches),'matched, unique',other)
