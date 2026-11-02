#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Per-round fork/exec of the isolated full-loop replay: (N=40 capture) minus (N=0 capture).
Each capture covers one replay process tree started inside a temporary tracefs instance
(trace_replay.sh). Subtracting N=0 removes the one-off setup (load_conf/discover/discover_tj)."""
import re, collections, sys
D = sys.argv[1] if len(sys.argv) > 1 else '.'


def count(v, n):
    meta = open(f'{D}/trace-{v}-{n}.meta').read()
    root = int(meta.split('pid=')[1].split()[0])
    tree = {root}; forks = 0; ex = collections.Counter()
    for ln in open(f'{D}/trace-{v}-{n}.txt', errors='replace'):
        m = re.search(r"sched_process_fork: comm=.* pid=(\d+) child_comm=.* child_pid=(\d+)", ln)
        if m:
            if int(m.group(1)) in tree: tree.add(int(m.group(2))); forks += 1
            continue
        m = re.search(r"sched_process_exec: filename=(\S+) pid=(\d+)", ln)
        if m and int(m.group(2)) in tree: ex[m.group(1).rsplit('/', 1)[-1]] += 1
    return forks, ex


for v in ('baseline', 'candidate'):
    f0, e0 = count(v, 0); f1, e1 = count(v, 40)
    d = collections.Counter(e1); d.subtract(e0)
    print(f"{v}: per-round forks={(f1 - f0) / 40:.2f} execs={sum(d.values()) / 40:.2f} :: "
          + ' '.join(f"{k}={c / 40:.2f}" for k, c in sorted(d.items(), key=lambda x: -x[1]) if c))
