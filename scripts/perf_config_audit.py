#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""Offline audited decoder for captured Qualcomm Perf XML, including length payloads.
Reads only explicit file inputs. Produces a report, never writes a performance node.
Inspired by qcom-perf-parser's resource model; independent stdlib implementation.
Legacy frequency outputs are predictions with ordinary captured lists, not live
Perf caches, active resource arbitration, or proof of the syscall writer.
"""
import argparse
import bisect
import hashlib
import json
import pathlib
import re
import xml.etree.ElementTree as ET


class AuditError(ValueError): pass

def number(s):
    s=s.strip()
    if not re.fullmatch(r'-?(?:0[xX][0-9a-fA-F]+|\d+)',s):raise AuditError('invalid numeric token: '+s[:40])
    return int(s,16) if 'x' in s.lower() else int(s,10)

def parse_resource(values,start):
    """One opcode resource beginning at token start; returns the row and the next token index."""
    opcode=values[start];i=start+1
    if not 0x40000000<=opcode<=0x7fffffff:raise AuditError('resource boundary is not a supported opcode at token '+str(start))
    if i==len(values):raise AuditError('opcode lacks value/count')
    value=values[i];i+=1
    if opcode&0x20000000:
        if not 1<=value<=256:raise AuditError('vector count out of bounded range')
        if i+value>len(values):raise AuditError('truncated vector payload')
        payload=values[i:i+value];i+=value
        row={'kind':'vector','count':value,'payload':payload,'payload_semantics':'opaque'}
    else:row={'kind':'scalar','value':value}
    row.update({'opcode':f'0x{opcode:08x}','major':(opcode&0x1fc00000)>>22,'minor':(opcode&0xfc000)>>14,'cluster':(opcode&0xf00)>>8,'token_start':start,'token_end':i})
    return row,i

def parse_resources(text):
    raw=text.split(',')
    if raw and not raw[-1].strip():raw.pop()
    if any(not x.strip() for x in raw):raise AuditError('empty resource token')
    values=[number(s) for s in raw];result=[];i=0
    while i<len(values):
        row,i=parse_resource(values,i)
        result.append(row)
    return result

def read_xml(path):
    blob=pathlib.Path(path).read_bytes()
    if len(blob)>2_000_000 or b'<!DOCTYPE' in blob.upper():raise AuditError('unsupported XML container')
    return ET.fromstring(blob)

def common_resources(common):
    """(major, minor) -> attributes of each Minor in the common resource configuration."""
    root=read_xml(common);p=root.find('PerfResources')
    if p is None:raise AuditError('missing common PerfResources')
    result={};major=None
    for e in p:
        if e.tag=='Major':major=number(e.attrib['OpcodeValue'])
        elif e.tag=='Minor':
            if major is None:raise AuditError('Minor before Major')
            key=(major,number(e.attrib['OpcodeValue']));result[key]=dict(e.attrib)
    return result

def resource_map(common,target,platform):
    result=common_resources(common)
    p=read_xml(target).find('PerfResources')
    if p is None:raise AuditError('missing target PerfResources')
    for e in p.findall('Config'):
        names=[x.strip() for x in e.get('Target','').split(',') if x.strip()]
        if names and platform not in names:continue
        key=(number(e.attrib['MajorValue']),number(e.attrib['MinorValue']))
        result.setdefault(key,{}).update(e.attrib)
    return result

def target_info(path,platform):
    found=[]
    for config in read_xml(path):
        info=config.find('TargetInfo')
        if info is not None and info.get('Target')==platform:
            clusters=[];base=0
            for e in sorted(config.findall('ClustersInfo'),key=lambda x:number(x.get('Id'))):
                n=number(e.get('NumCores'));idx=number(e.get('Id'))
                clusters.append({'id':idx,'type':e.get('Type'),'cpus':list(range(base,base+n))});base+=n
            found.append({'platform':platform,'soc_ids':info.get('SocIds'),'clusters':clusters})
    if len(found)!=1:raise AuditError('target must resolve uniquely')
    return found[0]

def frequencies(path):
    values=[number(x) for x in pathlib.Path(path).read_text().split()]
    if not values or any(v<=0 for v in values) or len(values)!=len(set(values)) or values!=sorted(values):raise AuditError('frequency table must be unique ascending positive kHz')
    return values

def legacy_prediction(value,table):
    if value<0: return {'prediction':'release/negative encoding requires runtime semantic verification','raw':value}
    requested=value*1000;i=bisect.bisect_left(table,requested)
    return {'input_unit':'legacy MHz','requested_khz':requested,'predicted_khz':table[min(i,len(table)-1)],'rule':'first available >= request, capped to last ordinary frequency','over_ordinary_table':i==len(table),'scope':'ordinary captured list; boost/cache/sentinel handling not a live proof'}

LEGACY_CPU_FREQ=((2,0),(2,1))

def parse_args():
    p=argparse.ArgumentParser();p.add_argument('snapshots');p.add_argument('--platform',default='canoe');p.add_argument('--logical-clusters',default='',help='Explicit logical:physical bindings, e.g. 0:0,2:1; captured-device prediction only');p.add_argument('--freq0',required=True);p.add_argument('--freq6',required=True);p.add_argument('--output',required=True);return p.parse_args()

def parse_bindings(text,tables):
    bindings={}
    for token in text.split(','):
        if not token:continue
        k,v=(number(x) for x in token.split(':'))
        if k in bindings or v not in tables:raise AuditError('invalid explicit cluster binding')
        bindings[k]=v
    return bindings

def selected(e,platform):
    targets=[x.strip() for x in e.get('Target','').split(',') if x.strip()]
    if targets and platform not in targets:return False
    return 'Resources' in e.attrib

def predict_legacy_cpu(r,bindings,info,tables,counts):
    logical=r['cluster']
    if logical not in bindings:
        r['resolution_scope']='logical cluster lacks explicit captured-device binding; prediction withheld'
        return
    physical=bindings[logical]
    c=next(x for x in info['clusters'] if x['id']==physical)
    r['physical_cluster']=physical;r['cpus']=c['cpus'];r['frequency_prediction']=legacy_prediction(r['value'],tables[physical]);counts['legacy_cpu_records']+=1

def annotate(r,mapping,bindings,info,tables,counts):
    counts[r['kind']]+=1;cfg=mapping.get((r['major'],r['minor']))
    r['mapping']=cfg or {};r['supported']=bool(cfg) and cfg.get('Supported','yes')!='no'
    if r['kind']=='scalar' and (r['major'],r['minor']) in LEGACY_CPU_FREQ and r['supported']:
        predict_legacy_cpu(r,bindings,info,tables,counts)

def collect(sources,platform,mapping,bindings,info,tables):
    records=[];counts={'selected_configs':0,'scalar':0,'vector':0,'legacy_cpu_records':0}
    for source in sources:
        for e in read_xml(source).iter('Config'):
            if not selected(e,platform):continue
            rs=parse_resources(e.get('Resources'));rec={'source_file':source.name,'metadata':{k:v for k,v in e.attrib.items() if k!='Resources'},'resources':rs};records.append(rec);counts['selected_configs']+=1
            for r in rs:annotate(r,mapping,bindings,info,tables,counts)
    return records,counts

def main():
    a=parse_args()
    d=pathlib.Path(a.snapshots);paths=[d/x for x in ['targetconfig.xml','commonresourceconfigs.xml','targetresourceconfigs.xml','perfboostsconfig.xml','perfboostselection.xml']]
    mapping=resource_map(paths[1],paths[2],a.platform);info=target_info(paths[0],a.platform);tables={0:frequencies(a.freq0),1:frequencies(a.freq6)}
    bindings=parse_bindings(a.logical_clusters,tables)
    records,counts=collect(paths[3:],a.platform,mapping,bindings,info,tables)
    output={'scope':'Offline XML grammar and captured-frequency predictions, no node actions; vector payloads deliberately kept opaque until resource semantics verified','platform':info,'logical_to_physical_binding':bindings,'binding_scope':'Explicit analyst input for captured target; not a live Perf cache or native mapper readback','input_sha256':{path.name:hashlib.sha256(path.read_bytes()).hexdigest() for path in paths},'frequency_table_sha256':{str(k):hashlib.sha256(pathlib.Path(v).read_bytes()).hexdigest() for k,v in [(0,a.freq0),(1,a.freq6)]},'counts':counts,'configs':records}
    target=pathlib.Path(a.output)
    with target.open('x') as f:json.dump(output,f,ensure_ascii=False,indent=2);f.write('\n')
    print('PERF_AUDIT_PASS:',json.dumps(counts),'platform',a.platform)
if __name__=='__main__':main()
