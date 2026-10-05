#!/usr/bin/env python3
"""打包 Xiaomi 17 温控模块为 KernelSU/Magisk 可刷入 zip。
用法: python3 scripts/build_module_zip.py
产物: module/release/xiaomi17_charge_thermal_v<版本>.zip
"""
import os, re, zipfile

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SRC = os.path.join(REPO, "module", "v2")
OUTDIR = os.path.join(REPO, "module", "release")

FILES = [
    "module.prop", "service.sh", "action.sh", "uninstall.sh",
    "run.sh", "ctl.sh", "clean.sh", "customize.sh", "config.default.conf",
    "freq_table.conf", "gpu_freq_table.conf",
    "webroot/index.html",
]


def main():
    ver = "0.0.0"
    with open(os.path.join(SRC, "module.prop"), encoding="utf-8") as f:
        for line in f:
            m = re.match(r"^version=(.+)$", line.strip())
            if m:
                ver = m.group(1).lstrip("v")
                break
    os.makedirs(OUTDIR, exist_ok=True)
    out = os.path.join(OUTDIR, "xiaomi17_charge_thermal_v%s.zip" % ver)
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
        for name in FILES:
            path = os.path.join(SRC, name)
            if not os.path.isfile(path):
                raise SystemExit("缺少文件: " + name)
            zi = zipfile.ZipInfo(name, date_time=(2026, 10, 5, 12, 0, 0))
            zi.compress_type = zipfile.ZIP_DEFLATED
            perm = 0o755 if name.endswith(".sh") else 0o644
            zi.external_attr = (perm << 16) | 0o100000
            with open(path, "rb") as f:
                z.writestr(zi, f.read())
    size = os.path.getsize(out)
    print("built: %s (%d bytes, %d files)" % (out, size, len(FILES)))
    with zipfile.ZipFile(out) as z:
        for i in z.infolist():
            print("  %-24s %6d" % (i.filename, i.file_size))


if __name__ == "__main__":
    main()
