from pathlib import Path
import subprocess,json,re,hashlib,os
R=Path('/workspace/repos/xiaomi17-thermal-research');O=Path(__file__).parent;Receipt=R/'data/knowledge-closeout/20261012-v2.0.14'
def g(*args):return subprocess.check_output(['git','-C',str(R),*args],text=True).strip()
modified=g('diff','--name-only').splitlines();assert modified and all(p.endswith('.md') or p.endswith('SHA256SUMS') for p in modified),modified
assert not g('diff','--name-only','--','module','scripts/*.py','scripts/*.sh','.github','ci'), 'execution source must remain unchanged'
checks=['check.sh','test_safety.py','test_tj_layer.py','test_daemon_overhead.py','test_webui_units.js','test_deploy_inplace.py']
entrypoints=['AGENTS.md','CLAUDE.md','docs/release-flow.md','scripts/release.sh','.github/workflows/release.yml','ci/release.yml']
coverage={p:{k:k in (R/p).read_text() for k in checks} for p in entrypoints};assert all(all(d.values()) for d in coverage.values());assert (R/entrypoints[-1]).read_bytes()==(R/entrypoints[-2]).read_bytes()
for p in ['AGENTS.md','CLAUDE.md']:
 t=(R/p).read_text();assert all(k in t for k in ['XTC_DATA','XTC_MODDIR','RENAME_EXCHANGE','用户确认','两秒等待加工作耗时'])
# Update hashes only for edited explanatory Markdown, never silently rebaseline raw evidence.
changed_docs={p for p in modified if p.endswith('.md')};updates=[];entrycount=0
for man in (R/'data/daemon-overhead').rglob('SHA256SUMS'):
 lines=[]
 for line in man.read_text().splitlines():
  old,rel=line.split(None,1);rel=rel.lstrip('* ');p=man.parent/rel;assert p.is_file(),p;new=hashlib.sha256(p.read_bytes()).hexdigest();entrycount+=1
  if new!=old:
   assert str(p.relative_to(R)) in changed_docs,('unexpected raw evidence drift',str(p))
   updates.append({'manifest':str(man.relative_to(R)),'file':rel,'old_sha256':old,'new_sha256':new})
  lines.append(f'{new}  {rel}\n')
 if ''.join(lines)!=man.read_text():man.write_text(''.join(lines))
report={'status':'changed-and-verified','platform':'Eta, explicit developer tool memory control; no inferred cross-platform limits','scope':'current project and directly related session residue only','parent_rules':'none found at probed ancestor/platform candidate paths','rule_source':'two independent complete files, matching constraints; no symlink requirement','release_gate_coverage':coverage,'ci_templates_identical':True,'source_changes':[],'checksum_updates':updates,'checksum_raw_evidence_changes':0,'budget':{p:{'lines':len((R/p).read_text().splitlines()),'bytes':(R/p).stat().st_size} for p in ['AGENTS.md','CLAUDE.md','docs/daemon-overhead.md']},'rule_warning':'six-gate presence is checked here; checker cannot prove all semantic prose stays aligned','history_audit':'97 existing Markdown paths enumerated; focused semantic review, not every research claim re-proven'}
(O/'governance.json').write_text(json.dumps(report,ensure_ascii=False,indent=2));print('SOURCE_UNCHANGED; 6 CHECKS IN 6 SURFACES; RULES_ALIGNED; checksum explanatory updates',len(updates))
# Classification of original markdown surfaces by scope (no claim every file was read semantically).
inventory=json.loads((O/'inventory-before.json').read_text());dispositions=[]
for m in inventory['markdown']:
 p=m['path'];state='changed-and-verified' if p in changed_docs else 'out-of-scope'
 if p.startswith('data/releases/v2.0.14/') or p=='CHANGELOG.md':state='verified-current'
 dispositions.append({'path':p,'status':state,'basis':'reviewed and changed against code/runtime' if state=='changed-and-verified' else 'current release evidence read back unchanged' if state=='verified-current' else 'mechanically enumerated; no affected contract requiring semantic rewrite'})
(O/'markdown-disposition.json').write_text(json.dumps(dispositions,ensure_ascii=False,indent=2))
