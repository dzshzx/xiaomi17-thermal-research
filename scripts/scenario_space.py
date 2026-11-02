#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""场景决策空间分析：
1) 用树遍历（算法原样）与"最大 id 兼容"模型对比，验证等价性
2) 枚举可达场景：哪些 define 真的能赢
"""
import xml.etree.ElementTree as ET
import json, random, collections, sys

THERMAL_XML = 'Thermal.xml'
root = ET.parse(THERMAL_XML).getroot()
m = {c.get('name'): (c.text or '') for c in root}
dto = json.loads(m['setting_dto'])
LISTENERS = dto['listeners']
SCENARIOS = dto['scenarios']
INT_MIN = -2**31

class Node:
    __slots__ = ('children', 'sid')
    def __init__(self):
        self.children = {}; self.sid = None

TREE = Node()
for s in SCENARIOS:
    n = TREE
    for v in s['define']:
        n = n.children.setdefault(v, Node())
    n.sid = int(s['id'])

def traverse(node, e, d=0):
    if node is None: return INT_MIN
    if not node.children: return node.sid if node.sid is not None else INT_MIN
    a = traverse(node.children.get(e[d]), e, d + 1)
    b = traverse(node.children.get(0), e, d + 1)
    return max(a, b)

# 模型：结果 = max{ id : define 各维 0 或等于 state }
DEFS = [(int(s['id']), s['define'], s['scenario_name']) for s in SCENARIOS]
def model(e):
    best = INT_MIN
    for sid, df, _ in DEFS:
        ok = True
        for i, v in enumerate(df):
            if v != 0 and v != e[i]:
                ok = False; break
        if ok and sid > best:
            best = sid
    return best

# 1) 等价性验证（随机采样）
domains = []
for i in range(13):
    vals = sorted({s['define'][i] for s in SCENARIOS})
    domains.append(vals)
random.seed(42)
mismatch = 0
for _ in range(200000):
    e = [random.choice(domains[i]) for i in range(13)]
    if traverse(TREE, e) != model(e):
        mismatch += 1
        if mismatch <= 3:
            print("  不一致: state=%s tree=%s model=%s" % (e, traverse(TREE, e), model(e)))
print("等价性验证: 200000 随机样本，不一致 %d 个" % mismatch)

# 2) 可达性：对每个 define，构造"最能命中它"的状态，看它是否胜出
print("\n=== 各场景可达性（构造状态使该 define 完全匹配，看谁赢）===")
reach = collections.Counter()
win = collections.defaultdict(list)
for sid, df, name in DEFS:
    # 构造状态：define 非 0 处取该值；0 处取一个"不会额外命中高 id 场景"的值
    e = []
    for i, v in enumerate(df):
        if v != 0:
            e.append(v)
        else:
            # 取一个不出现在任何 define 第 i 位的值（最保守：不能取到，就用 0 是不行的，
            # 因为 0 在别人 define 里是通配；这里选一个会被 0 分支吸收的值）
            cand = [x for x in domains[i] if x != 0]
            e.append(cand[0] if cand else 0)
    w = traverse(TREE, e)
    reach[w] += 1
    win[w].append((sid, name))

print("被命中的 id（按次数）:")
for k in sorted(reach, reverse=True):
    names = [n for _, n in win[k]][:4]
    print("  id=%-5d 命中 %2d 次   例: %s" % (k, reach[k], ", ".join(names)))

# 3) 哪些 define 从未胜出（被更高 id 遮蔽）
never = []
for sid, df, name in DEFS:
    found = False
    # 穷举该 define 的 0 位置的所有组合（限制规模）
    free = [i for i, v in enumerate(df) if v == 0]
    if len(free) > 10:
        found = None   # 太大，跳过
    else:
        for combo in __import__('itertools').product(*[domains[i] for i in free]):
            e = list(df)
            for idx, val in zip(free, combo):
                e[idx] = val
            if traverse(TREE, e) == sid:
                found = True; break
    if found is False:
        never.append((sid, name))
print("\n=== 从未胜出的场景（被更高 id 遮蔽）===")
print("  共 %d 条" % len(never))
for sid, name in never[:25]:
    print("    id=%-5d %s" % (sid, name))
