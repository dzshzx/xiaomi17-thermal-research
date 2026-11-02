#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
import zipfile, re

for apk, label in [('/data/local/tmp/thermal_work/pk/PowerKeeper.apk', 'PowerKeeper')]:
    z = zipfile.ZipFile(apk)
    for info in z.infolist():
        if not info.filename.endswith('.dex'):
            continue
        d = z.read(info.filename)
        strs = sorted(set(m.group().decode('utf-8', 'replace')
                          for m in re.finditer(rb'[\x20-\x7e]{6,240}', d)))
        print("=" * 74)
        print("=== %s / %s ：URL 与端点 ===" % (label, info.filename))
        for s in strs:
            if re.search(r'https?://|\.xiaomi\.com|\.miui\.com|mistat|/api/', s, re.I):
                print("   ", s[:180])
        print("\n=== 云控数据文件路径 ===")
        for s in strs:
            if re.search(r'/data/(mqsas|system|data)|\.json$|\.xml$', s) and re.search(r'cloud|mqsas|power', s, re.I):
                print("   ", s[:180])
