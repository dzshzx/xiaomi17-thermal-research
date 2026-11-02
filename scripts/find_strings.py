#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
import re, sys

path = sys.argv[1]
needle = sys.argv[2].encode()
data = open(path, 'rb').read()
print("文件大小:", len(data))

for m in re.finditer(re.escape(needle), data):
    p = m.start()
    s = max(0, p - 500)
    e = min(len(data), p + 700)
    print("\n===== 命中 @ 0x%x =====" % p)
    for mm in re.finditer(rb'[\x20-\x7e]{4,}', data[s:e]):
        print(" 0x%06x  %s" % (s + mm.start(), mm.group().decode()))

# 找形如 key=value 或格式串的
print("\n\n===== 其他可能是配置键的字符串 =====")
seen = set()
for mm in re.finditer(rb'[\x20-\x7e]{6,}', data):
    t = mm.group().decode()
    if re.match(r'^[a-z_]+$', t) and ('scene' in t or 'app' in t or 'mode' in t or 'track' in t):
        if t not in seen:
            seen.add(t)
            print(" 0x%06x  %s" % (mm.start(), t))
