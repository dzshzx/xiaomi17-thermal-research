#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Verify every retained top-level workspace directory that carries SHA256SUMS or *.sha256 lists.
usage: verify_kept.py PREVIEW OUT.json"""
import hashlib, json, os, sys
PREVIEW, OUT = sys.argv[1:3]
W = "/workspace"
pre = json.load(open(PREVIEW))
res = {}
def sha(p):
    h = hashlib.sha256()
    with open(p, "rb") as f:
        for b in iter(lambda: f.read(1 << 20), b""):
            h.update(b)
    return h.hexdigest()
for n in pre["keep"]["names"]:
    d = os.path.join(W, n)
    if not os.path.isdir(d):
        res[n] = {"exists": os.path.lexists(d)}
        continue
    lists = [f for f in sorted(os.listdir(d)) if f == "SHA256SUMS" or f.endswith(".sha256")]
    r = {"lists": lists, "ok": 0, "missing": [], "mismatch": []}
    nfiles = sum(len(fs) for _, _, fs in os.walk(d))
    r["files_now"] = nfiles
    for lst in lists:
        for line in open(os.path.join(d, lst), errors="replace"):
            line = line.rstrip("\n")
            if len(line) < 66 or line[64:66] not in ("  ", " *"):
                continue
            h, rel = line[:64], line[66:]
            p = os.path.join(d, rel)
            if not os.path.isfile(p):
                r["missing"].append(f"{lst}:{rel}")
            elif sha(p) != h:
                r["mismatch"].append(f"{lst}:{rel}")
            else:
                r["ok"] += 1
    res[n] = r
json.dump(res, open(OUT, "w"), ensure_ascii=False, indent=1)
for n, r in res.items():
    if r.get("lists"):
        print(f"{n}: ok={r['ok']} missing={len(r['missing'])} mismatch={len(r['mismatch'])} {r['missing'][:3]} {r['mismatch'][:3]}")
    else:
        print(f"{n}: no list, files={r.get('files_now')}")
