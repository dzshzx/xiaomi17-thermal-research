#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""load_thermal_analyze.py 的离线用例：meta.txt 解析（合成样本与仓里留档的真实步骤）与单个时间窗的统计。不碰设备。"""
import pathlib
import tempfile
import unittest

import load_thermal_analyze as lta

ROOT = pathlib.Path(__file__).resolve().parent.parent

META = '''label=x1 cpus=6,7 kind=sha load_s=20 fixf=none dyntj=100000 note=a=b bare
orig policy6_min=883200 dyntj=95000
usb=1 batt_temp=387 cap=52
state.usb=0
uptime_start=100.25 575163.65
pre_load trip1=100000
  load_start=110.5 1
load_end=131.75
ABORT cpu 97000 at 120
uptime_end=140.0 575362.54 aborted=1 final policy6=883200/4608000
'''

# 时间窗 [111, 113)，uptime_start=100：trace 事件与行用绝对 uptime，计数器用相对 uptime_start 的区间终点。
EVENTS = sorted([
    (109.0, 'cpu_frequency', 'state=2000000 cpu_id=7'),
    (109.2, 'cpu_frequency', 'state=0 cpu_id=5'),
    (109.5, 'cpu_frequency', 'state=1000000 cpu_id=6'),
    (111.5, 'thermal_hw_freq_limit', 'cpu6 thermal limit frequency 4000000'),
    (112.0, 'cpu_frequency', 'state=3000000 cpu_id=7'),
    (112.2, 'sched_switch', 'state=9 cpu_id=7'),
    (112.5, 'thermal_hw_freq_limit', 'cpu0 thermal limit frequency 1000000'),
    (113.5, 'cpu_frequency', 'state=1000000 cpu_id=7'),
])
CYCLES = [(11.05, {7: 9e9}), (11.2, {7: 2e9}), (12.0, {7: 3e9, 5: 1.5e9}), (12.5, {6: 1e9}),
          (12.6, {7: 0}), (12.9, {7: 4e9}), (13.2, {7: 9e9})]
INSTRUCTIONS = [(11.05, {7: 1}), (11.2, {7: 4e9}), (12.0, {7: 3e9, 5: 3e9}), (12.5, {6: 2e9}),
                (12.6, {7: 1e9}), (12.9, {7: 2e9}), (13.2, {7: 1})]
ROWS = [{'uptime': u, 'tj1_max': t1, 'tj0_max': t0} for u, t1, t0 in
        ((110.5, 99000, 99000), (111.0, 80000, 50000), (112.0, 90000, 60000),
         (112.5, 85000, 70000), (113.0, 99000, 99000))]
M = {'uptime_start': 100.0, 'load_start': 110.0}


def window(cpu, a=111.0, b=113.0):
    return lta.window_stats('unused', M, ROWS, CYCLES, INSTRUCTIONS, EVENTS, cpu, a, b)


class Meta(unittest.TestCase):
    def parse(self, text):
        with tempfile.TemporaryDirectory() as d:
            (pathlib.Path(d) / 'meta.txt').write_text(text)
            return lta.meta(d)

    def test_synthetic(self):
        self.assertEqual(self.parse(META), {
            'label': 'x1', 'cpus': '6,7', 'kind': 'sha', 'load_s': '20', 'fixf': 'none', 'dyntj': '100000',
            'note': 'a=b', 'usb': '1', 'batt_temp': '387', 'cap': '52', 'uptime_start': 100.25,
            'load_start': 110.5, 'load_end': 131.75, 'abort': 'ABORT cpu 97000 at 120', 'aborted': '1'})

    def test_uptime_end_without_aborted(self):
        self.assertEqual(self.parse('uptime_end=140.0 1\nload_end=5 x\n'), {'load_end': 5.0})

    def test_archived_step(self):
        m = lta.meta(ROOT / 'data/load-thermal/20261007-relax/steps-dyntj/d100-p7')
        self.assertEqual(m, {
            'label': 'd100-p7', 'cpus': '7', 'kind': 'spin', 'load_s': '20', 'pre_s': '3', 'post_s': '10',
            'sampler_cpu': '5', 'fixf': 'none', 'dyntj': '100000', 'abort_tj': '102000', 'abort_batt': '450',
            'usb': '0', 'batt_temp': '387', 'cap': '52', 'status': 'Discharging',
            'uptime_start': 88627.27, 'load_start': 88631.32, 'load_end': 88657.59, 'aborted': '0'})

    def test_every_archived_step_has_window_bounds(self):
        steps = sorted(ROOT.glob('data/load-thermal/*/steps*/*/meta.txt'))
        self.assertGreater(len(steps), 20)
        for path in steps:
            with self.subTest(step=str(path.parent.relative_to(ROOT))):
                m = lta.meta(path.parent)
                self.assertLess(m['uptime_start'], m['load_start'])
                self.assertLess(m['load_start'], m['load_end'])
                self.assertEqual(m['label'], path.parent.name)


class WindowStats(unittest.TestCase):
    def test_big_core(self):
        self.assertEqual(window(7), {'win': [1.0, 3.0], 'req_ghz': 2.5, 'lmh_ghz': 4.152, 'pmu_ghz': 3.0,
                                     'pmu_over_req': 1.2, 'ipc': 1.17, 'tj_median_c': 85.0})

    def test_policy6_other_core(self):
        self.assertEqual(window(6), {'win': [1.0, 3.0], 'req_ghz': 1.0, 'lmh_ghz': 4.152, 'pmu_ghz': 1.0,
                                     'pmu_over_req': 1.0, 'ipc': 2.0, 'tj_median_c': 85.0})

    def test_little_core_without_samples(self):
        self.assertEqual(window(0), {'win': [1.0, 3.0], 'req_ghz': None, 'lmh_ghz': 2.972, 'pmu_ghz': None,
                                     'pmu_over_req': None, 'ipc': None, 'tj_median_c': 60.0})

    def test_zero_request_is_reported_as_missing(self):
        self.assertEqual(window(5), {'win': [1.0, 3.0], 'req_ghz': None, 'lmh_ghz': 2.972, 'pmu_ghz': 1.5,
                                     'pmu_over_req': None, 'ipc': 2.0, 'tj_median_c': 60.0})

    def test_window_after_all_samples(self):
        self.assertEqual(window(7, 120.0, 121.5), {'win': [10.0, 11.5], 'req_ghz': 1.0, 'lmh_ghz': 4.0,
                                                   'pmu_ghz': None, 'pmu_over_req': None, 'ipc': None,
                                                   'tj_median_c': None})


if __name__ == '__main__':
    unittest.main(verbosity=2)
