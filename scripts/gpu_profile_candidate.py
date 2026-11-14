#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""Build an OFFLINE profile candidate for shared-GPU ownership review.
Removes only validated monitor/device=gpu/composite-body sections. Preserves mixed
BCL/TEMP_AWARE sections and all retained plaintext bytes. Optional checked codec
re-encodes to separate output. Never mounts, installs, reloads mi_thermald or writes
a control node. Unknown schemas and unverified source formats fail.
"""
import argparse
import dataclasses
import hashlib
import json
import pathlib
import re


class ProfileError(ValueError):pass
@dataclasses.dataclass
class Block:
    name:str
    start:int
    end:int
    raw:bytes
    fields:dict
    duplicate_keys:list

def check_plaintext(blob):
    try:s=blob.decode('utf-8')
    except UnicodeError as e:raise ProfileError('source is not confirmed UTF-8 plaintext') from e
    if any(ord(c)<32 and c not in '\n\r\t' for c in s):raise ProfileError('source contains binary controls')

def section_fields(raw):
    """Field name -> values of one section body (header line skipped), plus repeated field names."""
    fields={};dups=[]
    for line in raw.decode().splitlines()[1:]:
        clean=line.split('#',1)[0].strip()
        if not clean:continue
        parts=clean.split();k=parts[0]
        if k in fields:dups.append(k)
        fields[k]=parts[1:]
    return fields,dups

def blocks(blob):
    check_plaintext(blob)
    headers=list(re.finditer(rb'(?m)^\[([^\]\r\n]+)\][ \t]*\r?$',blob));result=[];names=[]
    if not headers:raise ProfileError('source lacks profile sections')
    for i,h in enumerate(headers):
        end=headers[i+1].start() if i+1<len(headers) else len(blob)
        raw=blob[h.start():end];fields,dups=section_fields(raw)
        name=h[1].decode()
        if name in names:raise ProfileError('duplicate section '+name)
        names.append(name);result.append(Block(name,h.start(),end,raw,fields,dups))
    return result

def devices(b):return '+'.join(b.fields.get('device',[])).split('+')
GPU_FIELDS={'algo_type','sensor','device','polling','trig','clr','target','reverse'}
def gpu_ints(b,key):
    try:return [int(x) for x in b.fields[key]]
    except (ValueError,KeyError) as e:raise ProfileError('invalid '+key+' in '+b.name) from e
def validate_gpu_schema(b):
    f=b.fields
    if b.duplicate_keys:raise ProfileError('duplicate field in GPU section '+b.name)
    if f.get('algo_type')!=['monitor'] or f.get('sensor')!=['VIRTUAL-SENSOR-FORMULA']:raise ProfileError('unsupported dedicated GPU controller '+b.name)
    if set(f)-GPU_FIELDS:raise ProfileError('unknown dedicated GPU fields '+b.name)
def validate_gpu(b):
    validate_gpu_schema(b);f=b.fields
    trig,clr,target=(gpu_ints(b,k) for k in ('trig','clr','target'))
    if not trig or not len(trig)==len(clr)==len(target):raise ProfileError('GPU threshold/target length mismatch')
    if len(f.get('polling',[]))!=1 or gpu_ints(b,'polling')[0]<=0:raise ProfileError('invalid GPU polling')
    if any(v<0 or v>17 for v in target):raise ProfileError('GPU state outside inspected 0..17 table')
    if f.get('reverse',['0']) not in (['0'],['1']):raise ProfileError('invalid reverse flag')

def patch(blob):
    src=blocks(blob);remove=[];mixed=[]
    for b in src:
        dev=devices(b)
        if dev==['gpu']:
            validate_gpu(b);remove.append(b)
        elif 'gpu' in dev:mixed.append(b)
    result=bytearray();cursor=0
    for b in remove:result.extend(blob[cursor:b.start]);cursor=b.end
    result.extend(blob[cursor:]);out=bytes(result)
    before=[b for b in src if b not in remove];after=blocks(out) if before else []
    if [(b.name,b.raw) for b in before]!=[(b.name,b.raw) for b in after]:raise ProfileError('retained section bytes changed')
    if any(devices(b)==['gpu'] for b in after):raise ProfileError('dedicated GPU writer still present')
    return out,{'removed':[{'section':b.name,'sha256':hashlib.sha256(b.raw).hexdigest(),'targets':b.fields['target']} for b in remove],'retained_mixed_gpu_sections':[{'section':b.name,'devices':devices(b)} for b in mixed],'non_gpu_sections_byte_identical':True,'remaining_section_count':len(after)}

CONTROL_FILE=r"thermal-(?:map(?:-[a-z]+)?|region-map)\.conf"

def parse_args():
    p=argparse.ArgumentParser();p.add_argument('input_directory');p.add_argument('new_output_directory');p.add_argument('--encoded-sources');p.add_argument('--codec-elf');return p.parse_args()

def check_paths(a):
    src=pathlib.Path(a.input_directory).resolve();dst=pathlib.Path(a.new_output_directory).resolve()
    if dst==src or src in dst.parents:raise ProfileError('output must be separate from source tree')
    if dst.exists():raise ProfileError('output must not exist')
    if bool(a.encoded_sources)!=bool(a.codec_elf):raise ProfileError('encoded source and codec must be provided together')
    return src,dst

def load_codec(a,dst):
    if not a.codec_elf:return None,None
    from xiaomi_thermal_codec import ThermalCodec
    codec=ThermalCodec(a.codec_elf);encoded=pathlib.Path(a.encoded_sources).resolve()
    if dst==encoded or encoded in dst.parents:raise ProfileError('encoded output must be separate from source')
    return codec,encoded

def plaintext_candidate(f,b):
    if re.fullmatch(CONTROL_FILE,f.name):
        out=b;record={'removed':[],'retained_mixed_gpu_sections':[],'non_gpu_sections_byte_identical':True,'control_file_byte_identical':True}
    else:out,record=patch(b)
    record.update({'file':f.name,'plaintext_source_sha256':hashlib.sha256(b).hexdigest(),'plaintext_candidate_sha256':hashlib.sha256(out).hexdigest()})
    return out,record

def encode_candidate(codec,original,b,out,record):
    if record.get('control_file_byte_identical'):
        if original!=b:raise ProfileError('control source mismatch')
        return original,'control-passthrough'
    checked,kind=codec.decode(original)
    if checked!=b:raise ProfileError('decoded source differs from captured encoded input')
    publish=original if out==b else codec.encrypt(out,kind)
    verified,verified_kind=codec.decode(publish)
    if verified!=out or verified_kind!=kind:raise ProfileError('candidate encode/decode mismatch')
    return publish,kind

def prepare_profile(f,codec,encoded):
    if f.is_symlink():raise ProfileError('symlink source refused')
    b=f.read_bytes()
    out,record=plaintext_candidate(f,b)
    if codec is None:return f.name,out,record
    original=(encoded/f.name).read_bytes()
    publish,kind=encode_candidate(codec,original,b,out,record)
    record.update({'codec':kind,'source_sha256':hashlib.sha256(original).hexdigest(),'candidate_sha256':hashlib.sha256(publish).hexdigest(),'candidate_roundtrip_verified':True})
    return f.name,publish,record

def main():
    a=parse_args()
    src,dst=check_paths(a)
    codec,encoded=load_codec(a,dst)
    # Prepare every result before publication, so a schema failure creates no candidate.
    files=sorted(src.glob('*.conf'))
    if not files:raise ProfileError('no input profiles')
    prepared=[prepare_profile(f,codec,encoded) for f in files]
    dst.mkdir(parents=True)
    for name,out,_ in prepared:(dst/name).write_bytes(out)
    report={'scope':'OFFLINE configuration candidate only; no installer, runtime ownership switching or reload/rollback integration. Dedicated composite GPU monitor removed; mixed safety GPU writers retained.', 'encoded':codec is not None,'input_profiles':len(prepared),'removed_dedicated_sections':sum(len(x[2]['removed']) for x in prepared),'retained_mixed_gpu_sections':sum(len(x[2]['retained_mixed_gpu_sections']) for x in prepared),'profiles':[x[2] for x in prepared]}
    (dst/'manifest.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n')
    print('GPU_OFFLINE_CANDIDATE_PASS:',report['input_profiles'],'profiles;',report['removed_dedicated_sections'],'dedicated sections;',report['retained_mixed_gpu_sections'],'mixed safety sections retained')
if __name__=='__main__':main()
