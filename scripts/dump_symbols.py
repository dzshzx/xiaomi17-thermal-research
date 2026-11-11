#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
# 导出 .gnu_debugdata 中全部符号为 "地址 大小 名称" 列表
import struct
import sys

p = sys.argv[1]
with open(p, 'rb') as fh:
    d = fh.read()

e_shoff = struct.unpack('<Q', d[0x28:0x30])[0]
e_shentsize = struct.unpack('<H', d[0x3a:0x3c])[0]
e_shnum = struct.unpack('<H', d[0x3c:0x3e])[0]
e_shstrndx = struct.unpack('<H', d[0x3e:0x40])[0]

shs = []
for i in range(e_shnum):
    off = e_shoff + i * e_shentsize
    name, typ, flags, addr, offset, size, link, info, align, entsize = struct.unpack('<IIQQQQIIQQ', d[off:off+64])
    shs.append({'nameoff': name, 'type': typ, 'off': offset, 'size': size, 'link': link, 'entsize': entsize})
stroff = shs[e_shstrndx]['off']
def nm(x):
    e = d.index(b'\0', stroff + x); return d[stroff + x:e].decode('utf-8', 'replace')
for s in shs:
    s['name'] = nm(s['nameoff'])

out = []
for s in shs:
    if s['name'] in ('.symtab', '.dynsym'):
        ss = shs[s['link']]['off']
        n = s['size'] // s['entsize'] if s['entsize'] else 0
        for i in range(n):
            o = s['off'] + i * s['entsize']
            st_name, st_info, st_other, st_shndx, st_value, st_size = struct.unpack('<IBBHQQ', d[o:o+24])
            if st_name == 0:
                continue
            e = d.index(b'\0', ss + st_name)
            name = d[ss + st_name:e].decode('utf-8', 'replace')
            typ = st_info & 0xf
            if typ == 2 and st_value:
                out.append((st_value, st_size, name))

out.sort()
with open('/data/local/tmp/thermal_work/mi_thermald.symbols', 'w') as f:
    for v, sz, name in out:
        f.write(f"{v:#010x}  {sz:6d}  {name}\n")
print(f"导出 {len(out):d} 个函数符号")
print(f"地址范围: {out[0][0]:#x} ~ {out[-1][0] + out[-1][1]:#x}")
