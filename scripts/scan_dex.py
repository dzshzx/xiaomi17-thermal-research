#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
# 在 dex/jar/二进制中搜索关键词（区分 UTF-8 与 UTF-16LE 文本）
import sys, zipfile, re, io

def scan_bytes(data, label, pats):
    hits = {}
    for name, pat in pats.items():
        b1 = pat.encode('utf-8')
        b2 = pat.encode('utf-16-le')
        n = data.count(b1) + data.count(b2)
        if n:
            hits[name] = n
    return hits

pats = {
    "foreground_app_name": "foreground_app_name",
    "scene_app": "scene_app",
    "scene_info": "scene_info",
    "thermal_message": "thermal_message",
    "thermal_log": "thermal_log",
    "boost_perapp": "boost_perapp",
    "app_switch": "app_switch",
    "config_track": "config_track",
    "thermal-": "thermal-",
}

target = sys.argv[1]
results = {}

if target.endswith('.jar') or target.endswith('.apk') or target.endswith('.zip'):
    with zipfile.ZipFile(target) as z:
        for info in z.infolist():
            if info.filename.endswith(('.dex', '.xml', '.arsc', '.json', '.txt')):
                data = z.read(info.filename)
                h = scan_bytes(data, info.filename, pats)
                if h:
                    results[info.filename] = h
else:
    data = open(target, 'rb').read()
    h = scan_bytes(data, target, pats)
    if h:
        results[target] = h

if not results:
    print("无命中")
for f, h in results.items():
    print("=== %s ===" % f)
    for k, v in sorted(h.items(), key=lambda x: -x[1]):
        print("   %-22s %d" % (k, v))
