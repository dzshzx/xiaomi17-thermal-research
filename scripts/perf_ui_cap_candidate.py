#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Generate an OFFLINE narrow Perf XML candidate and audit; never installs it.
Only exact canoe UI hint 0x11a0 types 1/2/10/11 lose their two CPU MAX resources.
MIN, sched, GPU and other hints remain structurally identical. Full runtime
resource arbitration, reload and rollback still need separate validation.
"""
import argparse, hashlib, json, pathlib, xml.etree.ElementTree as ET
from perf_config_audit import parse_resources, number, AuditError
TYPES={1,2,10,11}
def is_ui_hint(e):
    """Exact canoe UI hint 0x11a0 of one of TYPES."""
    return e.get('Target')=='canoe' and number(e.get('Id','0'))==0x11a0 and number(e.get('Type','0')) in TYPES
def semantic(r):return {k:v for k,v in r.items() if k not in ('token_start','token_end')}
def without_tokens(original,remove):
    """Resource string with the comma tokens spanned by the removed rows dropped."""
    tokens=[x.strip() for x in original.split(',') if x.strip()];indexes=set()
    for r in remove:indexes.update(range(r['token_start'],r['token_end']))
    return ', '.join(v for i,v in enumerate(tokens) if i not in indexes)
def strip_ui_max(e):
    """Drop the two CPU MAX scalars (2,1) on clusters 0 and 2 from one UI hint."""
    original=e.get('Resources','');rows=parse_resources(original)
    remove=[r for r in rows if r['kind']=='scalar' and (r['major'],r['minor'])==(2,1)]
    if len(remove)!=2 or {r['cluster'] for r in remove}!={0,2}:raise AuditError('UI MAX shape mismatch; candidate refused')
    new=without_tokens(original,remove)
    kept=[r for r in rows if r not in remove];actual=parse_resources(new)
    if [semantic(r) for r in actual]!=[semantic(r) for r in kept]:raise AuditError('retained resource changed')
    e.set('Resources',new)
    return {'id':e.get('Id'),'type':e.get('Type'),'target':e.get('Target'),'removed':remove,'resources_before':original,'resources_after':new}
def edit_tree(blob):
    if b'<!DOCTYPE' in blob.upper():raise AuditError('unsupported XML declaration')
    parser=ET.XMLParser(target=ET.TreeBuilder(insert_comments=True))
    root=ET.fromstring(blob,parser=parser)
    changes=[strip_ui_max(e) for e in root.iter('Config') if is_ui_hint(e)]
    if {number(c['type']) for c in changes}!=TYPES or len(changes)!=4:raise AuditError('four exact canoe UI profiles required')
    return ET.tostring(root,encoding='utf-8',xml_declaration=True),changes

def main():
    p=argparse.ArgumentParser();p.add_argument('source_xml');p.add_argument('new_output_directory');a=p.parse_args()
    src=pathlib.Path(a.source_xml).resolve();dst=pathlib.Path(a.new_output_directory).resolve()
    if dst.exists() or dst==src.parent or src.parent in dst.parents:raise AuditError('separate new output directory required')
    blob=src.read_bytes();result,changes=edit_tree(blob)
    # Compare all attributes except the specifically edited resource strings.
    x=ET.fromstring(blob);y=ET.fromstring(result)
    aa=list(x.iter());bb=list(y.iter())
    if len(aa)!=len(bb):raise AuditError('XML element count changed')
    for u,v in zip(aa,bb):
        if u.tag!=v.tag:raise AuditError('XML shape changed')
        expected=dict(u.attrib)
        if u.tag=='Config' and is_ui_hint(u):expected['Resources']=v.get('Resources')
        if expected!=v.attrib:raise AuditError('unrelated XML attribute changed')
    dst.mkdir(parents=True)
    (dst/src.name).write_bytes(result)
    report={'scope':'Offline scoped XML candidate; XML serialization may normalize whitespace, unrelated element/attribute/resource semantics checked; no active Perf reload or node change','source_sha256':hashlib.sha256(blob).hexdigest(),'candidate_sha256':hashlib.sha256(result).hexdigest(),'hint_count':len(changes),'removed_max_resource_count':sum(len(c['removed']) for c in changes),'changes':changes}
    (dst/'manifest.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n')
    print('PERF_UI_CANDIDATE_PASS:',len(changes),'UI hints,',report['removed_max_resource_count'],'MAX resources removed, other resources preserved')
if __name__=='__main__':main()
