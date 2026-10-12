from pathlib import Path
import os,json,subprocess,datetime,hashlib
R=Path('/workspace/repos/xiaomi17-thermal-research');O=Path(__file__).parent
skip={'.git','node_modules','.next','dist','build','.venv','venv','__pycache__','target','vendor','.turbo','.cache'}
md=[];links=[];rules=[];allfiles=[]
for base,ds,fs in os.walk(R,followlinks=False):
 ds[:]=[d for d in ds if d not in skip]
 for n in ds+fs:
  p=Path(base)/n
  if p.is_symlink():links.append({'path':str(p.relative_to(R)),'target':os.readlink(p),'exists':p.exists()})
 for n in fs:
  p=Path(base)/n
  if p.is_symlink():continue
  st=p.stat();rel=str(p.relative_to(R));allfiles.append({'path':rel,'bytes':st.st_size})
  if p.suffix in ['.md','.mdx']:
   raw=p.read_bytes();md.append({'path':rel,'bytes':len(raw),'lines':len(raw.splitlines()),'chars':len(raw.decode('utf-8'))})
  if n in ['AGENTS.md','CLAUDE.md','AGENTS.override.md','CLAUDE.local.md']:rules.append(rel)
def git(*args):return subprocess.check_output(['git','-C',str(R),*args],text=True).strip()
parents=[]
for root in [Path('/'),Path('/workspace'),Path('/workspace/repos'),R,Path('/root/.claude'),Path('/root/.codex')]:
 for name in ['AGENTS.override.md','AGENTS.md','CLAUDE.md','CLAUDE.local.md','.claude/CLAUDE.md']:
  p=root/name
  if p.exists() or p.is_symlink():parents.append(str(p))
result={'project':str(R),'platform':'Eta Android with selected Debian; developer-provided memory_get/memory_write control plane','rule_chain_candidates':parents,'project_rules':rules,'rule_source_policy':'AGENTS.md and CLAUDE.md independently complete, same project constraints; no symlink/import promised','root_entries':sorted(p.name for p in R.iterdir()),'head':git('rev-parse','HEAD'),'remote_main':git('rev-parse','origin/main'),'status':git('status','--short'),'worktrees':git('worktree','list','--porcelain'),'markdown':sorted(md,key=lambda x:x['path']),'symlinks':links,'file_count_excluding_deps_git':len(allfiles),'all_files':allfiles}
(O/'inventory-before.json').write_text(json.dumps(result,ensure_ascii=False,indent=2));(O/'markdown-inventory.tsv').write_text('path\tbytes\tlines\tchars\n'+''.join(f"{x['path']}\t{x['bytes']}\t{x['lines']}\t{x['chars']}\n" for x in sorted(md,key=lambda x:x['path'])))
print('head',result['head'],'remote',result['remote_main'],'status',result['status']);print('MD',len(md),'files',len(allfiles),'rules',rules,'symlinks',len(links));print('largest markdown',sorted(md,key=lambda x:x['bytes'],reverse=True)[:12]);print('roots',result['root_entries']);print('parents',parents)
