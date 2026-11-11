#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
import datetime
import os
import re
import sqlite3

d = '/data/local/tmp/thermal_work/pk/db'

print("=== thermal_duration 正确解析（column0=时间戳, column1=索引, column2=时长ms, column5=tag）===")
con = sqlite3.connect('file:{}?mode=ro'.format(os.path.join(d, 'thermal.db')), uri=True)
cur = con.cursor()
rows = cur.execute("SELECT column0,column1,column2,column5 FROM thermal_duration").fetchall()
groups = {}
for t, idx, dur, tag in rows:
    groups.setdefault(str(t), []).append((int(idx), int(dur), tag))
for t in sorted(groups, key=lambda x: int(x) if x.isdigit() else 0):
    items = sorted(groups[t])
    total = sum(x[1] for x in items)
    try:
        when = datetime.datetime.fromtimestamp(int(t) / 1000).strftime('%Y-%m-%d %H:%M')
    except (TypeError, ValueError, OverflowError, OSError):
        when = t
    print("  {}  {:2d} 档  合计 {:6.2f} h  档位分布: {}".format(
        when, len(items), total / 3.6e6,
        " ".join(f"{i:d}:{du / 3.6e6:.1f}h" for i, du, _ in items)))
con.close()

print("\n=== user_configure.db :: misc 中与 温度/充电/热/性能 相关的键 ===")
con = sqlite3.connect('file:{}?mode=ro'.format(os.path.join(d, 'user_configure.db')), uri=True)
cur = con.cursor()
want = re.compile(r'bcas|temp|therm|charg|batt|cpu|perf|power_mode|boost|game|scenario|volt|cool', re.IGNORECASE)
rows = cur.execute("SELECT name,value FROM misc ORDER BY name").fetchall()
print(f"总键数 {len(rows):d}\n")
for name, value in rows:
    if want.search(name):
        v = str(value)
        print("  {!s:<34} {}".format(name, v[:130] + ('…' if len(v) > 130 else '')))
con.close()
