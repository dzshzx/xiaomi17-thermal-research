#!/usr/bin/env python3
"""Build the KernelSU module zip from ksu_module/ (run in Eta Linux env).

Usage:  cd /workspace/mounts/data/local/tmp/thermal_work && python3 build_module_zip.py
Output: xiaomi17-charge-thermal_v0.1-skeleton.zip (same directory)
"""
import os, sys, zipfile, hashlib

SRC = "/workspace/mounts/data/local/tmp/thermal_work/ksu_module"
OUT = sys.argv[1] if len(sys.argv) > 1 else \
    "/workspace/mounts/data/local/tmp/thermal_work/xiaomi17-charge-thermal_v0.1-skeleton.zip"

FILES = [
    "module.prop",
    "customize.sh",
    "service.sh",
    "run.sh",
    "status.sh",
    "uninstall.sh",
    "action.sh",
    "config.default.conf",
    "README.md",
]

def main():
    with zipfile.ZipFile(OUT, "w", zipfile.ZIP_DEFLATED) as z:
        for name in FILES:
            path = os.path.join(SRC, name)
            data = open(path, "rb").read()
            zi = zipfile.ZipInfo(name, date_time=(2026, 10, 4, 12, 0, 0))
            zi.compress_type = zipfile.ZIP_DEFLATED
            mode = 0o755 if name.endswith(".sh") else 0o644
            zi.external_attr = (0o100000 | mode) << 16
            z.writestr(zi, data)
            print("  %-24s %6d bytes  md5=%s" % (name, len(data), hashlib.md5(data).hexdigest()))
    print("OUT: %s  (%d bytes)" % (OUT, os.path.getsize(OUT)))

if __name__ == "__main__":
    main()
