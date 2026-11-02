#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""给定 .ko 与一组地址，报告每个地址所属函数（用 objdump 自己的标签）。"""
import subprocess, re, sys

ko = sys.argv[1]
addrs = [int(x, 16) for x in sys.argv[2:]]
out = subprocess.run(['objdump', '-d', ko], capture_output=True, text=True).stdout
cur = None
mapping = {}
for ln in out.splitlines():
    m = re.match(r'^([0-9a-f]+) <([^>]+)>:', ln)
    if m:
        cur = (int(m.group(1), 16), m.group(2))
        continue
    m2 = re.match(r'^\s+([0-9a-f]+):', ln)
    if m2 and cur:
        mapping[int(m2.group(1), 16)] = cur[1]
for a in addrs:
    # 找 <= a 的最近函数
    best = None
    for k, v in mapping.items():
        if k <= a and (best is None or k > best[0]):
            best = (k, v)
    print("  %#06x -> %s (fn @ %#x)" % (a, best[1] if best else '?', best[0] if best else 0))
