#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""按场景前缀分别验证：表预测 vs thermal.dump 实际输出。

段名规则：normal 场景无前缀（如 SS-CPU0）；其它场景带前缀（如 VIDEO-SS-CPU0）。
"""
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
                cur = m.group(1).strip()
                secs[cur] = {}
                continue
            if cur is None or '\t' not in line:
                continue
            k, _, v = line.partition('\t')
            secs[cur][k.strip()] = v.strip()
    return secs

# 场景名 -> 表
SCENES = {}
for p in sorted(glob.glob(os.path.join(SCENES_DIR, '*.conf'))):
    name = os.path.basename(p)[:-5]
    SCENES[name] = parse_sections(p)
SCENES['normal'] = parse_sections(os.path.join(SCENES_DIR, 'normal.conf'))
print("已加载场景表: {}\n".format(', '.join(sorted(SCENES))))

# 前缀 -> 场景名（dump 中的段名前缀）
def split_scene(sec):
    if sec in SCENES.get('normal', {}):
        return 'normal', sec
    if '-' in sec:
        pre, rest = sec.split('-', 1)
        low = pre.lower()
        if low in SCENES:
            return low, rest
    return None, sec

def predict(secs, sec, temp):
    d = secs.get(sec)
    if not d:
        return None
    trig = d.get('trig', '').split()
    tgt = d.get('target', '').split()
    if not trig or not tgt:
        return None
    try:
        trig = [int(x) for x in trig]
    except ValueError:
        return None
    best = None
    for i, t in enumerate(trig):
        if temp >= t:
            best = i
    if best is None:
        return None
    if len(tgt) == 1:
        return tgt[0]
    return tgt[best] if best < len(tgt) else tgt[-1]

# 只验证"单值输出"的段落；多设备串（含 +）与 PID 段单独统计
RX = re.compile(r'\[([A-Z0-9][A-Za-z0-9_\-]{2,40})\]\[([A-Za-z0-9_\-]+) (-?\d+)\] \{\[([A-Za-z0-9_\-]+) ([^\]]*)\]')

stats = collections.defaultdict(lambda: [0, 0, []])
skipped = collections.Counter()
with open(DUMP, errors='replace') as fh:
    for raw in fh:
        m = RX.search(raw)
        if not m:
            continue
        sec, sensor, temp, dev, val = m.group(1), m.group(2), int(m.group(3)), m.group(4), m.group(5).strip()
        scene, base = split_scene(sec)
        if scene is None:
            skipped['未知场景:' + sec] += 1
            continue
        d = SCENES[scene].get(base)
        if d is None:
            skipped[f'{scene} 无此段:{base}'] += 1
            continue
        devspec = d.get('device', '')
        if devspec and dev not in devspec.split('+'):
            skipped[f'设备不匹配:{base}'] += 1
            continue
        if '+' in d.get('target', '') or 'reverse' in d or d.get('algo_type') == 'sic':
            skipped[f'特殊段(PID/多设备/reverse):{base}'] += 1
            continue
        pred = predict(SCENES[scene], base, temp)
        if pred is None:
            skipped[f'低于阈值(不施加):{base}'] += 1
            continue
        st = stats[(scene, base)]
        st[0] += 1
        if str(pred) == str(val):
            st[1] += 1
        elif len(st[2]) < 3:
            st[2].append((temp, val, pred))

print("{!s:<12} {!s:<26} {!s:>7} {!s:>7} {!s:>8}  {}".format("场景", "段落", "样本", "命中", "命中率", "未命中(温度/实际/预测)"))
tot = hit = 0
for (scene, base) in sorted(stats, key=lambda x: (-stats[x][0])):
    n, h, miss = stats[(scene, base)]
    tot += n; hit += h
    if n < 3:
        continue
    print("{!s:<12} {!s:<26} {:7d} {:7d} {:7.1f}%  {}".format(scene, base, n, h, 100.0*h/n, miss if miss else ""))
print(f"\n合计(样本>=3的段): {hit:d}/{tot:d} = {100.0*hit/tot if tot else 0:.1f}%")
print("\n--- 跳过项统计 ---")
for k, v in skipped.most_common(12):
    print(f"  {k!s:<40} {v:d}")
