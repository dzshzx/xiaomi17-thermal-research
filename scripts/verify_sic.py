#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""验证 SIC 型段：输出是否 = target[index]（带 trig/clr 迟滞）。"""
import collections
import glob
import os
import re

SCENES_DIR = '/data/local/tmp/thermal_work/scenes_captured'
DUMP = '/data/local/tmp/thermal_work/tdump_now.txt'

def parse_sections(path):
    secs, cur = {}, None
    with open(path, errors='replace') as fh:
        for line in fh:
            line = line.rstrip('\n')
            m = re.match(r'^\[(.+?)\]$', line)
            if m:
                cur = m.group(1).strip(); secs[cur] = {}; continue
            if cur is None or '\t' not in line: continue
            k, _, v = line.partition('\t')
            secs[cur][k.strip()] = v.strip()
    return secs

SCENES = {os.path.basename(p)[:-5]: parse_sections(p)
          for p in glob.glob(os.path.join(SCENES_DIR, '*.conf'))}

def split_scene(sec):
    for name, tbl in SCENES.items():
        if name != 'normal' and sec in tbl: return name, sec
    if sec in SCENES.get('normal', {}): return 'normal', sec
    if '-' in sec:
        pre, rest = sec.split('-', 1); low = pre.lower()
        if low in SCENES and rest in SCENES[low]: return low, rest
    return None, sec

def nums(d, k):
    try: return [int(x) for x in d.get(k, '').split()]
    except ValueError: return []

RX = re.compile(r'\[([A-Z0-9][A-Za-z0-9_\-]{2,40})\]\[([A-Za-z0-9_\-]+) (-?\d+)\] \{\[([A-Za-z0-9_\-]+) ([^\]]*)\]')
# 找 SIC 段（algo_type=sic），只验证输出 = target[idx]
state = {}
stat = collections.defaultdict(lambda: [0, 0, []])
with open(DUMP, errors='replace') as fh:
    for raw in fh:
        m = RX.search(raw)
        if not m: continue
        sec, sensor, temp, dev, val = m.group(1), m.group(2), int(m.group(3)), m.group(4), m.group(5).strip()
        scene, base = split_scene(sec)
        if scene is None: continue
        d = SCENES[scene].get(base)
        if d is None or d.get('algo_type') != 'sic': continue
        devspec = d.get('device', '')
        if devspec and dev not in devspec.split('+'): continue
        trig, tgt, clr = nums(d, 'trig'), nums(d, 'target'), nums(d, 'clr')
        if not trig or not tgt: continue
        key = (scene, base)
        s = state.setdefault(key, -1)
        while s + 1 < len(trig) and temp >= trig[s + 1]: s += 1
        while s >= 0 and s < len(clr) and temp < clr[s]: s -= 1
        state[key] = s
        if s < 0:
            pred = None            # 未施加
        else:
            pred = tgt[s] if s < len(tgt) else tgt[-1]
        st = stat[key]; st[0] += 1
        ok = (str(pred) == val) or (pred is None and val in ('0',))
        if ok: st[1] += 1
        elif len(st[2]) < 5:
            st[2].append((temp, s, val, pred))

print("{!s:<14} {!s:<26} {!s:>7} {!s:>7} {!s:>8}  {}".format("场景", "段", "样本", "命中", "命中率", "未命中(温度/idx/实际/预测)"))
tot = hit = 0
for key in sorted(stat, key=lambda k: -stat[k][0]):
    n, h, miss = stat[key]
    tot += n; hit += h
    print("{!s:<14} {!s:<26} {:7d} {:7d} {:7.1f}%  {}".format(key[0], key[1], n, h, 100.0*h/n, miss[:3] if miss else ""))
print(f"\n合计: {hit:d}/{tot:d} = {100.0*hit/tot if tot else 0:.2f}%")
