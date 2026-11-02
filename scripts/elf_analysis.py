#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
# mi_thermald ELF 结构分析
import struct, sys

p = sys.argv[1] if len(sys.argv) > 1 else '/data/local/tmp/thermal_work/mi_thermald'
d = open(p, 'rb').read()
print("文件大小: %d 字节" % len(d))

e_shoff = struct.unpack('<Q', d[0x28:0x30])[0]
e_shentsize = struct.unpack('<H', d[0x3a:0x3c])[0]
e_shnum = struct.unpack('<H', d[0x3c:0x3e])[0]
e_shstrndx = struct.unpack('<H', d[0x3e:0x40])[0]

shs = []
for i in range(e_shnum):
    off = e_shoff + i * e_shentsize
    name, typ, flags, addr, offset, size, link, info, align, entsize = struct.unpack('<IIQQQQIIQQ', d[off:off+64])
    shs.append({'i': i, 'nameoff': name, 'type': typ, 'addr': addr, 'off': offset, 'size': size,
                'link': link, 'entsize': entsize})

stroff = shs[e_shstrndx]['off']

def nm(x):
    e = d.index(b'\0', stroff + x)
    return d[stroff + x:e].decode('utf-8', 'replace')

for s in shs:
    s['name'] = nm(s['nameoff'])

print("\n=== 段表 (%d 段) ===" % e_shnum)
for s in shs:
    print("  %-22s type=%-3d addr=%#010x off=%#08x size=%#08x" % (s['name'], s['type'], s['addr'], s['off'], s['size']))

# 符号表
for s in shs:
    if s['name'] in ('.symtab', '.dynsym'):
        symstr = shs[s['link']]['off'] if s['link'] < len(shs) else 0
        n = s['size'] // 24 if s['entsize'] == 24 else s['size'] // s['entsize']
        print("\n=== %s : %d 个符号 ===" % (s['name'], n))
        funcs = []
        for i in range(n):
            o = s['off'] + i * s['entsize']
            st_name, st_info, st_other, st_shndx, st_value, st_size = struct.unpack('<IBBHQQ', d[o:o+24])
            if st_name == 0:
                continue
            e = d.index(b'\0', symstr + st_name)
            name = d[symstr + st_name:e].decode('utf-8', 'replace')
            typ = st_info & 0xf
            if typ == 2 and st_size > 0:  # FUNC
                funcs.append((st_value, st_size, name))
        funcs.sort()
        print("  FUNC 符号 %d 个，按大小 Top 20:" % len(funcs))
        for v, sz, name in sorted(funcs, key=lambda x: -x[1])[:20]:
            print("    %#010x  size=%-6d  %s" % (v, sz, name))
        print("\n  全部 FUNC 符号名（前 80）:")
        for v, sz, name in funcs[:80]:
            print("    %#010x  %-6d  %s" % (v, sz, name))
