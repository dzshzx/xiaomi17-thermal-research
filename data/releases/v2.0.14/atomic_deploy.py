#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""One-device audited directory exchange. Run in selected Linux via granted data mount.
prepare writes only slot+evidence; exchange publishes a verified complete tree;
rollback checks inode identities before reversing. Never starts/stops a process.
"""
from pathlib import Path,PurePosixPath
import os,ctypes,hashlib,json,zipfile,sys,stat,time
BASE=Path('/workspace/mounts/data');LIVE=BASE/'adb/modules/xiaomi17_charge_thermal'
SLOT=BASE/'adb/xtc-previous-v2014-20261012-1400'
OUT=BASE/'local/tmp/eta/release-v2014-20261012-1350'
ZIP=OUT/'online/xiaomi17_charge_thermal_v2.0.14.zip';CONF=BASE/'adb/xiaomi_charge_thermal/config.conf'
H=lambda b:hashlib.sha256(b).hexdigest()
def save(name,obj):
 p=OUT/name;t=p.with_name(p.name+'.tmp');t.write_text(json.dumps(obj,ensure_ascii=False,indent=2)+'\n');os.replace(t,p)
 fd=os.open(OUT,os.O_RDONLY|os.O_DIRECTORY);os.fsync(fd);os.close(fd)
def label(p):return os.getxattr(p,'security.selinux').decode().rstrip('\0')
def tree(root):
 assert root.is_dir() and not root.is_symlink() and not os.path.ismount(root),root
 entries={}
 for p in sorted(root.rglob('*')):
  st=p.lstat();rel=str(p.relative_to(root));assert stat.S_ISREG(st.st_mode) or stat.S_ISDIR(st.st_mode),rel
  entries[rel]={'kind':'dir' if p.is_dir() else 'file','mode':stat.S_IMODE(st.st_mode),'uid':st.st_uid,'gid':st.st_gid,'selinux':label(p)}
  if p.is_file():entries[rel]['sha256']=H(p.read_bytes())
 return entries
def identity(p):
 st=p.stat();return {'dev':st.st_dev,'inode':st.st_ino,'mode':stat.S_IMODE(st.st_mode),'uid':st.st_uid,'gid':st.st_gid,'selinux':label(p)}
def config_hash():return H(CONF.read_bytes())
def verify_online():
 provenance=json.loads((OUT/'online-provenance.json').read_text());assert provenance['ci_conclusion']=='success'
 assert provenance['tag']=='v2.0.14' and provenance['head_sha']=='5f5e7e46a9b3757bd3d2e24a7c0cd385c8074072'
 assert H(ZIP.read_bytes())==provenance['download_sha256']==provenance['checksum_sha256']
 assert provenance['asset_uploader']=='github-actions[bot]'
 with zipfile.ZipFile(ZIP) as z:
  assert z.testzip() is None;names=z.namelist();assert len(names)==437 and len(set(names))==437
  for n in names:
   p=PurePosixPath(n);assert not p.is_absolute() and '..' not in p.parts and not n.endswith('/')
   assert not stat.S_ISLNK(z.getinfo(n).external_attr>>16)
  runtime={n:z.read(n) for n in names if n!='customize.sh'}
  assert len(runtime)==436
  assert b'version=v2.0.14\n' in runtime['module.prop'] and b'versionCode=2014\n' in runtime['module.prop']
  assert H(runtime['run.sh'])=='f6562e70366a46d5b37ac7cdbf3e878df3cc7ba15df1100d92338a46fc34a494'
 return runtime

def fsync_tree(root):
 for p in sorted(root.rglob('*')):
  if p.is_file():
   with p.open('rb') as f:os.fsync(f.fileno())
 for p in [q for q in root.rglob('*') if q.is_dir()]+[root,root.parent]:
  fd=os.open(p,os.O_RDONLY|os.O_DIRECTORY);os.fsync(fd);os.close(fd)

def exchange():
 assert LIVE.stat().st_dev==SLOT.stat().st_dev
 libc=ctypes.CDLL(None,use_errno=True);f=libc.renameat2
 f.argtypes=[ctypes.c_int,ctypes.c_char_p,ctypes.c_int,ctypes.c_char_p,ctypes.c_uint];f.restype=ctypes.c_int
 rc=f(-100,os.fsencode(LIVE),-100,os.fsencode(SLOT),2)
 if rc:raise OSError(ctypes.get_errno(),os.strerror(ctypes.get_errno()))
 for p in [LIVE.parent,SLOT.parent]:
  fd=os.open(p,os.O_RDONLY|os.O_DIRECTORY);os.fsync(fd);os.close(fd)

act=sys.argv[1]
if act=='prepare':
 assert not (OUT/'prepared.json').exists(), 'already prepared; inspect before rerun'
 runtime=verify_online();old=tree(LIVE);stage=tree(SLOT);assert stage==old,'cp-a stage must match original including labels'
 assert {n for n,x in old.items() if x['kind']=='file'}==set(runtime),'unexpected live files; preserve and investigate'
 assert H((LIVE/'run.sh').read_bytes())==H(runtime['run.sh']),'approved logic changed'
 conf=CONF.read_bytes();(OUT/'config.pre-atomic').write_bytes(conf)
 for name,b in runtime.items():
  p=SLOT/name;assert p.is_file() and not p.is_symlink()
  with p.open('wb') as f:f.write(b);f.flush();os.fsync(f.fileno())
  os.chmod(p,0o755 if name.endswith('.sh') else 0o644)
 new=tree(SLOT);assert set(old)==set(new)
 for name,x in new.items():
  for field in ['mode','uid','gid','selinux','kind']:assert x[field]==old[name][field],(name,field)
  if x['kind']=='file':assert x['sha256']==H(runtime[name])
 diffs=[n for n in runtime if old[n]['sha256']!=new[n]['sha256']];assert diffs==['module.prop'],diffs
 assert tree(LIVE)==old and config_hash()==H(conf),'live changed while preparing'
 fsync_tree(SLOT)
 report={'old_id':identity(LIVE),'stage_id':identity(SLOT),'old_tree':old,'new_tree':new,'config_sha256':H(conf),'boot_id':Path('/proc/sys/kernel/random/boot_id').read_text().strip(),'runtime_files':436,'zip_sha256':H(ZIP.read_bytes()),'changed_files':diffs,'slot_android':'/data/adb/xtc-previous-v2014-20261012-1400','live_android':'/data/adb/modules/xiaomi17_charge_thermal','prepared_at_epoch':time.time()}
 assert report['old_id']['dev']==report['stage_id']['dev']
 save('prepared.json',report);print('PREPARED 436 verified files; only module.prop changed; metadata matched')
elif act in ['exchange','rollback']:
 report=json.loads((OUT/'prepared.json').read_text());forward=act=='exchange'
 wantlive=report['old_id' if forward else 'stage_id'];wantslot=report['stage_id' if forward else 'old_id']
 assert identity(LIVE)==wantlive and identity(SLOT)==wantslot,'inode guard: may already be exchanged; inspect, do not retry'
 assert config_hash()==report['config_sha256'],'config changed; stop'
 assert Path('/proc/sys/kernel/random/boot_id').read_text().strip()==report['boot_id']
 assert tree(LIVE)==report['old_tree' if forward else 'new_tree']
 assert tree(SLOT)==report['new_tree' if forward else 'old_tree']
 save(act+'-intent.json',{'live':identity(LIVE),'slot':identity(SLOT),'time':time.time()})
 exchange()
 assert identity(LIVE)==wantslot and identity(SLOT)==wantlive
 assert tree(LIVE)==report['new_tree' if forward else 'old_tree']
 assert tree(SLOT)==report['old_tree' if forward else 'new_tree']
 assert config_hash()==report['config_sha256']
 save(act+'-result.json',{'ok':True,'method':'renameat2 RENAME_EXCHANGE','live_after':identity(LIVE),'slot_after':identity(SLOT),'runtime_files_verified':436,'config_sha256':config_hash(),'boot_id':report['boot_id'],'time':time.time()})
 print(act.upper()+'_VERIFIED: directory inode identities reversed and both complete trees verified')
else:raise SystemExit('use prepare, exchange, or rollback')
