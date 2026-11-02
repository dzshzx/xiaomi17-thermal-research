#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Attribute fork/exec events in an ftrace capture to the thermal daemon's process tree."""
import re, sys, collections
path, root = sys.argv[1], int(sys.argv[2])
fork_re = re.compile(r"\s(\d+\.\d+): sched_process_fork: comm=.* pid=(\d+) child_comm=.* child_pid=(\d+)")
exec_re = re.compile(r"\s(\d+\.\d+): sched_process_exec: filename=(\S+) pid=(\d+) old_pid=(\d+)")
exit_re = re.compile(r"\s(\d+\.\d+): sched_process_exit: comm=(\S*) pid=(\d+)")
tree = {root}
parent = {}
forks_all = 0; forks_tree = 0
direct = 0
execs = collections.Counter()
sleep_exec = []; sleep_exit = []
sleep_pids = set()
events = []
for ln in open(path, errors="replace"):
    m = fork_re.search(ln)
    if m:
        t, p, c = float(m.group(1)), int(m.group(2)), int(m.group(3))
        forks_all += 1
        if p in tree:
            tree.add(c); parent[c] = p; forks_tree += 1
            if p == root: direct += 1
            events.append((t, "fork", c))
        continue
    m = exec_re.search(ln)
    if m:
        t, fn, pid = float(m.group(1)), m.group(2), int(m.group(3))
        if pid in tree:
            execs[fn] += 1
            if fn.endswith("/sleep"):
                sleep_exec.append(t); sleep_pids.add(pid)
        continue
    m = exit_re.search(ln)
    if m:
        t, pid = float(m.group(1)), int(m.group(3))
        if pid in sleep_pids:
            sleep_exit.append(t)
print(f"all forks in capture: {forks_all}; in daemon tree: {forks_tree} (direct children {direct})")
print("execs by daemon tree:")
for k, v in execs.most_common():
    print(f"  {v:5d} {k}")
# rounds: work = sleep exit -> next sleep exec
work = []
for i, te in enumerate(sleep_exit):
    nxt = [s for s in sleep_exec if s > te]
    if nxt:
        work.append(nxt[0] - te)
if work:
    work.sort()
    print(f"rounds observed: {len(work)}; work wall time per round: min {work[0]:.3f}s median {work[len(work)//2]:.3f}s max {work[-1]:.3f}s")
    print(f"sleep execs {len(sleep_exec)} -> forks per round ~ {forks_tree/len(sleep_exec):.1f}, execs per round ~ {sum(execs.values())/len(sleep_exec):.1f}")
