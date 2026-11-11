#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
# 解析 powerkeeper 的 Thermal.xml（云控热控配置）
import json
import xml.etree.ElementTree as ET

p = '/data/local/tmp/thermal_work/pk/Thermal.xml'
tree = ET.parse(p)
root = tree.getroot()

print("=== Thermal.xml 全部键 ===")
for child in root:
    name = child.get('name')
    val = child.text or ''
    print("  {!s:<24} len={:<7d} {}".format(name, len(val), val[:60] + ('...' if len(val) > 60 else '')))

# 解析 setting_dto
m = {}
for child in root:
    m[child.get('name')] = child.text or ''

if 'setting_dto' in m:
    dto = json.loads(m['setting_dto'])
    print("\n=== setting_dto 结构 ===")
    print("  顶层键:", list(dto.keys()))
    lis = dto.get('listeners', [])
    print(f"  listeners ({len(lis):d}):")
    for i, l in enumerate(lis):
        print(f"     [{i:2d}] {l}")
    procs = dto.get('processors', [])
    print(f"  processors ({len(procs):d}):")
    for pr in procs:
        print("     {} -> groups: {}".format(pr.get('processor_name'), list(pr.get('groups', {}).keys())))
    sc = dto.get('scenarios', [])
    print(f"  scenarios: {len(sc):d} 条")
    print("\n  === 场景定义（id | 名称 | define 向量）===")
    for s in sc:
        d = s.get('define', [])
        print("   id={!s:<5} {!s:<32} {}".format(s.get('id'), s.get('scenario_name'), d))
