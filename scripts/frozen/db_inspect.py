#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
# 分析 powerkeeper 的 sqlite 库
import os
import sqlite3
import sys

d = '/data/local/tmp/thermal_work/pk/db'
targets = sys.argv[1:] or ['cloud_configure.db', 'thermal.db', 'user_configure.db',
                           'mqsas.db', 'powerchecker.db', 'customerpowerchecker.db',
                           'highrefreshrate.db', 'third_party_diagdata.db']

for t in targets:
    p = os.path.join(d, t)
    if not os.path.exists(p):
        print("!! 不存在:", t); continue
    print("\n" + "=" * 70)
    print(f"=== {t} ({os.path.getsize(p):d} 字节) ===")
    try:
        con = sqlite3.connect(f'file:{p}?mode=ro', uri=True)
        cur = con.cursor()
        tabs = [r[0] for r in cur.execute(
            "SELECT name FROM sqlite_master WHERE type='table' ORDER BY name")]
        print(f"表 ({len(tabs):d}): {tabs}")
        for tb in tabs:
            try:
                n = cur.execute(f"SELECT COUNT(*) FROM '{tb}'").fetchone()[0]
            except sqlite3.Error:
                n = '?'
            cols = [r[1] for r in cur.execute(f"PRAGMA table_info('{tb}')")]
            print(f"\n  [{tb}] 行数={n}")
            print(f"    列: {cols}")
        con.close()
    except sqlite3.Error as e:
        print("  打开失败:", e)
