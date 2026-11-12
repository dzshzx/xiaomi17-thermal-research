#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
import re
import sys

path = sys.argv[1]
needle = sys.argv[2].encode()
with open(path, 'rb') as fh:
    data = fh.read()
print("文件大小:", len(data))

for m in re.finditer(re.escape(needle), data):
    p = m.start()
    s = max(0, p - 500)
    e = min(len(data), p + 700)
    print(f"\n===== 命中 @ 0x{p:x} =====")
    for mm in re.finditer(rb'[\x20-\x7e]{4,}', data[s:e]):
        print(f" 0x{s + mm.start():06x}  {mm.group().decode()}")

# 找形如 key=value 或格式串的
print("\n\n===== 其他可能是配置项名的字符串 =====")
seen = set()
for mm in re.finditer(rb'[\x20-\x7e]{6,}', data):
    t = mm.group().decode()
    if re.match(r'^[a-z_]+$', t) and ('scene' in t or 'app' in t or 'mode' in t or 'track' in t) and t not in seen:
        seen.add(t)
        print(f" 0x{mm.start():06x}  {t}")
