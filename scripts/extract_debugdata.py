#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
# 提取 .gnu_debugdata（XZ 压缩的迷你符号表）
import struct, lzma, sys, os

p = '/data/local/tmp/thermal_work/mi_thermald'
d = open(p, 'rb').read()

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

sec = [s for s in shs if s['name'] == '.gnu_debugdata'][0]
blob = d[sec['off']:sec['off']+sec['size']]
print("压缩数据 %d 字节，头: %s" % (len(blob), blob[:8].hex()))

out = '/data/local/tmp/thermal_work/mi_thermald.debug'
try:
    raw = lzma.decompress(blob)
    open(out, 'wb').write(raw)
    print("解压成功 -> %s (%d 字节)" % (out, len(raw)))
except Exception as ex:
    print("lzma 解压失败:", ex)
    # 可能是 xz 容器或原始 lzma
    for fmt, name in [(lzma.FORMAT_XZ, 'XZ'), (lzma.FORMAT_ALONE, 'ALONE'), (lzma.FORMAT_RAW, 'RAW')]:
        try:
            if fmt == lzma.FORMAT_RAW:
                raw = lzma.decompress(blob, format=fmt, filters=[{'id': lzma.FILTER_LZMA1}])
            else:
                raw = lzma.decompress(blob, format=fmt)
            open(out, 'wb').write(raw)
            print("以 %s 解压成功 -> %d 字节" % (name, len(raw)))
            break
        except Exception as e2:
            print("  %s 失败: %s" % (name, e2))
