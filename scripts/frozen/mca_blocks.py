#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""枚举所有 mca_event_block_notify_register(block) 调用点：module -> block 集合。"""
import collections
import glob
import os
import re
import subprocess

D = '/data/local/tmp/thermal_work/mca_all'
reg = re.compile(r'^\s*([0-9a-f]+):\s+[0-9a-f]+\s+bl\s+0 <mca_event_block_notify_register>')
mov = re.compile(r'^\s*([0-9a-f]+):\s+[0-9a-f]+\s+mov\s+w0, #(0x[0-9a-f]+)')

byblock = collections.defaultdict(set)
total = 0
for ko in sorted(glob.glob(os.path.join(D, '*.ko'))):
    name = os.path.basename(ko)[:-3]
    out = subprocess.run(['objdump', '-d', ko], capture_output=True, text=True, check=False).stdout
    lines = out.splitlines()
    # 记录每条指令地址
    addrs = []
    for ln in lines:
        m = re.match(r'^\s*([0-9a-f]+):', ln)
        if m:
            addrs.append((int(m.group(1), 16), ln))
    # 对每个 register 调用，向前找最近的 mov w0, #imm
    for i, (a, ln) in enumerate(addrs):
        if 'bl\t0 <mca_event_block_notify_register>' in ln or '<mca_event_block_notify_register>' in ln and 'bl' in ln:
            blk = None
            for j in range(i - 1, max(-1, i - 12), -1):
                mm = re.search(r'mov\s+w0, #(0x[0-9a-f]+)', addrs[j][1])
                if mm:
                    blk = int(mm.group(1), 16)
                    break
            if blk is not None:
                byblock[blk].add(name)
                total += 1

print(f"注册调用点总数: {total:d}\n")
print("{!s:<8} {}".format("block", "注册的模块"))
for b in sorted(byblock):
    mods = sorted(byblock[b])
    print("{:<8d} {}".format(b, ", ".join(mods)))
print()
print("未被任何模块注册的 block:", [b for b in range(10) if b not in byblock])
