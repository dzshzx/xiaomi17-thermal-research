#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
import re
import zipfile

for apk, label in [('/data/local/tmp/thermal_work/pk/PowerKeeper.apk', 'PowerKeeper')]:
    z = zipfile.ZipFile(apk)
    for info in z.infolist():
        if not info.filename.endswith('.dex'):
            continue
        d = z.read(info.filename)
        strs = sorted({m.group().decode('utf-8', 'replace')
                          for m in re.finditer(rb'[\x20-\x7e]{6,240}', d)})
        print("=" * 74)
        print(f"=== {label} / {info.filename} ：URL 与端点 ===")
        for s in strs:
            if re.search(r'https?://|\.xiaomi\.com|\.miui\.com|mistat|/api/', s, re.IGNORECASE):
                print("   ", s[:180])
        print("\n=== 云控数据文件路径 ===")
        for s in strs:
            if re.search(r'/data/(mqsas|system|data)|\.json$|\.xml$', s) and re.search(r'cloud|mqsas|power', s, re.IGNORECASE):
                print("   ", s[:180])
