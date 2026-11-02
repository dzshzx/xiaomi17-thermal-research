#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
# 从 PowerKeeper 的 dex 中提取 thermal 相关字符串及上下文
import zipfile, re

z = zipfile.ZipFile('/data/local/tmp/thermal_work/pk/PowerKeeper.apk')
for info in z.infolist():
    if not info.filename.endswith('.dex'):
        continue
    d = z.read(info.filename)
    print("=== %s (%d 字节) ===" % (info.filename, len(d)))
    strs = []
    for m in re.finditer(rb'[\x20-\x7e]{4,200}', d):
        strs.append((m.start(), m.group().decode('utf-8', 'replace')))
    print("可打印串 %d 条\n" % len(strs))

    pats = ['foreground_app_name', 'app_switch', 'thermal_message', 'perf_turbo_type',
            'sconfig', 'thermal_log', 'thermal-', 'is_cloud', 'cloud']
    for p in pats:
        hits = [s for _, s in strs if p in s]
        uniq = sorted(set(hits))
        print("### %s  (%d 命中, %d 去重)" % (p, len(hits), len(uniq)))
        for s in uniq[:14]:
            print("    %s" % s[:150])
        print()

    # 找出形如 /sys/class/thermal/... 的完整路径
    print("### 全部 /sys/... 路径")
    for _, s in strs:
        if s.startswith('/sys/') or s.startswith('/proc/'):
            print("    %s" % s[:140])
