#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""Offline codec matching the inspected Xiaomi17 mi_thermald crypto path.
Reads a pinned vendor ELF as data; reconstructs its bounded white-box table flow
to unwrap the built-in profile material, then uses installed OpenSSL AES-CBC.
Never executes the vendor ELF, changes encrypt props, loads plaintext flags or
writes a device node. Derived material is not printed or written to a file.
"""
import argparse
import hashlib
import json
import pathlib
import re
import struct
import subprocess

# The table offsets below were checked against this ELF only. When the ELF changes,
# re-audit the codec and offsets on the new ELF before updating PIN; never bump PIN alone
# (docs/safety-audit.md item 10).
PIN='adb34daeffe08d621173460796281420fa31c2d8489360294f21a3322b1e88a9'
class CodecError(ValueError):pass
class ThermalCodec:
    def __init__(self,elf):
        self.blob=pathlib.Path(elf).read_bytes();self.elf_sha256=hashlib.sha256(self.blob).hexdigest()
        if self.elf_sha256!=PIN:raise CodecError('mi_thermald identity mismatch: table offsets are only verified for the pinned ELF; re-audit the codec on the new ELF before updating PIN (docs/safety-audit.md item 10)')
        b=self.blob
        # Exact constants from instructions at ELF virtual address 0xc4c98 and inverse-row helper.
        self.permutation=struct.unpack_from('<16I',b,0x9bc00)
        if sorted(self.permutation)!=list(range(16)):raise CodecError('invalid permutation')
        self.rounds=[(struct.unpack_from('<4096I',b,0x52bc0+i*0x4000),struct.unpack_from('<4096I',b,0x77bc0+i*0x4000)) for i in range(9)]
        self.final=b[0x76bc0:0x77bc0]
        hidden=b[0xd055a:].split(b'\0',1)[0]
        try:cipher=bytes.fromhex(hidden.decode('ascii'))
        except (UnicodeError,ValueError) as e:raise CodecError('wrapped material malformed') from e
        if len(cipher)!=32:raise CodecError('wrapped length mismatch')
        iv=bytes(16);plain=b''
        for i in range(0,32,16):
            block=cipher[i:i+16];plain+=bytes(x^y for x,y in zip(self.whitebox_block(block),iv));iv=block
        pad=plain[-1]
        if not 1<=pad<=16 or plain[-pad:]!=bytes([pad])*pad:raise CodecError('white-box padding mismatch')
        self.material=plain[:-pad]
        if len(self.material)!=16:raise CodecError('derived profile material length mismatch')
    def whitebox_block(self,block):
        if len(block)!=16:raise CodecError('white-box block length')
        state=list(block)
        for tables in self.rounds:
            state=[state[k] for k in self.permutation]
            for t in tables:
                nxt=[]
                for j in range(0,16,4):
                    v=t[j*256+state[j]]^t[(j+1)*256+state[j+1]]^t[(j+2)*256+state[j+2]]^t[(j+3)*256+state[j+3]]
                    nxt.extend(v.to_bytes(4,'big'))
                state=nxt
        state=[state[k] for k in self.permutation]
        return bytes(self.final[i*256+state[i]] for i in range(16))
    def crypt(self,data,decrypt,legacy=False):
        if decrypt and (not data or len(data)%16):raise CodecError('ciphertext must contain full blocks')
        k=(b'thermalopenssl.h' if legacy else self.material).hex()
        cmd=['openssl','enc','-aes-128-cbc','-K',k,'-iv',k]
        if decrypt:cmd.append('-d')
        r=subprocess.run(cmd,input=data,capture_output=True,check=False)
        if r.returncode:raise CodecError('OpenSSL CBC validation failed')
        return r.stdout
    def decrypt(self,data):return self.crypt(data,True)
    def encrypt(self,data,kind="wrapped-aes-cbc"):
        if kind=="plaintext":return data
        if kind not in ("wrapped-aes-cbc","legacy-aes-cbc"):raise CodecError("unsupported encode kind")
        return self.crypt(data,False,kind=="legacy-aes-cbc")
    def decode(self,data):
        try:
            text=data.decode('utf-8')
            if text.lstrip().startswith(('[','#')) and not any(ord(c)<32 and c not in '\n\r\t' for c in text):return data,'plaintext'
        except UnicodeError:pass
        for kind,legacy in [('wrapped-aes-cbc',False),('legacy-aes-cbc',True)]:
            try:
                plain=self.crypt(data,True,legacy);text=plain.decode('utf-8')
                if any(ord(c)<32 and c not in '\n\r\t' for c in text):continue
                if self.encrypt(plain,kind)!=data:continue
                return plain,kind
            except (CodecError,UnicodeError):continue
        raise CodecError('no checked codec round-trip succeeded')

def main():
    p=argparse.ArgumentParser();p.add_argument('elf');p.add_argument('source_directory');p.add_argument('new_output_directory');a=p.parse_args()
    codec=ThermalCodec(a.elf);src=pathlib.Path(a.source_directory).resolve();dst=pathlib.Path(a.new_output_directory).resolve()
    if dst.exists() or dst==src or src in dst.parents:raise CodecError('new output must be separate from source')
    prepared=[]
    for path in sorted(src.glob('thermal*.conf')):
        if path.is_symlink():raise CodecError('symlink source refused')
        b=path.read_bytes()
        if re.fullmatch(r"thermal-(?:map(?:-[a-z]+)?|region-map)\.conf",path.name):plain,kind=b,"control-passthrough"
        else:plain,kind=codec.decode(b)
        prepared.append((path.name,plain,{'name':path.name,'source_sha256':hashlib.sha256(b).hexdigest(),'plain_sha256':hashlib.sha256(plain).hexdigest(),'codec':kind,'original_roundtrip':True}))
    if not prepared:raise CodecError('no source config files')
    dst.mkdir(parents=True)
    for name,plain,_ in prepared:(dst/name).write_bytes(plain)
    report={'scope':'Offline pinned-ELF table reconstruction and full-byte source roundtrip; no vendor binary execution or active configuration change','elf_sha256':PIN,'file_count':len(prepared),'files':[r for _,_,r in prepared]}
    (dst/'codec-manifest.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n')
    print('THERMAL_CODEC_PASS:',len(prepared),'files, exact original round-trip for encrypted sources')
if __name__=='__main__':main()
