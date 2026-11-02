#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
import zipfile, re

z = zipfile.ZipFile('/data/local/tmp/thermal_work/pk/PowerKeeper.apk')
d = z.read('classes.dex')
strs = [m.group().decode('utf-8', 'replace') for m in re.finditer(rb'[\x20-\x7e]{5,220}', d)]
uniq = sorted(set(strs))

def show(title, pat, limit=40):
    print("\n" + "=" * 72)
    print("### %s" % title)
    hits = [s for s in uniq if re.search(pat, s, re.I)]
    print("命中 %d 条（去重）" % len(hits))
    for s in hits[:limit]:
        print("   ", s[:170])

show("thermal 切换 / socket / 全局模式", r'thermal[-_](switch|global|perfd|recv|send|socket)')
show("scene / scenario / 场景", r'scenario|foreground_group|top_activity')
show("cloud control 相关", r'cloud_control|is_cloud|cloudControl')
show("IEC", r'\bIEC\b|IECtest|IECKill')
show("BCAS", r'bcas')
show("thermal_ 配置键", r'^thermal_')
