#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""最终分析：可达场景集 + 遮蔽关系（用随机搜索，覆盖自由维过多的情形）。"""
import collections
import json
import random
import xml.etree.ElementTree as ET

root = ET.parse('Thermal.xml').getroot()
m = {c.get('name'): (c.text or '') for c in root}
dto = json.loads(m['setting_dto'])
LISTENERS = dto['listeners']
SCENARIOS = dto['scenarios']

DEFS = [(int(s['id']), list(s['define']), s['scenario_name']) for s in SCENARIOS]
domains = [sorted({s['define'][i] for s in SCENARIOS}) for i in range(13)]

def winner(e):
    best = -2**31
    for sid, df, _ in DEFS:
        ok = True
        for i, v in enumerate(df):
            if v and v != e[i]:
                ok = False; break
        if ok and sid > best:
            best = sid
    return best

random.seed(7)
canwin = set()
for sid, df, name in DEFS:
    found = False
    for _ in range(4000):
        e = []
        for i, v in enumerate(df):
            e.append(v if v else random.choice(domains[i]))
        if winner(e) == sid:
            found = True; break
    if found:
        canwin.add(sid)

allids = sorted({sid for sid, _, _ in DEFS})
never = [i for i in allids if i not in canwin]
print(f"场景 id 总数: {len(allids):d}")
print(f"可胜出（可达）: {len(canwin):d}")
print(f"从未胜出（被遮蔽）: {len(never):d}")
print()
print("可达 id:", canwin)
print()
print("被遮蔽 id:", never)

# 被遮蔽的原因：是否存在更高 id 的 define 完全覆盖它
print("\n=== 遮蔽归因（前 12 条）===")
byid = collections.defaultdict(list)
for sid, df, name in DEFS:
    byid[sid].append((df, name))
cnt = 0
for sid in never:
    for df, name in byid[sid]:
        # 找一个更高 id 的 define H，使 df 的约束被 H 蕴含（df[i]!=0 → H[i]==df[i] 或 H[i]==0）
        culprits = []
        for hid, hdefs in byid.items():
            if hid <= sid: continue
            for hdf, hname in hdefs:
                implied = all((hdf[i] == 0 or hdf[i] == df[i]) for i in range(13))
                if implied:
                    culprits.append((hid, hname))
        if culprits:
            print(f"  id={sid:<5d} {name!s:<28} 被 id={culprits[0][0]:<5d} {culprits[0][1]} 覆盖")
            cnt += 1
            break
    if cnt >= 12: break
