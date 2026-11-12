#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
import os
import sqlite3

d = '/data/local/tmp/thermal_work/pk/db'

print("=" * 78)
print("=== cloud_configure.db :: GlobalFeatureTable （云控特性清单）===")
con = sqlite3.connect('file:{}?mode=ro'.format(os.path.join(d, 'cloud_configure.db')), uri=True)
cur = con.cursor()
rows = cur.execute("SELECT _id,userId,configureName,configureParam FROM GlobalFeatureTable ORDER BY configureName").fetchall()
print(f"共 {len(rows):d} 条\n")
for _id, uid, name, param in rows:
    p = str(param)
    print("  {!s:<42} {}".format(name, p[:110] + ('…' if len(p) > 110 else '')))
con.close()

print("\n" + "=" * 78)
print("=== thermal.db :: thermal_duration ===")
con = sqlite3.connect('file:{}?mode=ro'.format(os.path.join(d, 'thermal.db')), uri=True)
cur = con.cursor()
rows = cur.execute("SELECT * FROM thermal_duration LIMIT 75").fetchall()
print(f"共 {len(rows):d} 行（显示前 75）")
for r in rows:
    print("  ", r)
con.close()
