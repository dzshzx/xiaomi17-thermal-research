#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""双模型对比：无状态查表 vs 带迟滞状态机，喂同一份 dump，逐段统计。"""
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
res = collections.defaultdict(lambda: {'n': 0, 'stat': 0, 'hyst': 0})
state = {}

with open(DUMP, errors='replace') as fh:
    for raw in fh:
        m = RX.search(raw)
        if not m: continue
        sec, sensor, temp, dev, val = m.group(1), m.group(2), int(m.group(3)), m.group(4), m.group(5).strip()
        scene, base = split_scene(sec)
        if scene is None: continue
        d = SCENES[scene].get(base)
        if d is None: continue
        devspec = d.get('device', '')
        if devspec and dev not in devspec.split('+'): continue
        if '+' in d.get('target', '') or d.get('algo_type') == 'sic': continue
        trig, tgt, clr = nums(d, 'trig'), nums(d, 'target'), nums(d, 'clr')
        if not trig or not tgt: continue
        key = (scene, base)
        st = res[key]; st['n'] += 1

        # 模型 A：无状态查表
        best = None
        for i, t in enumerate(trig):
            if temp >= t: best = i
        pA = None if best is None else (tgt[0] if len(tgt) == 1 else (tgt[best] if best < len(tgt) else tgt[-1]))
        # "未施加" 用 0 代表
        okA = (str(pA) == val) or (pA is None and val in ('0',))
        if okA: st['stat'] += 1

        # 模型 B：带迟滞
        s = state.setdefault(key, -1)
        while s + 1 < len(trig) and temp >= trig[s + 1]: s += 1
        while s >= 0 and s < len(clr) and temp < clr[s]: s -= 1
        state[key] = s
        pB = None if s < 0 else (tgt[s] if s < len(tgt) else tgt[-1])
        okB = (str(pB) == val) or (pB is None and val in ('0',))
        if okB: st['hyst'] += 1

print("{!s:<12} {!s:<26} {!s:>6} {!s:>10} {!s:>10}".format("场景", "段落", "样本", "无状态", "带迟滞"))
tn = ta = tb = 0
for key in sorted(res, key=lambda k: -res[k]['n']):
    st = res[key]
    if st['n'] < 3: continue
    tn += st['n']; ta += st['stat']; tb += st['hyst']
    print("{!s:<12} {!s:<26} {:6d} {:9.1f}% {:9.1f}%".format(key[0], key[1], st['n'],
          100.0*st['stat']/st['n'], 100.0*st['hyst']/st['n']))
print(f"\n合计: {tn:d} 样本   无状态 {100.0*ta/tn:.2f}%   带迟滞 {100.0*tb/tn:.2f}%")
