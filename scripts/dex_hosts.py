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
strs = sorted(set(m.group().decode('utf-8', 'replace') for m in re.finditer(rb'[\x20-\x7e]{6,240}', d)))

print("=== 全部含 miui.com / xiaomi 的主机 ===")
hosts = set()
for s in strs:
    for m in re.finditer(r'https?://([A-Za-z0-9._-]+)', s):
        hosts.add(m.group(1))
for h in sorted(hosts):
    print("   ", h)

print("\n=== 云控 config API 上下文 ===")
for s in strs:
    if re.search(r'detail/config|lastUseful|writeBack|/api/v1/token', s):
        print("   ", s[:180])

print("\n=== cloud control 常量名（CLOUD_ / FUNC_）===")
for s in strs:
    if re.match(r'^[A-Z][A-Z0-9_]{6,60}$', s) and re.search(r'CLOUD|FUNC_|THERMAL|SCENARIO', s):
        print("   ", s)
