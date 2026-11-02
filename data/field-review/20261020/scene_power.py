#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Read-only analysis of a copied Scene power8 database.

Integrates discharge power (|I|*V) over consecutive samples within one session
whose gap is <= 10 s. Current < 0 means discharging in Scene's convention.
"""
import sqlite3, sys, datetime as dt, collections, json

DB = sys.argv[1] if len(sys.argv) > 1 else "power8.db"
TZ = dt.timezone(dt.timedelta(hours=8))
con = sqlite3.connect(f"file:{DB}?mode=ro", uri=True)
rows = con.execute(
    "select cast(time as integer), session, temperature, status, current, voltage, package, screen_on, capacity "
    "from records order by cast(time as integer)").fetchall()

def day(ms):
    return dt.datetime.fromtimestamp(ms / 1000, TZ).strftime("%m-%d")

# per (day, screen) accumulators: seconds, joules, mAh
acc = collections.defaultdict(lambda: [0.0, 0.0, 0.0])
pkg = collections.defaultdict(lambda: [0.0, 0.0])          # screen-on by package, since cutoff
pkg_before = collections.defaultdict(lambda: [0.0, 0.0])
temp_bins = collections.defaultdict(lambda: [0.0, 0.0])     # screen-on by battery temp bin
hours = collections.defaultdict(lambda: [0.0, 0.0])         # screen-off by hour of day
cutoff = int(dt.datetime(2026, 10, 12, 14, 3, tzinfo=TZ).timestamp() * 1000)  # v2.0.14 deploy
period = collections.defaultdict(lambda: [0.0, 0.0])        # (period, screen)
off_segments = []
seg = None
for a, b in zip(rows, rows[1:]):
    t0, s0, temp, st, cur, volt, p, scr, cap = a
    t1, s1 = b[0], b[1]
    gap = (t1 - t0) / 1000
    if s0 != s1 or gap <= 0 or gap > 10 or cur is None or cur >= 0 or volt is None:
        if seg: off_segments.append(seg); seg = None
        continue
    w = -cur / 1000 * volt
    k = (day(t0), int(scr or 0))
    acc[k][0] += gap; acc[k][1] += w * gap; acc[k][2] += -cur * gap / 3600
    per = "after" if t0 >= cutoff else "before"
    period[(per, int(scr or 0))][0] += gap; period[(per, int(scr or 0))][1] += w * gap
    if scr:
        d = pkg if t0 >= cutoff else pkg_before
        d[p or "?"][0] += gap; d[p or "?"][1] += w * gap
        if t0 >= cutoff:
            tb = int(temp // 3 * 3) if temp is not None and temp > 0 else -1
            temp_bins[tb][0] += gap; temp_bins[tb][1] += w * gap
        if seg: off_segments.append(seg); seg = None
    else:
        h = dt.datetime.fromtimestamp(t0 / 1000, TZ).hour
        if t0 >= cutoff:
            hours[h][0] += gap; hours[h][1] += w * gap
        if seg is None:
            seg = [t0, t0, 0.0, 0.0, cap, cap]
        seg[1] = t1; seg[2] += gap; seg[3] += w * gap; seg[5] = cap
if seg: off_segments.append(seg)

print("== per day (discharging only) ==")
print("day   screen  hours   avgW   mAh")
for k in sorted(acc):
    s, j, mah = acc[k]
    if s < 600: continue
    print(f"{k[0]}  {'on ' if k[1] else 'off'}   {s/3600:6.2f}  {j/s:5.2f}  {mah:6.0f}")
print("\n== period split at v2.0.14 deploy 10-12 14:03 ==")
for k in sorted(period):
    s, j = period[k]
    print(k, f"{s/3600:.2f}h avg {j/s:.2f}W")
print("\n== screen-on by foreground package since 10-12 14:03 (>=20 min) ==")
for p_, (s, j) in sorted(pkg.items(), key=lambda x: -x[1][0]):
    if s < 1200: continue
    b = pkg_before.get(p_)
    bs = f"  before {b[1]/b[0]:.2f}W/{b[0]/3600:.1f}h" if b and b[0] >= 1200 else ""
    print(f"{p_:45s} {s/3600:6.2f}h {j/s:5.2f}W{bs}")
print("\n== screen-on avg W by battery temp bin (3C) since cutoff ==")
for tb in sorted(temp_bins):
    s, j = temp_bins[tb]
    if s < 600: continue
    print(f"{tb:>4}C  {s/3600:6.2f}h  {j/s:5.2f}W")
print("\n== screen-off avg W by hour since cutoff ==")
for h in sorted(hours):
    s, j = hours[h]
    if s < 600: continue
    print(f"{h:02d}h  {s/3600:5.2f}h  {j/s:5.2f}W")
print("\n== longest screen-off discharge segments since cutoff ==")
segs = [x for x in off_segments if x[0] >= cutoff and x[2] >= 1200]
for x in sorted(segs, key=lambda x: -x[2])[:15]:
    a = dt.datetime.fromtimestamp(x[0] / 1000, TZ).strftime("%m-%d %H:%M")
    print(f"{a}  {x[2]/60:6.1f}min  {x[3]/x[2]:5.2f}W  cap {x[4]}->{x[5]}")
