#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""按文件顺序提取某段落的 (时间, 温度, 输出) 序列。"""
import re
import sys

DUMP = '/data/local/tmp/thermal_work/tdump_now.txt'
want = sys.argv[1] if len(sys.argv) > 1 else 'MONITOR-GPU'
limit = int(sys.argv[2]) if len(sys.argv) > 2 else 60

RX = re.compile(
    r'^(\d\d-\d\d \d\d:\d\d:\d\d)'
    r'\[([A-Z0-9][A-Za-z0-9_\-]*)\]'
    r'\[([A-Za-z0-9_\-]+) (-?\d+)\] '
    r'\{\[([A-Za-z0-9_\-]+) ([^\]]*)\]')

n = 0
with open(DUMP, errors='replace') as fh:
    for line in fh:
        m = RX.match(line)
        if not m:
            continue
        ts, sec, sensor, temp, dev, val = m.groups()
        if sec != want:
            continue
        n += 1
        print(f"{ts}  sec={sec!s:<24} temp={temp!s:<7} {dev}={val}")
        if n >= limit:
            break
print(f"\n共 {n:d} 行")
