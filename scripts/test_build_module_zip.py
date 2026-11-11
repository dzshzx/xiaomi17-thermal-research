#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""打包清单回归：build_module_zip.py 打出的 ZIP 必须正好含 module/v3 的全部运行文件。

期望清单不读打包脚本自己的 FILES_COMMON，而是从 `git ls-files module/v3` 独立推出：去掉 Go 源码 daemon/ 与
CLAUDE.md，载荷目录的 manifest.json 换成 manifest.txt，另加 xtcd。新增运行文件忘了加进 FILES_COMMON，或从
清单里删掉了还在用的文件（如 gpu_freq_table.conf，曾因漏打包出过缺陷），这里都会失败。

module/v3 里以后若放非运行文件（如 README.md），要同步加进下面的排除规则，否则本测试会变红。

在临时目录里打包：模块文件复制到临时源目录，xtcd 用只有 arm64 ELF 头的替身，不调用 Go 工具链，
不写仓库里的 module/release/；打包器的逐条清单输出被收掉，失败行留在日志末尾。用法：uv run --script scripts/test_build_module_zip.py
"""
import contextlib
import importlib.util
import io
import shutil
import subprocess
import sys
import tempfile
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
FAILS = 0


def check(name, ok, detail=""):
    global FAILS
    print(("PASS " if ok else "FAIL ") + name + ("" if ok else ": " + detail))
    if not ok:
        FAILS += 1


def tracked():
    r = subprocess.run(["git", "-C", str(ROOT), "ls-files", "-z", "module/v3"], capture_output=True, text=True, check=False)
    if r.returncode != 0:
        sys.exit(f"git ls-files 失败（{r.returncode:d}）：{r.stderr.strip()}")
    rels = [p[len("module/v3/"):] for p in r.stdout.split("\0") if p]
    return [r for r in rels if not r.startswith("daemon/") and r != "CLAUDE.md"]


def expected(rels):
    names = {"xtcd"}
    for r in rels:
        top = r.split("/")[0]
        if top.startswith("thermal") and r.endswith("/manifest.json"):
            r = r[: -len("manifest.json")] + "manifest.txt"
        names.add(r)
    return names


def fake_xtcd(path):
    head = bytearray(64)
    head[:4] = b"\x7fELF"
    head[4], head[5], head[6] = 2, 1, 1          # 64 位、小端、版本 1
    head[16:18] = (2).to_bytes(2, "little")      # e_type = EXEC（静态）
    head[18:20] = (183).to_bytes(2, "little")    # e_machine = AArch64
    path.write_bytes(bytes(head))


def load_builder(src, outdir):
    spec = importlib.util.spec_from_file_location("build_module_zip", ROOT / "scripts" / "build_module_zip.py")
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    mod.SRC, mod.OUTDIR = str(src), str(outdir)
    return mod


def main():
    rels = tracked()
    with tempfile.TemporaryDirectory(prefix="xtc_zip_") as d:
        src, out = Path(d) / "src", Path(d) / "out"
        for r in rels:
            (src / r).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(ROOT / "module/v3" / r, src / r)
        fake_xtcd(src / "xtcd")
        mod = load_builder(src, out)
        with contextlib.redirect_stdout(io.StringIO()):
            mod.main(["--no-build", "--suffix", "test"])
        zips = list(out.glob("*.zip"))
        check("产出一个 ZIP", len(zips) == 1, str(zips))
        with zipfile.ZipFile(zips[0]) as z:
            names = [i.filename for i in z.infolist()]
            want = expected(rels)
            check("ZIP 条目正好是 module/v3 的运行文件", set(names) == want,
                  f"缺 {sorted(want - set(names))} 多 {sorted(set(names) - want)}")
            check("条目不重复", len(names) == len(set(names)), str(len(names)))
            check("gpu_freq_table.conf 内容与源相同",
                  "gpu_freq_table.conf" in names and z.read("gpu_freq_table.conf") == (ROOT / "module/v3/gpu_freq_table.conf").read_bytes())
            bad = [i.filename for i in z.infolist()
                   if (i.external_attr >> 16) & 0o777 != (0o755 if i.filename.endswith(".sh") or i.filename == "xtcd" else 0o644)]
            check("权限：.sh 与 xtcd 为 755，其余 644", not bad, str(bad[:5]))
        # 源目录缺运行文件时必须拒绝打包，而不是静默少打
        (src / "gpu_freq_table.conf").unlink()
        try:
            with contextlib.redirect_stdout(io.StringIO()):
                load_builder(src, out).main(["--no-build", "--suffix", "missing"])
            check("缺文件时拒绝打包", False, "没有报错")
        except SystemExit as e:
            check("缺文件时拒绝打包", "gpu_freq_table.conf" in str(e), str(e))
    print("SUMMARY: {}".format("ALL PASS" if FAILS == 0 else f"{FAILS:d} FAIL"))
    return 1 if FAILS else 0


if __name__ == "__main__":
    sys.exit(main())
