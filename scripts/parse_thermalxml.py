#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
# 解析 powerkeeper 的 Thermal.xml（云控热控配置）
import xml.etree.ElementTree as ET
import json, sys

p = '/data/local/tmp/thermal_work/pk/Thermal.xml'
tree = ET.parse(p)
root = tree.getroot()

print("=== Thermal.xml 全部键 ===")
for child in root:
    name = child.get('name')
    val = child.text or ''
    print("  %-24s len=%-7d %s" % (name, len(val), val[:60] + ('...' if len(val) > 60 else '')))

# 解析 setting_dto
m = {}
for child in root:
    m[child.get('name')] = child.text or ''

if 'setting_dto' in m:
    dto = json.loads(m['setting_dto'])
    print("\n=== setting_dto 结构 ===")
    print("  顶层键:", list(dto.keys()))
    lis = dto.get('listeners', [])
    print("  listeners (%d):" % len(lis))
    for i, l in enumerate(lis):
        print("     [%2d] %s" % (i, l))
    procs = dto.get('processors', [])
    print("  processors (%d):" % len(procs))
    for pr in procs:
        print("     %s -> groups: %s" % (pr.get('processor_name'), list(pr.get('groups', {}).keys())))
    sc = dto.get('scenarios', [])
    print("  scenarios: %d 条" % len(sc))
    print("\n  === 场景定义（id | 名称 | define 向量）===")
    for s in sc:
        d = s.get('define', [])
        print("   id=%-5s %-32s %s" % (s.get('id'), s.get('scenario_name'), d))
