#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""按电池温度档与亮/熄屏汇总充电观察 samples.csv 的电池端功率。

用法: uv run --locked --script scripts/charge_band_summary.py samples.csv [samples.csv ...]
输入列见 charge_only_observe.sh：batt_01c(0.1°C)、ibat_uA、vbat_uV、status、screen_state。
只统计 status=Charging 的样本；功率 = |ibat| * vbat，单位 W。输出 JSON 到 stdout。
"""
import csv, json, statistics, sys

BANDS = [(400, 430), (430, 440), (440, 450), (450, 460), (460, 470), (470, 480), (480, 490)]


def summarize(path):
    rows = list(csv.DictReader(open(path, encoding='utf-8', errors='replace')))
    out = {'file': path, 'samples': len(rows), 'charging': 0, 'batt_max_01c': None, 'bands': []}
    groups = {}
    for r in rows:
        try:
            t = int(r['batt_01c']); i = abs(int(r['ibat_uA'])); v = int(r['vbat_uV'])
        except (ValueError, KeyError):
            continue
        out['batt_max_01c'] = t if out['batt_max_01c'] is None else max(out['batt_max_01c'], t)
        if r.get('status') != 'Charging':
            continue
        out['charging'] += 1
        scr = 'on' if r.get('screen_state', '').strip() in ('1', 'on', 'ON') else 'off'
        for lo, hi in BANDS:
            if lo <= t < hi:
                groups.setdefault((lo, hi, scr), []).append(i * v / 1e12)
    for (lo, hi, scr), w in sorted(groups.items()):
        out['bands'].append({'band_01c': [lo, hi], 'screen': scr, 'n': len(w),
                             'median_w': round(statistics.median(w), 1), 'max_w': round(max(w), 1)})
    return out


if __name__ == '__main__':
    print(json.dumps([summarize(p) for p in sys.argv[1:]], ensure_ascii=False, indent=1))
