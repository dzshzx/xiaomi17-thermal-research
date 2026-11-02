#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Attribute coulomb-counter (charge=) drops in batterystats history to device states.

State while on battery: screen on / AOD(doze) / screen off. Each charge delta
between two consecutive charge= readings is assigned to the state at the
earlier reading; intervals spanning a state change are split by time.
Only plug=none intervals are counted.
"""
import re, sys, datetime as dt, collections

lines = open(sys.argv[1] if len(sys.argv) > 1 else "hist.txt", encoding="utf-8", errors="replace").read().splitlines()
pat = re.compile(r"^  (\d\d)-(\d\d) (\d\d):(\d\d):(\d\d)\.(\d+) (\d+) ?(.*)$")
events = []
for ln in lines:
    m = pat.match(ln)
    if not m:
        continue
    mo, d, h, mi, s, ms, lvl, rest = m.groups()
    t = dt.datetime(2026, int(mo), int(d), int(h), int(mi), int(s), int(ms.ljust(3, "0")[:3]) * 1000)
    events.append((t, int(lvl), rest))

screen = None; doze = False; plugged = None; charge = None
seg_state = None
acc = collections.defaultdict(lambda: [0.0, 0.0])  # state -> [seconds, mAh]
daily = collections.defaultdict(lambda: [0.0, 0.0])
last_t = None; last_charge = None
segments = []  # (start, end, state, mAh)
cur = None
pending = collections.defaultdict(float)  # (day,state) -> seconds since last charge reading

def state():
    if plugged is None or plugged:
        return None
    if doze:
        return "aod"
    return "on" if screen else "off"

for t, lvl, rest in events:
    toks = rest.split()
    st_before = state()
    # account time since last event
    if last_t is not None and st_before is not None:
        dtsec = (t - last_t).total_seconds()
        acc[st_before][0] += dtsec
        daily[(t.strftime("%m-%d"), st_before)][0] += dtsec
        pending[(t.strftime("%m-%d"), st_before)] += dtsec
    for tok in toks:
        if tok == "+screen": screen = True
        elif tok == "-screen": screen = False
        elif tok == "+screen_doze": doze = True
        elif tok == "-screen_doze": doze = False
        elif tok.startswith("plug="): plugged = tok != "plug=none"
        elif tok.startswith("status="):
            if tok in ("status=charging", "status=full"): plugged = True
    m = re.search(r"\bcharge=(\d+)", rest)
    if m:
        c = int(m.group(1))
        tot = sum(pending.values())
        if last_charge is not None and tot > 0 and c <= last_charge[1] + 2:
            used = last_charge[1] - c
            for (dd, stt), sec in pending.items():
                share = used * sec / tot
                acc[stt][1] += share
                daily[(dd, stt)][1] += share
        pending.clear()
        last_charge = (t, c)
    st_after = state()
    if st_after != (cur[2] if cur else None):
        if cur and cur[2] is not None:
            cur[1] = t; segments.append(cur)
        cur = [t, None, st_after, last_charge[1] if last_charge else None]
    last_t = t

print("== totals on battery (history window) ==")
for k, (s, mah) in acc.items():
    if s > 0:
        print(f"{k:4s} {s/3600:6.2f}h  {mah:6.0f}mAh  avg {mah/(s/3600):6.0f}mA")
print("\n== by day ==")
for k in sorted(daily):
    s, mah = daily[k]
    if s > 300:
        print(f"{k[0]} {k[1]:4s} {s/3600:5.2f}h {mah:5.0f}mAh {mah/(s/3600):5.0f}mA")
