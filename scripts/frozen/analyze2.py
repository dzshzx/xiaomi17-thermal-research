#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
# 1) 各物理传感器对虚拟体感温度的贡献
# 2) 表 -> 实测 逐点验证
import re
import sys

ORDER = ["pa_therm1","charger_therm","pa_therm2","quiet_therm","wifi_therm","battery","cpu_therm"]
W = {
 "FRONT": ([-182,-80,80,1082,-360,35,340], 1704),
 "BACK":  ([-115,-138,124,775,-265,209,373], 212),
 "LEFT":  ([-215,-3,516,866,-369,-30,82], 3779),
 "RIGHT": ([-130,-99,48,1140,-318,30,251], 1191),
 "TOP":   ([-195,-13,350,1065,-356,-74,84], 3290),
}

def field(line, name):
    m = re.search(rf'\[{re.escape(name)} (-?\d+)\]', line)
    return int(m.group(1)) if m else None

rows = []
with open(sys.argv[1], errors="replace") as fh:
    for line in fh:
        m = re.search(r'\[VIRTUAL-SENSOR-FORMULA (\d+)\]', line)
        if not m:
            continue
        actual = int(m.group(1))
        vals = {n: field(line, n) for n in ORDER}
        if any(v is None for v in vals.values()):
            continue
        rows.append((actual, vals))

print("样本数:", len(rows))

# ---- 1) 贡献分析：用平均传感器值算各方位的加权项 ----
avg = {n: sum(v[n] for _, v in rows)/len(rows) for n in ORDER}
print("\n各传感器平均值(0.001°C):")
for n in ORDER:
    print(f"  {n!s:<14} {avg[n]:8.1f}  ({avg[n]/1000:.2f}°C)")

print("\n各方位的加权贡献（占虚拟值比例，按 |贡献| 排序）:")
for name, (wts, comp) in W.items():
    contrib = [(n, avg[n]*w/1000.0) for n, w in zip(ORDER, wts)]
    total = sum(c for _, c in contrib) + comp
    contrib.sort(key=lambda x: -abs(x[1]))
    print(f"\n  [{name}]  合成值≈{total:.0f} (含comp {comp:d})")
    for n, c in contrib[:4]:
        print(f"     {n!s:<14} {c:+8.0f}  ({100.0*c/total if total else 0:+.1f}%)")

# ---- 2) 表 -> 实测验证 ----
# SS-CPU0 的 trig/target（decrypt.txt）
TRIG = [25000,34000,37000,39000,40000,41000,42000,43000,44000,45000,46000,47000,48000,49000,50000]
TGT0 = [2745600,2745600,2361600,2227200,2227200,1670400,1670400,1555200,1555200,1324800,1324800,1113600,1113600,1113600,1113600]
TGT6 = [2668800,2438400,1862400,1497600,1267200,1267200,1267200,1132800,1132800,1267200,1267200,1017600,1017600,1017600,1017600]

def expected(vtemp, tgt):
    idx = 0
    for i, t in enumerate(TRIG):
        if vtemp >= t:
            idx = i
    return tgt[idx]

print("\n\n表 -> 实测 验证（VIRTUAL-SENSOR-FORMULA 每升高一档，预期 target）:")
print("{!s:<8} {!s:<10} {!s:<10} {!s:<10}".format("虚拟温度", "预期cpu0", "预期cpu6", "档位"))
seen = set()
for actual, _ in rows:
    e0, e6 = expected(actual, TGT0), expected(actual, TGT6)
    key = (e0, e6)
    if key not in seen:
        seen.add(key)
        print(f"{actual:<8d} {e0:<10d} {e6:<10d}")
