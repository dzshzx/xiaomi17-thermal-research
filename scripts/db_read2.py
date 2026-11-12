#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
import datetime
import os
import sqlite3

d = '/data/local/tmp/thermal_work/pk/db'

def ts(ms):
    try:
        return datetime.datetime.fromtimestamp(int(ms) / 1000).strftime('%Y-%m-%d %H:%M:%S')
    except (TypeError, ValueError, OverflowError, OSError):
        return str(ms)

print("=== 时间戳换算 ===")
print("  lastUpdated(cloud_configure) 1791134552760 ->", ts(1791134552760))
print("  thermal_duration 首组 1790590031299 ->", ts(1790590031299))
print("  现在 ->", datetime.datetime.now().strftime('%Y-%m-%d %H:%M:%S'))

print("\n=== thermal_duration 按时间戳分组统计 ===")
con = sqlite3.connect('file:{}?mode=ro'.format(os.path.join(d, 'thermal.db')), uri=True)
cur = con.cursor()
rows = cur.execute("SELECT column1, column2, column3, column5 FROM thermal_duration").fetchall()
groups = {}
for t, idx, dur, tag in rows:
    groups.setdefault(t, []).append((idx, dur, tag))
for t in sorted(groups):
    items = sorted(groups[t])
    total = sum(int(x[1]) for x in items)
    print(f"  {ts(t)}  组内 {len(items):d} 条  合计 {total / 3.6e6:.1f} 小时  tag={items[0][2]}")
con.close()

print("\n=== user_configure.db :: misc (134 行) ===")
con = sqlite3.connect('file:{}?mode=ro'.format(os.path.join(d, 'user_configure.db')), uri=True)
cur = con.cursor()
for r in cur.execute("SELECT name,value FROM misc ORDER BY name LIMIT 60"):
    v = str(r[1])
    print("  {!s:<38} {}".format(r[0], v[:90] + ('…' if len(v) > 90 else '')))
con.close()
