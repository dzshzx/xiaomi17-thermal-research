#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
import sqlite3, os

d = '/data/local/tmp/thermal_work/pk/db'

print("=" * 78)
print("=== cloud_configure.db :: GlobalFeatureTable （云控特性清单）===")
con = sqlite3.connect('file:%s?mode=ro' % os.path.join(d, 'cloud_configure.db'), uri=True)
cur = con.cursor()
rows = cur.execute("SELECT _id,userId,configureName,configureParam FROM GlobalFeatureTable ORDER BY configureName").fetchall()
print("共 %d 条\n" % len(rows))
for _id, uid, name, param in rows:
    p = str(param)
    print("  %-42s %s" % (name, p[:110] + ('…' if len(p) > 110 else '')))
con.close()

print("\n" + "=" * 78)
print("=== thermal.db :: thermal_duration ===")
con = sqlite3.connect('file:%s?mode=ro' % os.path.join(d, 'thermal.db'), uri=True)
cur = con.cursor()
rows = cur.execute("SELECT * FROM thermal_duration LIMIT 75").fetchall()
print("共 %d 行（显示前 75）" % len(rows))
for r in rows:
    print("  ", r)
con.close()
