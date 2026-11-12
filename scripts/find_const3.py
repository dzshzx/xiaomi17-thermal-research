#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""正确版：按字节语义解析 const 族字面量。
dexutil 的 insn['raw'] 是字节列表（不是 16-bit units）。
  const/4  0x12: [op, A|lit]                lit = raw[1] & 0xF      (4bit 有符号)
  const/16 0x13: [op, AA, lo, hi]           lit = raw[2]|raw[3]<<8  (16bit 有符号)
  const    0x14: [op, AA, v0,v1,v2,v3]      lit = 4 字节 LE         (32bit 有符号)
  const/high16 0x15: [op, AA, hi, hi2]      lit = (raw[2]|raw[3]<<8)<<16
"""
import importlib.util
import os
import sys

SKILL='/workspace/mounts/data/data/io.github.mangi.eta/files/skills/apk-reverse/scripts'
spec=importlib.util.spec_from_file_location('dexutil', os.path.join(SKILL,'dexutil.py'))
du=importlib.util.module_from_spec(spec); spec.loader.exec_module(du)

def sgn(v,bits):
    return v-(1<<bits) if v >= (1<<(bits-1)) else v

def literal(ins):
    op = ins['op'] & 0xFF          # 只取操作码字节
    r = ins['raw']
    if op == 0x12 and len(r) >= 2:
        return sgn(r[1] & 0xF, 4)
    if op == 0x13 and len(r) >= 4:
        return sgn(r[2] | (r[3] << 8), 16)
    if op == 0x14 and len(r) >= 6:
        v = r[2] | (r[3]<<8) | (r[4]<<16) | (r[5]<<24)
        return sgn(v, 32)
    if op == 0x15 and len(r) >= 4:
        v = (r[2] | (r[3]<<8)) << 16
        return sgn(v, 32)
    return None

dex, pref = sys.argv[1], sys.argv[2]
want = {int(x,0) for x in (sys.argv[3:] or ['98','99'])}
dx,_ = du.load_dex(dex)
hits=[]
for cls in dx.class_names():
    if not cls.startswith(pref): continue
    for sec,midx,c,name,desc,coff in dx.methods_of(cls):
        if not coff: continue
        try: insns,ok,_=dx.decode_all(coff)
        except Exception: continue  # noqa: BLE001, S112 - dexutil 在手机端技能目录里，解码失败的异常类型不定；解不出的方法跳过
        found=set()
        for ins in insns:
            v=literal(ins)
            if v is not None and v in want: found.add(v)
        if found: hits.append((c,name,desc,sorted(found)))
for c,n,d,f in hits: print(f"{c!s:<64} {n}{d}  lit={f}")
print(f"\n命中方法数: {len(hits):d}")
