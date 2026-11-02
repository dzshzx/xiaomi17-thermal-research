#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Execute the 2026-10-20 cleanup approved in data/knowledge-closeout/20261020/approval.json.

usage: execute_cleanup.py PREVIEW REPO OUT.json [--apply]
Without --apply only the preflight runs and nothing is deleted.
"""
import hashlib, json, os, shutil, subprocess, sys
from datetime import datetime, timedelta, timezone

PREVIEW, REPO, OUT = sys.argv[1:4]
APPLY = "--apply" in sys.argv
W = "/workspace"
TZ = timezone(timedelta(hours=8))

pre = json.load(open(PREVIEW))
tier_items = []
for tname, t in pre["tiers"].items():
    for g in t["groups"]:
        for it in g["items"]:
            tier_items.append((tname, g["reason"], it))

extra_top = [
    ("module_backup", n) for n in [
        "module-backup-20261007-222430", "module-backup-20261008-113844", "module-backup-20261008-115458",
        "module-backup-20261008-151440", "module-backup-20261008-154459", "module-backup-20261012-132859"]
] + [("candidate_packages", "cand"), ("release_packages", "release")]
nested = [
    ("release_packages", "release-v2014-20261012-1350", "online"),
    ("release_packages", "knowledge-closeout-20261006-174034", "release-download"),
    ("candidate_packages", "daemon-overhead-20261012-1218", "xiaomi17_charge_thermal_v2.0.13_overhead-f6562e70.zip"),
]
keep_names = set(pre["keep"]["names"])
for _, n in extra_top:
    assert n in keep_names, n
for _, parent, _ in nested:
    assert parent in keep_names, parent


def sha(p):
    h = hashlib.sha256()
    with open(p, "rb") as f:
        for b in iter(lambda: f.read(1 << 20), b""):
            h.update(b)
    return h.hexdigest()


def walk(p):
    if os.path.isfile(p) or os.path.islink(p):
        return [p]
    out = []
    for r, ds, fs in os.walk(p):
        for f in fs:
            out.append(os.path.join(r, f))
    return sorted(out)


def fingerprint(p):
    files = walk(p)
    newest = max((os.lstat(f).st_mtime for f in files), default=os.lstat(p).st_mtime)
    alloc = sum(os.lstat(f).st_blocks * 512 for f in files)
    return files, datetime.fromtimestamp(newest, TZ).strftime("%Y-%m-%d %H:%M"), alloc


tracked = {}
r = subprocess.run(["git", "-C", REPO, "ls-files", "-z"], capture_output=True, check=True)
for rel in r.stdout.decode().split("\0"):
    if rel:
        fp = os.path.join(REPO, rel)
        if os.path.isfile(fp):
            tracked.setdefault(sha(fp), []).append(rel)

problems, targets = [], []
for tname, reason, it in tier_items:
    p = os.path.join(W, it["name"])
    if not os.path.lexists(p):
        problems.append(f"missing {p}"); continue
    files, newest, alloc = fingerprint(p)
    if len(files) != it["files"] or newest != it["newest_mtime"]:
        problems.append(f"changed {p}: files {len(files)}/{it['files']} newest {newest}/{it['newest_mtime']}")
    entry = {"category": tname, "reason": reason, "path": p, "files": [], "alloc_bytes": alloc}
    for f in files:
        h = sha(f)
        entry["files"].append({"rel": os.path.relpath(f, W), "sha256": h, "size": os.lstat(f).st_size,
                               "tracked_as": tracked.get(h, [])})
    if tname == "tier1_recommended" and reason.startswith("identical to") and not entry["files"][0]["tracked_as"]:
        problems.append(f"tier1 {p} no longer identical to a tracked file")
    targets.append(entry)

for cat, n in extra_top:
    p = os.path.join(W, n)
    files, newest, alloc = fingerprint(p)
    targets.append({"category": cat, "reason": "user-approved: " + cat, "path": p, "alloc_bytes": alloc,
                    "files": [{"rel": os.path.relpath(f, W), "sha256": sha(f), "size": os.lstat(f).st_size} for f in files]})
for cat, parent, child in nested:
    p = os.path.join(W, parent, child)
    if not os.path.lexists(p):
        problems.append(f"missing {p}"); continue
    files, newest, alloc = fingerprint(p)
    targets.append({"category": cat, "reason": "user-approved: " + cat + " inside retained evidence directory",
                    "path": p, "alloc_bytes": alloc, "nested_in": parent,
                    "files": [{"rel": os.path.relpath(f, W), "sha256": sha(f), "size": os.lstat(f).st_size} for f in files]})

summary = {
    "generated": datetime.now(TZ).isoformat(timespec="seconds"),
    "apply": APPLY,
    "problems": problems,
    "targets": len(targets),
    "files": sum(len(t["files"]) for t in targets),
    "alloc_bytes": sum(t["alloc_bytes"] for t in targets),
    "by_category": {},
}
for t in targets:
    c = summary["by_category"].setdefault(t["category"], {"entries": 0, "files": 0, "alloc_bytes": 0})
    c["entries"] += 1; c["files"] += len(t["files"]); c["alloc_bytes"] += t["alloc_bytes"]
print(json.dumps(summary, ensure_ascii=False, indent=1))
if problems:
    sys.exit("preflight problems; nothing deleted")
if not APPLY:
    sys.exit(0)

deleted = []
for t in targets:
    p = t["path"]
    if os.path.isdir(p) and not os.path.islink(p):
        shutil.rmtree(p)
    else:
        os.remove(p)
    t["deleted"] = not os.path.lexists(p)
    deleted.append(p)

notes = {}
for t in targets:
    if "nested_in" in t:
        notes.setdefault(t["nested_in"], []).extend(t["files"])
for parent, files in notes.items():
    with open(os.path.join(W, parent, "CLEANUP-20261020.txt"), "w") as f:
        f.write("2026-10-20 用户确认删除正式包/候选包后，从本目录移除以下文件；本目录其余证据保留。\n")
        f.write("SHA256SUMS 中这些条目会显示缺失。记录见仓库 data/knowledge-closeout/20261020/cleanup-result.json。\n")
        for x in files:
            f.write(f"{x['sha256']}  {os.path.relpath(os.path.join(W, x['rel']), os.path.join(W, parent))}\n")

summary["executed_at"] = datetime.now(TZ).isoformat(timespec="seconds")
summary["all_deleted"] = all(t["deleted"] for t in targets)
summary["notes_written"] = sorted(os.path.join(parent, "CLEANUP-20261020.txt") for parent in notes)
summary["detail"] = targets
json.dump(summary, open(OUT, "w"), ensure_ascii=False, indent=1)
print("all_deleted", summary["all_deleted"])
