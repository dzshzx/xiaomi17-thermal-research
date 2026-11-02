#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
import sqlite3, os, datetime, re

d = '/data/local/tmp/thermal_work/pk/db'

print("=== thermal_duration 正确解析（column0=时间戳, column1=索引, column2=时长ms, column5=tag）===")
con = sqlite3.connect('file:%s?mode=ro' % os.path.join(d, 'thermal.db'), uri=True)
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
    except Exception:
        when = t
    print("  %s  %2d 档  合计 %6.2f h  档位分布: %s" % (
        when, len(items), total / 3.6e6,
        " ".join("%d:%.1fh" % (i, du / 3.6e6) for i, du, _ in items)))
con.close()

print("\n=== user_configure.db :: misc 中与 温度/充电/热/性能 相关的键 ===")
con = sqlite3.connect('file:%s?mode=ro' % os.path.join(d, 'user_configure.db'), uri=True)
cur = con.cursor()
want = re.compile(r'bcas|temp|therm|charg|batt|cpu|perf|power_mode|boost|game|scenario|volt|cool', re.I)
rows = cur.execute("SELECT name,value FROM misc ORDER BY name").fetchall()
print("总键数 %d\n" % len(rows))
for name, value in rows:
    if want.search(name):
        v = str(value)
        print("  %-34s %s" % (name, v[:130] + ('…' if len(v) > 130 else '')))
con.close()
