#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
# 分析 powerkeeper 的 sqlite 库
import sqlite3, os, sys

d = '/data/local/tmp/thermal_work/pk/db'
targets = sys.argv[1:] or ['cloud_configure.db', 'thermal.db', 'user_configure.db',
                           'mqsas.db', 'powerchecker.db', 'customerpowerchecker.db',
                           'highrefreshrate.db', 'third_party_diagdata.db']

for t in targets:
    p = os.path.join(d, t)
    if not os.path.exists(p):
        print("!! 不存在:", t); continue
    print("\n" + "=" * 70)
    print("=== %s (%d 字节) ===" % (t, os.path.getsize(p)))
    try:
        con = sqlite3.connect('file:%s?mode=ro' % p, uri=True)
        cur = con.cursor()
        tabs = [r[0] for r in cur.execute(
            "SELECT name FROM sqlite_master WHERE type='table' ORDER BY name")]
        print("表 (%d): %s" % (len(tabs), tabs))
        for tb in tabs:
            try:
                n = cur.execute("SELECT COUNT(*) FROM '%s'" % tb).fetchone()[0]
            except Exception as e:
                n = '?'
            cols = [r[1] for r in cur.execute("PRAGMA table_info('%s')" % tb)]
            print("\n  [%s] 行数=%s" % (tb, n))
            print("    列: %s" % cols)
        con.close()
    except Exception as e:
        print("  打开失败:", e)
