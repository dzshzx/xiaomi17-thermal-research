#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Read-only cleanup preview for the Eta workspace (/workspace == /data/local/tmp/eta).

For every top-level entry except mounts/ and repos/, record size, file count, newest
mtime, how many files are byte-identical to a file tracked in the repository HEAD,
and whether the entry name is referenced by tracked repository text. Writes only the
JSON given as argv[2]; never deletes or modifies anything.
"""
import hashlib, json, os, subprocess, sys, datetime as dt

WS = "/workspace"
REPO = sys.argv[1]
OUT = sys.argv[2]
SKIP = {"mounts", "repos", "neat-freak-20261020"}

def sha(p):
    h = hashlib.sha256()
    with open(p, "rb") as f:
        for b in iter(lambda: f.read(1 << 20), b""):
            h.update(b)
    return h.hexdigest()

tracked = subprocess.run(["git", "-C", REPO, "ls-files", "-z"], capture_output=True, check=True).stdout.split(b"\0")
repo_hash = {}
text = []
for rel in tracked:
    if not rel:
        continue
    p = os.path.join(REPO, rel.decode())
    if not os.path.isfile(p) or os.path.islink(p):
        continue
    repo_hash.setdefault(sha(p), rel.decode())
    if p.endswith((".md", ".json", ".txt", ".py", ".sh", ".tsv")) and os.path.getsize(p) < 4_000_000:
        try:
            text.append(open(p, encoding="utf-8", errors="ignore").read())
        except OSError:
            pass
corpus = "\n".join(text)

entries = []
for name in sorted(os.listdir(WS)):
    if name in SKIP:
        continue
    p = os.path.join(WS, name)
    files = []
    if os.path.isdir(p) and not os.path.islink(p):
        for root, dirs, fs in os.walk(p):
            for f in fs:
                fp = os.path.join(root, f)
                if os.path.isfile(fp) and not os.path.islink(fp):
                    files.append(fp)
    elif os.path.isfile(p):
        files = [p]
    size = 0; newest = 0; dup = 0; dup_examples = []
    for fp in files:
        st = os.stat(fp)
        size += st.st_blocks * 512
        newest = max(newest, st.st_mtime)
        try:
            h = sha(fp)
        except OSError:
            continue
        if h in repo_hash:
            dup += 1
            if len(dup_examples) < 3:
                dup_examples.append([os.path.relpath(fp, WS), repo_hash[h]])
    entries.append({
        "name": name,
        "kind": "dir" if os.path.isdir(p) else "file",
        "files": len(files),
        "alloc_bytes": size,
        "newest_mtime": dt.datetime.fromtimestamp(newest, dt.timezone(dt.timedelta(hours=8))).strftime("%Y-%m-%d %H:%M") if newest else "",
        "identical_to_tracked": dup,
        "identical_examples": dup_examples,
        "name_referenced_in_repo": name in corpus,
    })
json.dump({"generated": dt.datetime.now(dt.timezone(dt.timedelta(hours=8))).isoformat(timespec="seconds"),
           "repo_head": subprocess.run(["git", "-C", REPO, "rev-parse", "HEAD"], capture_output=True, text=True).stdout.strip(),
           "tracked_unique_hashes": len(repo_hash), "entries": entries}, open(OUT, "w"), ensure_ascii=False, indent=1)
print(f"entries={len(entries)} tracked_hashes={len(repo_hash)}")
for e in entries:
    full = e["files"] and e["identical_to_tracked"] == e["files"]
    print(f'{e["name"][:44]:44s} {e["kind"]:4s} files={e["files"]:6d} {e["alloc_bytes"]/1048576:8.1f}MiB {e["newest_mtime"]} dup={e["identical_to_tracked"]}{" ALL" if full else ""} ref={int(e["name_referenced_in_repo"])}')
