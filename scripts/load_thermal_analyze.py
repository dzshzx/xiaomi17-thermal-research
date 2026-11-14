#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""Summarize lmh_step.sh outputs (v1 and v2 layouts). Read-only.

Per step: plateau temperatures, per-sensor leaders, LMH reported limit,
time-weighted governor request (ftrace cpu_frequency), PMU-measured clock
(simpleperf cpu-cycles per 100 ms interval) and IPC, for fixed windows
relative to load start/end.
Usage: load_thermal_analyze.py ROOT STEP [STEP ...]  -> JSON on stdout
"""
import json
import os
import re
import statistics as st
import sys

BASE = {'lmh6': 4608000, 'lmh0': 3628800}


def meta_line(m, line):
    """Fold one stripped meta.txt line into m."""
    for k in ('load_start', 'load_end', 'uptime_start'):
        if line.startswith(k + '='):
            m[k] = float(line.split('=')[1].split()[0])
    if line.startswith(('label=', 'usb=')):
        for kv in line.split():
            if '=' in kv:
                k, v = kv.split('=', 1); m[k] = v
    if line.startswith('ABORT'):
        m['abort'] = line
    if line.startswith('uptime_end=') and 'aborted=' in line:
        m['aborted'] = line.split('aborted=')[1].split()[0]


def meta(d):
    m = {}
    with open(os.path.join(d, 'meta.txt')) as fh:
        for line in fh:
            meta_line(m, line.strip())
    return m


def fast(d):
    rows = []
    with open(os.path.join(d, 'fast.csv')) as f:
        hdr = f.readline().strip().split(',')
        for line in f:
            p = line.strip().split(',')
            if len(p) != len(hdr):
                continue
            try:
                rows.append({h: float(v) for h, v in zip(hdr, p)})
            except ValueError:
                pass
    return hdr, rows


def counters(d, event):
    """simpleperf --interval output is cumulative; return per-interval rates
    as list of (t_end_rel_s, {cpu: per-second rate})."""
    path = os.path.join(d, 'cycles.txt')
    if not os.path.exists(path):
        return []
    blocks, cur = [], {}
    pat = re.compile(r'\s*(\d+)\s+([\d,]+)\s+' + re.escape(event) + r'\b')
    with open(path) as fh:
        for line in fh:
            m = pat.match(line)
            if m:
                cur[int(m.group(1))] = int(m.group(2).replace(',', ''))
            m = re.match(r'Total test time: ([\d.]+)', line)
            if m:
                blocks.append((float(m.group(1)), cur)); cur = {}
    out, pt, pc = [], 0.0, {}
    for t, c in blocks:
        if t > pt:
            out.append((t, {k: (v - pc.get(k, 0)) / (t - pt) for k, v in c.items()}))
        pt, pc = t, c
    return out


TRACE_RE = re.compile(r'\s(\d+\.\d+): (\w+): (.*)$')


def trace(d):
    ev = []
    path = os.path.join(d, 'trace.txt')
    if os.path.exists(path):
        with open(path) as fh:
            for line in fh:
                if not line.startswith('#'):
                    m = TRACE_RE.search(line)
                    if m:
                        ev.append((float(m.group(1)), m.group(2), m.group(3)))
    return ev


def series(ev, kind, cpu):
    out = []
    for t, n, a in ev:
        if kind == 'req' and n == 'cpu_frequency':
            m = re.search(r'state=(\d+) cpu_id=(\d+)', a)
            if m and int(m.group(2)) == cpu:
                out.append((t, int(m.group(1))))
        elif kind == 'lmh' and n == 'thermal_hw_freq_limit':
            m = re.search(r'cpu(\d+) thermal limit frequency (\d+)', a)
            if m and int(m.group(1)) == cpu:
                out.append((t, int(m.group(2))))
    return out


def tw_mean(seq, a, b, initial=None):
    """Time-weighted mean of a step function on [a,b)."""
    val, acc, tot, last = initial, 0.0, 0.0, a
    for t, v in seq:
        if t < a:
            val = v; continue
        if t >= b:
            break
        if val is not None:
            acc += val * (t - last); tot += t - last
        val, last = v, t
    if val is not None:
        acc += val * (b - last); tot += b - last
    return acc / tot if tot else None


def pmu_window(cyc, ins, st0, cpu, a, b):
    """Mean PMU clock (GHz) and IPC of cpu over the counter intervals inside [a,b); None without samples."""
    # interval (t-0.1, t]; use those fully inside [a,b)
    pm = [(x.get(cpu), y.get(cpu)) for (t, x), (_, y) in zip(cyc, ins)
          if a <= st0 + t - 0.1 and st0 + t <= b and x.get(cpu)]
    clk = st.mean(p for p, _ in pm) / 1e9 if pm else None
    ipc = st.mean(i / p for p, i in pm if p) if pm else None
    return clk, ipc


def scaled(v, div, nd):
    """round(v / div, nd); None when v is missing or zero."""
    return round(v / div, nd) if v else None


def window_stats(d, m, rows, cyc, ins, ev, cpu, a, b):
    st0 = m['uptime_start']
    pol = 6 if cpu >= 6 else 0
    req = tw_mean(series(ev, 'req', cpu), a, b)
    lmh = tw_mean(series(ev, 'lmh', pol), a, b, initial=BASE['lmh6' if pol == 6 else 'lmh0'])
    clk, ipc = pmu_window(cyc, ins, st0, cpu, a, b)
    tj = [r['tj1_max' if pol == 6 else 'tj0_max'] for r in rows if a <= r['uptime'] < b]
    return {'win': [round(a - m['load_start'], 1), round(b - m['load_start'], 1)],
            'req_ghz': scaled(req, 1e6, 3),
            'lmh_ghz': scaled(lmh, 1e6, 3),
            'pmu_ghz': scaled(clk, 1, 3),
            'pmu_over_req': round(clk * 1e6 / req, 3) if clk and req else None,
            'ipc': scaled(ipc, 1, 2),
            'tj_median_c': round(st.median(tj) / 1000, 1) if tj else None}


def lmh_drop_and_tail(s, rows, tail, t0):
    for key, tj in (('lmh6', 'tj1_max'), ('lmh0', 'tj0_max')):
        first = next((r for r in rows if r['uptime'] >= t0 and r[key] < BASE[key]), None)
        s[key + '_first_drop'] = None if first is None else {
            'dt_s': round(first['uptime'] - t0, 3), 'limit': first[key], 'tj_c': first[tj] / 1000}
        if tail:
            s[key + '_tail_median'] = st.median(r[key] for r in tail)
            s[tj + '_tail_median_c'] = round(st.median(r[tj] for r in tail) / 1000, 1)
            s[tj + '_tail_p90_c'] = round(sorted(r[tj] for r in tail)[int(0.9 * len(tail))] / 1000, 1)


def load_peak(s, sensors, load, t0):
    pk = max(load, key=lambda r: max(r[h] for h in sensors))
    ph = max(sensors, key=lambda h: pk[h])
    s['load_peak_sensor'] = [ph, pk[ph] / 1000, round(pk['uptime'] - t0, 2)]
    s['load_samples_ge_105c'] = sum(1 for r in load if max(r[h] for h in sensors) >= 105000)


def tail_leaders(s, sensors, tail):
    med = {h: st.median(r[h] for r in tail) / 1000 for h in sensors}
    lead = {}
    for r in tail:
        for grp in ('cpu-1-', 'cpu-0-'):
            cand = [h for h in sensors if h.startswith((grp, 'cpullc-' + grp[4]))]
            best = max(cand, key=lambda h: r[h])
            lead[best] = lead.get(best, 0) + 1
    s['sensor_tail_median_top'] = sorted(((h, round(v, 1)) for h, v in med.items()), key=lambda x: -x[1])[:6]
    s['sensor_tail_leader_counts'] = sorted(lead.items(), key=lambda x: -x[1])[:6]


def sensor_leaders(s, hdr, load, tail, t0):
    """Per-sensor leaders in the tail window (v2 layout only)."""
    sensors = [h for h in hdr if h.startswith(('cpu-', 'cpullc-'))]
    if sensors and load:
        load_peak(s, sensors, load, t0)
    if sensors and tail:
        tail_leaders(s, sensors, tail)


def dyntj_readback(s, hdr, m, load):
    if 'dyntj' not in hdr or not load:
        return
    s['dyntj_readback_frac_target'] = None
    if m.get('dyntj') not in (None, 'none'):
        tgt = float(m['dyntj'])
        s['dyntj_readback_frac_target'] = round(sum(r['dyntj'] == tgt for r in load) / len(load), 3)


def p6_tail_median(s, hdr, tail):
    if 'p6_max' in hdr and tail:
        s['p6_max_tail_median'] = st.median(r['p6_max'] for r in tail)


def cpu_windows(d, m, rows, cyc, ins, ev, cpus, t0, t1):
    return {str(c): [window_stats(d, m, rows, cyc, ins, ev, c, a, b) for a, b in
                     ((t0 + 0.2, t0 + 1.2), (t0 + 1.2, t0 + 4.0), (t1 - 8, t1))]
            for c in cpus if c in (0, 6, 7)}


def hold_rewrites(s, d):
    hl = os.path.join(d, 'hold.log')
    if os.path.exists(hl):
        with open(hl) as fh:
            lines = fh.read().splitlines()
        s['hold_rewrites_dyntj'] = sum('set dyntj' in l for l in lines)
        s['hold_rewrites_policy6'] = sum('set policy6' in l for l in lines)
        s['hold_rewrites_hwtrip'] = sum('set hwtrip' in l for l in lines)


def release_times(s, rows, t1):
    rel = [r for r in rows if r['uptime'] >= t1]
    for key in ('lmh6', 'lmh0'):
        r = next((r for r in rel if r[key] >= BASE[key]), None)
        s[key + '_release_dt_s'] = None if r is None else round(r['uptime'] - t1, 3)


def summarize(d):
    m = meta(d); hdr, rows = fast(d)
    # loads stop via `timeout load_s`; the recorded load_end can be later
    # because the control loop finishes its own iterations first
    t0 = m['load_start']
    t1 = min(m['load_end'], t0 + float(m.get('load_s', 1e9)))
    cpus = [int(c) for c in m['cpus'].split(',')]
    cyc, ins, ev = counters(d, 'cpu-cycles'), counters(d, 'instructions'), trace(d)
    load = [r for r in rows if t0 <= r['uptime'] < t1]
    tail = [r for r in load if r['uptime'] >= t1 - 8]
    s = {k: m.get(k) for k in ('label', 'cpus', 'kind', 'fixf', 'dyntj', 'hwtrip', 'abort_tj', 'usb', 'batt_temp', 'aborted', 'abort')}
    s['samples'] = len(rows)
    s['load_s'] = round(t1 - t0, 2)
    lmh_drop_and_tail(s, rows, tail, t0)
    sensor_leaders(s, hdr, load, tail, t0)
    dyntj_readback(s, hdr, m, load)
    p6_tail_median(s, hdr, tail)
    hold_rewrites(s, d)
    s['windows'] = cpu_windows(d, m, rows, cyc, ins, ev, cpus, t0, t1)
    release_times(s, rows, t1)
    return s


if __name__ == '__main__':
    root = sys.argv[1]
    print(json.dumps([summarize(os.path.join(root, n)) for n in sys.argv[2:]], indent=1, ensure_ascii=False))
