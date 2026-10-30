"""对拍场景（供 test_daemon_parity.py 导入）。

每个场景：conf（配置文件文本，回差置 0 等于 v2 行为）、ticks（轮数）、inputs（第 k 轮开始前写入的
节点值或文件：键是假目录里的相对路径，值是文本；None 表示删除；('chmod', 0o444) 表示改权限）。
温度单位：thermal_zone 为 m°C，电池 temp 与 CP tdie 为 0.1°C。开机秒数 proc/uptime 由场景推进。
"""
BASE_CONF = '''# 对拍基准配置：回差 0 等于 v2
ENABLE=1
RUNTIME_ENABLE=1
RUNTIME_CURVE=420:3187200/4262400 460:2745600/3859200 500:2227200/3129600 540:1900800/2880000
RUNTIME_WITHDRAW=570
RUNTIME_HYST=0
GPU_ENABLE=0
GPU_HYST=0
CHARGE_ENABLE=1
CHARGE_CLAMP=1
CHARGE_CURVE=400:8000 450:5000 480:0
CHARGE_HYST=10
FUSE_TEMP=480
TDIE_FUSE=850
TDIE_REARM=750
REARM_ENABLE=1
REARM_TEMP=430
REARM_HOLD=4
TJ_LAYER=1
TJ_TARGET=105000
TJ_GUARD=107000
TJ_GUARD_HOLD=4
TJ_GUARD_REARM=95000
TJ_GUARD_COOL=6
'''
Q = 'sys/class/thermal/thermal_zone23/temp'      # quiet_therm，体感公式里权重最大
BATT = 'sys/class/power_supply/battery/temp'
TDIE = 'sys/class/xm_power/cp_master/tdie'
USB = 'sys/class/power_supply/usb/online'
UP = 'proc/uptime'
CPU0 = 'sys/class/thermal/thermal_zone27/temp'   # cpu-0-0
CD0 = 'sys/class/thermal/cooling_device30/cur_state'


def up(sec):
    return f'{sec}.00 4000.00'


def ramp(path, values, start=1, step=1):
    return {start + i * step: {path: str(v)} for i, v in enumerate(values)}


def merge(*dicts):
    out = {}
    for d in dicts:
        for k, v in d.items():
            out.setdefault(k, {}).update(v)
    return out


SCENARIOS = {
    # 常温、接电、台账在场、配置层能接管：启动、接管、常态轮次与退出清理
    'steady': {'ticks': 8, 'inputs': ramp(UP, [1002 + 2 * i for i in range(8)])},
    # 体感升温跨过四档再降温（quiet_therm 从 38°C 升到 62°C 再回落）
    'heat': {'ticks': 26, 'inputs': merge(
        ramp(Q, [38000, 42000, 46000, 50000, 54000, 58000, 60000, 62000, 60000, 56000, 52000, 48000, 44000, 40000]),
        ramp(UP, [1002 + 2 * i for i in range(26)]))},
    # 电池保险丝：触发（FUSE_CPU_KEEP 默认 1）、保持、降温、持续 REARM_HOLD 后恢复
    'fuse_batt': {'ticks': 14, 'inputs': merge(
        ramp(BATT, [400, 470, 485, 486, 470, 440, 425, 420, 420, 420, 420, 420, 420, 420]),
        ramp(UP, [1002 + 2 * i for i in range(14)]))},
    # 电池保险丝且 FUSE_CPU_KEEP=0：整机退让、载荷换回保留 GPU 段
    'fuse_batt_keep0': {'ticks': 12, 'conf': BASE_CONF + 'FUSE_CPU_KEEP=0\n', 'inputs': merge(
        ramp(BATT, [400, 485, 486, 470, 440, 425, 420, 420, 420, 420, 420, 420]),
        ramp(UP, [1002 + 2 * i for i in range(12)]))},
    # 充电芯片保险丝：只撤充电，CPU 曲线保留；按 CP 温度恢复
    'fuse_tdie': {'ticks': 12, 'inputs': merge(
        ramp(TDIE, [400, 860, 870, 800, 740, 740, 740, 740, 740, 740, 740, 740]),
        ramp(UP, [1002 + 2 * i for i in range(12)]))},
    # 未接电（v2 兼容模式下照样每轮写 WTR、读 CP）与重新接电
    'unplug': {'ticks': 8, 'inputs': merge(ramp(USB, ['0', '0', '0', '1', '1', '0', '1', '1']), ramp(UP, [1002 + 2 * i for i in range(8)]))},
    # 充电曲线跨档与回差、充电器投票钳位
    'charge_bands': {'ticks': 12, 'inputs': merge(
        ramp(BATT, [380, 405, 430, 455, 460, 452, 445, 441, 438, 400, 380, 380]),
        {5: {'sys/class/thermal/thermal_zone23/temp': '38000', 'dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max/status': 'curr_max: adapter: en=1 v=3000\neffective=adapter type=Min v=3000\n'},
         9: {'dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max/status': 'curr_max: adapter: en=1 v=0\neffective=adapter type=Min v=0\n'}},
        ramp(UP, [1002 + 2 * i for i in range(12)]))},
    # 台账启动时缺失、第 4 轮出现、第 7 轮又消失
    'vote_missing': {'ticks': 9, 'inputs': merge(
        {1: {'dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max/status': None, 'dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max/force_active': None,
             'dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max/force_val': None, 'dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max': None},
         4: {'dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max/status': 'curr_max: adapter: en=1 v=12000\neffective=jeita type=Min v=8136\n',
             'dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max/force_active': '0', 'dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max/force_val': '0'},
         7: {'dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max': None}},
        ramp(UP, [1002 + 2 * i for i in range(9)]))},
    # ROM 副本中途变化：配置层撤下；改回后下一次复核（配置重载触发）重新接管
    'odm_mismatch': {'ticks': 10, 'inputs': merge(
        {3: {'odm/etc/thermal-camera.conf': 'stock-camera-changed'}, 4: {'xtc-data/config.conf': BASE_CONF + 'REASSERT=1\n'},
         7: {'odm/etc/thermal-camera.conf': 'stock-camera'}, 8: {'xtc-data/config.conf': BASE_CONF + 'REASSERT=0\n'}},
        ramp(UP, [1002 + 2 * i for i in range(10)]))},
    # 目标目录出现外来文件：撤下并 skip；外来文件消失后由配置重载触发复核
    'foreign_file': {'ticks': 8, 'inputs': merge(
        {3: {'data/vendor/thermal/config/thermal-normal.conf': 'outsider'}, 4: {'xtc-data/config.conf': BASE_CONF + 'REASSERT=1\n'},
         6: {'data/vendor/thermal/config/thermal-normal.conf': None}, 7: {'xtc-data/config.conf': BASE_CONF + 'REASSERT=0\n'}},
        ramp(UP, [1002 + 2 * i for i in range(8)]))},
    # 热重载：换曲线、关 GPU 段、关配置层、总开关关闭再打开
    'conf_reload': {'ticks': 14, 'inputs': merge(
        {3: {'xtc-data/config.conf': BASE_CONF.replace('RUNTIME_CURVE=420:3187200/4262400 460:2745600/3859200 500:2227200/3129600 540:1900800/2880000', 'RUNTIME_CURVE=360:3187200/4262400 400:2227200')},
         6: {'xtc-data/config.conf': BASE_CONF + 'GPU_STOCK_OFF=0\n'}, 9: {'xtc-data/config.conf': BASE_CONF + 'TJ_LAYER=0\n'},
         11: {'xtc-data/config.conf': BASE_CONF + 'ENABLE=0\n'}, 13: {'xtc-data/config.conf': BASE_CONF}},
        ramp(UP, [1002 + 2 * i for i in range(14)]))},
    # 冷却设备写不进去：上限写入读回失败，撤豁免并每轮重试；恢复可写后生效
    'cdev_write_fail': {'ticks': 8, 'inputs': merge(
        {1: {Q: '46000'}, 3: {CD0: ('chmod', 0o444)}, 6: {CD0: ('chmod', 0o644)}},
        ramp(UP, [1002 + 2 * i for i in range(8)]))},
    # 芯片温度保险：持续 TJ_GUARD_HOLD 秒 >= 107°C 退回 95000，冷却持续 TJ_GUARD_COOL 秒恢复；期间 CPU 核心温度失读一轮
    'tj_guard': {'ticks': 16, 'inputs': merge(
        ramp(CPU0, [50000, 108000, 108000, 108000, 108000, 108000, 90000, 90000, 'abc', 90000, 90000, 90000, 90000, 90000, 90000, 90000]),
        ramp(UP, [1002 + 2 * i for i in range(16)]))},
    # GPU 曲线启用、跨档、交还
    'gpu_curve': {'ticks': 12, 'conf': BASE_CONF + 'GPU_ENABLE=1\nGPU_CURVE=400:1100000000 450:900000000\nGPU_WITHDRAW=500\n', 'inputs': merge(
        ramp(Q, [38000, 42000, 46000, 50000, 54000, 50000, 46000, 42000, 38000, 38000, 38000, 38000]),
        ramp(UP, [1002 + 2 * i for i in range(12)]))},
    # 芯片温度曲线（实验项）与回差
    'tj_curve': {'ticks': 12, 'conf': BASE_CONF + 'TJ_CURVE=80000:3187200/4262400 90000:2227200\nTJ_CURVE_HYST=3000\n', 'inputs': merge(
        ramp(CPU0, [50000, 82000, 91000, 95000, 89000, 88000, 86000, 79000, 76000, 50000, 50000, 50000]),
        ramp(UP, [1002 + 2 * i for i in range(12)]))},
    # boost：外部改成 0 时校核回 1；配置关闭 boost 时写 0；再打开恢复
    'boost': {'ticks': 8, 'inputs': merge(
        {2: {'sys/devices/system/cpu/cpufreq/boost': '0'}, 4: {'xtc-data/config.conf': BASE_CONF + 'BOOST_ENABLE=0\n'},
         7: {'xtc-data/config.conf': BASE_CONF}},
        ramp(UP, [1002 + 2 * i for i in range(8)]))},
    # 模块目录消失：三轮后清理退出
    'moddir_gone': {'ticks': 6, 'inputs': merge({3: {'mod/module.prop': None}}, ramp(UP, [1002 + 2 * i for i in range(6)]))},
    # ROM 哈希从一开始就不符：配置层始终 skip，其余照常
    'odm_mismatch_boot': {'ticks': 4, 'layer_ok': False, 'inputs': ramp(UP, [1002 + 2 * i for i in range(4)])},
}
