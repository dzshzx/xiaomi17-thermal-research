#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""枚举 mca_event_block_notify(block, val, data) 调用点。

从反汇编提取参数的两个坑（已规避）：
  1) w0/w1 可能是 `mov wN, wzr`（寄存器形式 = 0），不能只匹配立即数
  2) objdump 行被正则拆组后，第 4 组不含助记符，模式里不要再写 `mov`
用法: uv run --locked --script mca_events.py <存放 .ko 的目录>
"""
import subprocess, re, glob, os, collections, sys

D = sys.argv[1] if len(sys.argv) > 1 else '/data/local/tmp/thermal_work/mca_all'

def pw(ops, reg):
    """解析 'wN, #imm' / 'wN, wzr' -> ('imm',v) / ('zero',) / None"""
    m = re.search(r'w%d, #(0x[0-9a-f]+)' % reg, ops)
    if m:
        return ('imm', int(m.group(1), 16))
    if re.search(r'w%d, wzr' % reg, ops):
        return ('zero',)
    return None

# 自检
assert pw('w1, #0x4', 1) == ('imm', 4)
assert pw('w0, wzr', 0) == ('zero',)

events = collections.defaultdict(set)
for ko in sorted(glob.glob(os.path.join(D, '*.ko'))):
    name = os.path.basename(ko)[:-3]
    out = subprocess.run(['objdump', '-d', ko], capture_output=True, text=True).stdout
    insn = []
    for ln in out.splitlines():
        m = re.match(r'^\s*([0-9a-f]+):\s+([0-9a-f ]+?)\s+(\S+)\s*(.*)$', ln)
        if m:
            insn.append((int(m.group(1), 16), m.group(3), m.group(4)))
    for i, (a, mn, ops) in enumerate(insn):
        if mn == 'bl' and 'mca_event_block_notify>' in ops:
            blk = val = None
            for j in range(i - 1, max(-1, i - 14), -1):
                _, m2, o2 = insn[j]
                if val is None:
                    r = pw(o2, 1)
                    if r: val = r[1] if r[0] == 'imm' else 0
                if blk is None:
                    r = pw(o2, 0)
                    if r: blk = r[1] if r[0] == 'imm' else 0
                if blk is not None and val is not None:
                    break
            if blk is not None:
                events[(blk, val)].add(name)

byb = collections.defaultdict(list)
for (b, v), mods in events.items():
    byb[b].append((v, sorted(mods)))
for b in sorted(byb):
    print("block %d:" % b)
    for v, mods in sorted(byb[b], key=lambda x: (x[0] is None, x[0])):
        print("   val=%-5s %s" % (v, ", ".join(mods)))
print("\n共 %d 组合；用到 block: %s" % (len(events), sorted(byb)))
