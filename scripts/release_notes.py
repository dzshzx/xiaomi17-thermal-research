#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""从 CHANGELOG.md 抽取指定版本的发布说明，并追加安装包信息。

用法: uv run --locked --script scripts/release_notes.py v2.0.1
输出: 发布说明（写到 stdout），供 gh release / CI 使用。
"""
import os
import re
import sys

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def main():
    if len(sys.argv) < 2:
        print("用法: release_notes.py <tag>", file=sys.stderr)
        return 2
    tag = sys.argv[1]
    if not tag.startswith("v"):
        tag = "v" + tag
    ver = tag[1:]

    changelog = os.path.join(REPO, "CHANGELOG.md")
    with open(changelog, encoding="utf-8") as f:
        lines = f.read().splitlines()

    start = None
    for i, line in enumerate(lines):
        if re.match(r"^## \[%s\]" % re.escape(tag), line):
            start = i + 1
            break
    if start is None:
        print("ERR: CHANGELOG.md 中找不到 %s 章节" % tag, file=sys.stderr)
        return 1

    body = []
    for line in lines[start:]:
        if re.match(r"^## \[", line):
            break
        body.append(line)

    vcode = ""
    prop = os.path.join(REPO, "module", "v2", "module.prop")
    with open(prop, encoding="utf-8") as f:
        for line in f:
            m = re.match(r"^versionCode=(.+)$", line.strip())
            if m:
                vcode = m.group(1)
                break

    zipname = "xiaomi17_charge_thermal_v%s.zip" % ver
    out = "\n".join(body).strip()
    out += "\n\n---\n\n"
    out += "**安装包**：`%s`（KernelSU / Magisk 通用，管理器 → 模块 → 从存储安装）\n\n" % zipname
    out += "**校验和**：见 `%s.sha256`\n\n" % zipname
    out += "**版本**：`versionCode=%s`\n" % vcode
    print(out.rstrip())
    return 0


if __name__ == "__main__":
    sys.exit(main())
