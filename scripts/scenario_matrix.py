#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""复算 powerkeeper 的场景匹配算法，并导出完整对照表。

算法（来自 smali 反编译，见 docs/scenario-switching.md）：
  addScenario(id, define[13]):
      node = root
      for v in define: node = node.children.setdefault(v, new Node())
      node.id = id
  traverse(node, depth):
      if node is None: return INT_MIN
      if not node.children: return node.id          # 叶子
      return max(traverse(node.children.get(elements[depth])),
                 traverse(node.children.get(0)))
"""
import xml.etree.ElementTree as ET
import json, sys, itertools, collections

THERMAL_XML = sys.argv[1] if len(sys.argv) > 1 else '/data/local/tmp/thermal_work/pk/Thermal.xml'

root = ET.parse(THERMAL_XML).getroot()
m = {c.get('name'): (c.text or '') for c in root}
dto = json.loads(m['setting_dto'])
LISTENERS = dto['listeners']
SCENARIOS = dto['scenarios']
INT_MIN = -2**31

print("listeners (%d): %s" % (len(LISTENERS), LISTENERS))
print("scenarios: %d 条" % len(SCENARIOS))

class Node:
    __slots__ = ('children', 'sid')
    def __init__(self):
        self.children = {}
        self.sid = None

def build(scenarios):
    root = Node()
    for s in scenarios:
        node = root
        for v in s['define']:
            node = node.children.setdefault(v, Node())
        node.sid = int(s['id'])
    return root

TREE = build(SCENARIOS)

def traverse(node, elements, depth=0):
    if node is None:
        return INT_MIN
    if not node.children:
        return node.sid if node.sid is not None else INT_MIN
    st = elements[depth]
    a = traverse(node.children.get(st), elements, depth + 1)
    b = traverse(node.children.get(0), elements, depth + 1)
    return max(a, b)

# ---- 校验：用运行时观测过的两个状态向量 ----
print("\n=== 校验（对照 dumpsys 实测）===")
# 03:16 观测：FG=15 TopActivity=97 Screen=98 Satellite=99 Camera=99 FW=99 SF=2 PowerMode=99
#            IEC=99 Demo=99 LowTemp=0 SPTM=99 Rev=99  → 期望 7
obs1 = [15, 97, 98, 99, 99, 99, 2, 99, 99, 99, 0, 99, 99]
# 03:19 观测：Screen=99，其余同 → 期望 0
obs2 = [15, 97, 99, 99, 99, 99, 2, 99, 99, 99, 0, 99, 99]
for name, e, exp in (("观测A(FG=15,Screen=98)", obs1, 7), ("观测B(FG=15,Screen=99)", obs2, 0)):
    got = traverse(TREE, e)
    print("  %-26s 复算=%-4s 实测=%-4s %s" % (name, got, exp, "OK" if got == exp else "NG"))

# ---- 导出完整对照表 ----
byid = collections.defaultdict(list)
for s in SCENARIOS:
    byid[int(s['id'])].append((s['scenario_name'], s['define']))

out = []
out.append("id|scenario_name|define[13]|约束的监听器(位置=值)")
for sid in sorted(byid):
    for name, define in byid[sid]:
        cons = " ".join("%s=%s" % (LISTENERS[i], v)
                        for i, v in enumerate(define) if v != 0)
        out.append("%d|%s|%s|%s" % (sid, name, ",".join(str(x) for x in define), cons or "(全通配)"))

with open('/data/local/tmp/thermal_work/scenario_table.txt', 'w') as f:
    f.write("\n".join(out) + "\n")
print("\n已导出 %d 行 -> scenario_table.txt" % (len(out) - 1))

# ---- 统计：各监听器被约束的频次与取值域 ----
print("\n=== 各监听器的取值域（出现在 define 中的值）===")
dom = collections.defaultdict(collections.Counter)
for s in SCENARIOS:
    for i, v in enumerate(s['define']):
        dom[i][v] += 1
for i, L in enumerate(LISTENERS):
    vals = sorted(dom[i])
    print("  [%2d] %-20s 取值: %s" % (i, L, vals))
