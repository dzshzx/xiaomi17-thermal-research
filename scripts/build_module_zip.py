#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
# ///
"""打包 Xiaomi 17 温控模块为 KernelSU/Magisk 可刷入 zip。
用法: uv run --locked --script scripts/build_module_zip.py [--thermal-payload 目录] [--thermal-payload-nogpu 目录] [--thermal-payload-nochg 目录] [--thermal-payload-nogpu-nochg 目录] [--suffix 标记]
产物: module/release/xiaomi17_charge_thermal_v<版本>[_<标记>].zip

配置层载荷默认取仓库内 module/v2/thermal/、thermal-nogpu/、thermal-nochg/、thermal-nogpu-nochg/（dyntj_strip_candidate.py 的输出，
含 manifest.json）；--thermal-payload* 可改用其他目录做候选。打包前逐文件核对 manifest 的 output_sha256，
不一致即中止，避免把被改动的载荷打进正式包。
"""
import argparse, hashlib, json, os, re, zipfile

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SRC = os.path.join(REPO, "module", "v2")
OUTDIR = os.path.join(REPO, "module", "release")

FILES = [
    "module.prop", "service.sh", "action.sh", "uninstall.sh",
    "run.sh", "run_core.sh", "run_layer.sh", "ctl.sh", "clean.sh", "customize.sh", "config.default.conf",
    "freq_table.conf", "gpu_freq_table.conf", "system.prop",
    "webroot/index.html", "webroot/style.css", "webroot/pure.js", "webroot/app.js", "webroot/ui.js",
]


def payload_entries(d, prefix="thermal"):
    m = json.load(open(os.path.join(d, "manifest.json"), encoding="utf-8"))
    out, lines = [], []
    for f in m["files"]:
        path = os.path.join(d, f["name"])
        if not os.path.isfile(path):
            raise SystemExit("载荷缺少文件: " + f["name"])
        with open(path, "rb") as fh:
            if hashlib.sha256(fh.read()).hexdigest() != f["output_sha256"]:
                raise SystemExit("载荷哈希与 manifest 不符: " + path)
        out.append((prefix + "/" + f["name"], path))
        lines.append("%s %s %s\n" % (f["name"], f["source_sha256"], f["output_sha256"]))
    return out, "".join(lines).encode()


# 可选载荷变体：(参数属性, zip 内目录)。每个变体都要求同时提供完整载荷 --thermal-payload。
VARIANTS = (
    ("thermal_payload_nogpu", "thermal-nogpu"),
    ("thermal_payload_nochg", "thermal-nochg"),
    ("thermal_payload_nogpu_nochg", "thermal-nogpu-nochg"),
)
ZIP_DATE = (2026, 10, 5, 12, 0, 0)


def existing_dir(name):
    d = os.path.join(SRC, name)
    return d if os.path.isdir(d) else None


def parse_args(argv):
    ap = argparse.ArgumentParser()
    ap.add_argument("--thermal-payload", default=existing_dir("thermal"))
    for attr, name in VARIANTS:
        ap.add_argument("--" + attr.replace("_", "-"), default=existing_dir(name))
    ap.add_argument("--suffix", default="")
    return ap.parse_args(argv if argv is not None else [])


def module_version():
    with open(os.path.join(SRC, "module.prop"), encoding="utf-8") as f:
        for line in f:
            m = re.match(r"^version=(.+)$", line.strip())
            if m:
                return m.group(1).lstrip("v")
    return "0.0.0"


def collect_payloads(a):
    extra, manifests = [], {}
    if a.thermal_payload:
        e, m = payload_entries(a.thermal_payload, "thermal"); extra += e; manifests["thermal"] = m
    for attr, name in VARIANTS:
        d = getattr(a, attr)
        if d:
            if not a.thermal_payload:
                raise SystemExit("--" + attr.replace("_", "-") + " 需要同时提供 --thermal-payload")
            e, m = payload_entries(d, name); extra += e; manifests[name] = m
    return extra, manifests


def zip_entry(name, perm):
    zi = zipfile.ZipInfo(name, date_time=ZIP_DATE)
    zi.compress_type = zipfile.ZIP_DEFLATED
    zi.external_attr = (perm << 16) | 0o100000
    return zi


def write_zip(out, extra, manifests):
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
        for name in FILES:
            path = os.path.join(SRC, name)
            if not os.path.isfile(path):
                raise SystemExit("缺少文件: " + name)
            with open(path, "rb") as f:
                z.writestr(zip_entry(name, 0o755 if name.endswith(".sh") else 0o644), f.read())
        for name, path in extra:
            with open(path, "rb") as f:
                z.writestr(zip_entry(name, 0o644), f.read())
        for prefix, manifest in manifests.items():
            z.writestr(zip_entry(prefix + "/manifest.txt", 0o644), manifest)


def main(argv=None):
    a = parse_args(argv)
    ver = module_version()
    os.makedirs(OUTDIR, exist_ok=True)
    suffix = ("_" + a.suffix) if a.suffix else ""
    if suffix and not re.fullmatch(r"_[A-Za-z0-9.-]+", suffix):
        raise SystemExit("suffix 只允许字母数字点和短横线")
    out = os.path.join(OUTDIR, "xiaomi17_charge_thermal_v%s%s.zip" % (ver, suffix))
    extra, manifests = collect_payloads(a)
    write_zip(out, extra, manifests)
    size = os.path.getsize(out)
    n = len(FILES) + len(extra) + len(manifests)
    print("built: %s (%d bytes, %d files)" % (out, size, n))
    with zipfile.ZipFile(out) as z:
        for i in z.infolist():
            print("  %-24s %6d" % (i.filename, i.file_size))


if __name__ == "__main__":
    import sys
    main(sys.argv[1:])
