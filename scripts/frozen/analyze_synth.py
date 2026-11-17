#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
import re
import sys

W = {
 "FRONT": ([-182,-80,80,1082,-360,35,340], 1704),
 "BACK":  ([-115,-138,124,775,-265,209,373], 212),
 "LEFT":  ([-215,-3,516,866,-369,-30,82], 3779),
 "RIGHT": ([-130,-99,48,1140,-318,30,251], 1191),
 "TOP":   ([-195,-13,350,1065,-356,-74,84], 3290),
}
ORDER = ["pa_therm1","charger_therm","pa_therm2","quiet_therm","wifi_therm","battery","cpu_therm"]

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

print("可用样本:", len(rows))
stats = {k: [0.0, 0.0] for k in list(W) + ["MAX", "AVG"]}

for actual, vals in rows:
    preds = {}
    for name, (wts, comp) in W.items():
        preds[name] = sum(vals[n] * w for n, w in zip(ORDER, wts)) / 1000.0 + comp
    preds["MAX"] = max(preds[n] for n in W)
    preds["AVG"] = sum(preds[n] for n in W) / len(W)
    for k, v in preds.items():
        stats[k][0] += v - actual
        stats[k][1] += (v - actual) ** 2

n = len(rows)
print("\n{!s:<8} {!s:>12} {!s:>12} {!s:>14}".format("假设", "平均误差", "RMSE", "偏差(°C)"))
for k in list(W) + ["MAX", "AVG"]:
    me = stats[k][0] / n
    print(f"{k!s:<8} {me:12.1f} {(stats[k][1]/n)**0.5:12.1f} {me/1000.0:14.3f}")

print("\n前 3 样本明细:")
for actual, vals in rows[:3]:
    preds = {name: sum(vals[n2]*w for n2, w in zip(ORDER, wts))/1000.0 + comp
             for name, (wts, comp) in W.items()}
    print(f"  实际={actual:d} | " + " ".join(f"{k[:1]}={preds[k]:.0f}" for k in W))
