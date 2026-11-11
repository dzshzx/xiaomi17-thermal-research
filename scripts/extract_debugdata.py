#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
# 提取 .gnu_debugdata（XZ 压缩的迷你符号表）
import lzma
import struct

p = '/data/local/tmp/thermal_work/mi_thermald'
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
    shs.append({'nameoff': name, 'off': offset, 'size': size})
stroff = shs[e_shstrndx]['off']
def nm(x):
    e = d.index(b'\0', stroff + x); return d[stroff + x:e].decode('utf-8', 'replace')
for s in shs:
    s['name'] = nm(s['nameoff'])

sec = next(s for s in shs if s['name'] == '.gnu_debugdata')
blob = d[sec['off']:sec['off']+sec['size']]
print(f"压缩数据 {len(blob):d} 字节，头: {blob[:8].hex()}")

out = '/data/local/tmp/thermal_work/mi_thermald.debug'
try:
    raw = lzma.decompress(blob)
    with open(out, 'wb') as fh:
        fh.write(raw)
    print(f"解压成功 -> {out} ({len(raw):d} 字节)")
except lzma.LZMAError as ex:
    print("lzma 解压失败:", ex)
    # 可能是 xz 容器或原始 lzma
    for fmt, name in [(lzma.FORMAT_XZ, 'XZ'), (lzma.FORMAT_ALONE, 'ALONE'), (lzma.FORMAT_RAW, 'RAW')]:
        try:
            if fmt == lzma.FORMAT_RAW:
                raw = lzma.decompress(blob, format=fmt, filters=[{'id': lzma.FILTER_LZMA1}])
            else:
                raw = lzma.decompress(blob, format=fmt)
            with open(out, 'wb') as fh:
                fh.write(raw)
            print(f"以 {name} 解压成功 -> {len(raw):d} 字节")
            break
        except lzma.LZMAError as e2:
            print(f"  {name} 失败: {e2}")
