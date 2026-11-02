#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""v3 Go 守护与 v2 shell 守护的逐轮对拍（离线，只用临时目录，不碰真实 sysfs）。

同一场景分别驱动两份完全相同的假目录树：shell 侧是 module/v2/run.sh（函数库原地展开）把全部
绝对路径重定向到假目录后的完整副本（含启动段、主循环与退出清理）；Go 侧是本机架构的 xtcd，
XTC_SYSROOT 指向假目录、XTC_V2_COMPAT=1、XTC_TICK_MS=0。两侧按步进协议逐轮前进：
第 k 轮开始前等待 <步进目录>/step-k 出现，做完写 done-k；本脚本每轮先改输入（温度、节点、
开机秒数、配置文件），再放行两侧，然后比较两棵树：state.txt（去掉 ts/ts_epoch 与 v3 新增键）、
engine.log（去掉时间戳、把各自根目录换成 $ROOT）、所有节点文件、配置层目标目录、数据目录记录。
退出后再比较一次（退出清理）。任一场景任一轮有差异即失败并打印差异。

用法: uv run --locked --script scripts/test_daemon_parity.py [--go <xtcd 本机版>] [--scenario 名 ...] [--keep] [--shell-only]
  --go 省略时先用 scripts/build_daemon.sh --host 构建；--keep 保留临时目录便于查看；--shell-only 只跑 shell 侧（检查副本本身能跑）。
"""
import argparse, hashlib, os, re, shutil, subprocess, sys, tempfile, time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
V2 = ROOT / 'module/v2'
sys.path.insert(0, str(ROOT / 'scripts'))
from parity_scenarios import SCENARIOS, BASE_CONF  # noqa: E402

SOURCE_RE = re.compile(r'^\. "\$SELFDIR/([\w.-]+\.sh)"\n', re.M)
V3_ONLY_KEYS = {'rt_hyst_th', 'gpu_hyst_th'}
IGNORE_STATE = {'ts', 'ts_epoch'}


def daemon_source():
    text = (V2 / 'run.sh').read_text(encoding='utf-8')
    return SOURCE_RE.sub(lambda m: (V2 / m.group(1)).read_text(encoding='utf-8'), text)


def sha(b):
    return hashlib.sha256(b).hexdigest()


# ---------------------------------------------------------------- 假目录树
ZONES = [('pa_therm1', 36000), ('charger_therm', 35000), ('pa_therm2', 36000), ('quiet_therm', 38000), ('wifi_therm', 37000),
         ('battery', 33000), ('cpu_therm', 40000), ('cpu-0-0', 50000), ('cpu-0-1', 51000), ('cpu-1-0', 52000), ('cpullc-0', 48000),
         ('gpuss-0', 47000), ('nsphmx-0', 45000), ('cpu-hw-trip-0', 55000), ('cpu-hw-trip-1', 54000), ('other_therm', 30000)]
CDEVS = [('cpu-cluster0', '0'), ('cpu-cluster1', '0'), ('gpu', '0'), ('thermal-cpufreq-0', '0')]


def build_tree(d: Path, conf_text: str, layer_ok=True, go_side=False):
    """造一棵与真机同构的假目录树；返回模块目录副本路径。Go 侧的模块目录不放 v2 的守护脚本（它们在 v3 的废弃清单里）。"""
    sysroot = d
    th = d / 'sys/class/thermal'
    for i, (t, temp) in enumerate(ZONES):
        z = th / f'thermal_zone{i + 20}'
        z.mkdir(parents=True)
        (z / 'type').write_text(t + '\n')
        (z / 'temp').write_text(f'{temp}\n')
        if t.startswith('cpu-hw-trip'):
            (z / 'trip_point_0_temp').write_text('95000\n')
        if t.startswith(('gpuss', 'nsphmx')):
            (z / 'trip_point_2_temp').write_text('95000\n')
    for i, (t, st) in enumerate(CDEVS):
        c = th / f'cooling_device{i + 30}'
        c.mkdir(parents=True)
        (c / 'type').write_text(t + '\n')
        (c / 'cur_state').write_text(st + '\n')
    tm = th / 'thermal_message'
    tm.mkdir()
    (tm / 'cpu_nolimit_temp').write_text('0\n')
    (tm / 'sconfig').write_text('0\n')
    (tm / 'dynamic_tj').write_text('95000\n')
    for rel, v in [('sys/class/xm_power/charger/charger_thermal/wired_thermal_remove', '0'),
                   ('sys/class/xm_power/charger/charger_thermal/wired_ctrl_limit', '0'),
                   ('sys/class/xm_power/cp_master/tdie', '400'), ('sys/class/xm_power/cp_master/vbus', '0'),
                   ('sys/class/xm_power/cp_master/ibus', '0'),
                   ('sys/class/power_supply/battery/temp', '330'), ('sys/class/power_supply/battery/current_now', '-500000'),
                   ('sys/class/power_supply/usb/online', '1'), ('sys/class/power_supply/usb/voltage_now', '9000000'),
                   ('sys/class/power_supply/usb/current_now', '1000000'),
                   ('sys/devices/system/cpu/cpufreq/boost', '1'),
                   ('sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq', '3628800'),
                   ('sys/devices/system/cpu/cpufreq/policy0/scaling_min_freq', '710400'),
                   ('sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq', '4608000'),
                   ('sys/devices/system/cpu/cpufreq/policy6/scaling_min_freq', '1017600'),
                   ('sys/class/kgsl/kgsl-3d0/max_gpuclk', '1200000000'),
                   ('sys/class/kgsl/kgsl-3d0/gpu_available_frequencies', '1200000000 1100000000 1000000000 900000000'),
                   ('proc/uptime', '1000.00 4000.00'),
                   ('proc/mounts', 'tmpfs /data/adb/x tmpfs rw 0 0\n/dev/block/dm-1 /sys/class/thermal/thermal_message/cpu_nolimit_temp ext4 rw 0 0')]:
        p = sysroot / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(v + '\n')
    vote = sysroot / 'dev/ksm_wnuw/ngn_fsjb/business-votable/curr_max'
    vote.mkdir(parents=True)
    (vote / 'status').write_text('curr_max: adapter: en=1 v=12000\ncurr_max: jeita: en=1 v=8136\neffective=jeita type=Min v=8136\n')
    (vote / 'force_active').write_text('0\n')
    (vote / 'force_val').write_text('0\n')
    # 模块目录副本：v2 的脚本、标定表与 module.prop；四套载荷换成两文件的合成载荷（原厂哈希与 odm 副本一致）
    mod = d / 'mod'
    mod.mkdir()
    for n in ['run.sh', 'run_core.sh', 'run_layer.sh', 'clean.sh', 'module.prop', 'freq_table.conf', 'gpu_freq_table.conf']:
        if go_side and n.startswith('run'):
            continue
        shutil.copyfile(V2 / n, mod / n)
    odm = d / 'odm/etc'
    odm.mkdir(parents=True)
    stock = {'thermal-normal.conf': b'stock-normal', 'thermal-camera.conf': b'stock-camera'}
    for n, b in stock.items():
        (odm / n).write_bytes(b if layer_ok else b + b'-changed')
    for setname, tag in [('thermal', 'base'), ('thermal-nogpu', 'nogpu'), ('thermal-nochg', 'nochg'), ('thermal-nogpu-nochg', 'nogpu-nochg')]:
        sd = mod / setname
        sd.mkdir()
        lines = []
        for n, b in stock.items():
            out = b'layer-' + n.encode() + b'-' + tag.encode() if n == 'thermal-normal.conf' else b'layer-camera'
            (sd / n).write_bytes(out)
            lines.append(f'{n} {sha(b)} {sha(out)}\n')
        (sd / 'manifest.txt').write_text(''.join(lines))
    (d / 'data/vendor/thermal/config').mkdir(parents=True)
    (d / 'data/adb').mkdir(parents=True)
    data = d / 'xtc-data'
    data.mkdir()
    (data / 'config.conf').write_text(conf_text)
    os.utime(data / 'config.conf', (1700000000, 1700000000))
    (d / 'step').mkdir()
    (d / 'bin').mkdir()
    for name, body in STUBS.items():
        p = d / 'bin' / name
        p.write_text(body)
        p.chmod(0o755)
    return mod


# 外部命令替身：两侧共用同一套（Go 侧只会调用 setprop 与 restorecon，mi_thermald 的 PID 从假 /proc 读）
STUBS = {
    'setprop': '''#!/bin/sh
# 记录一次 mi_thermald 重启，并让假 /proc 里的 mi_thermald 换一个 PID（9001、9002…）
n=$(cat "$XTC_FAKE/restarts" 2>/dev/null || echo 0); n=$((n+1)); echo "$n" > "$XTC_FAKE/restarts"
rm -rf "$XTC_FAKE"/proc/9[0-9][0-9][0-9]
mkdir -p "$XTC_FAKE/proc/$((9000+n))"
printf 'mi_thermald\\n' > "$XTC_FAKE/proc/$((9000+n))/comm"
printf '/vendor/bin/mi_thermald\\0' > "$XTC_FAKE/proc/$((9000+n))/cmdline"
exit 0
''',
    'pidof': '''#!/bin/sh
for d in "$XTC_FAKE"/proc/9[0-9][0-9][0-9]; do [ -d "$d" ] && [ "$(cat "$d/comm" 2>/dev/null)" = "$1" ] && echo "${d##*/}"; done
exit 0
''',
    'restorecon': '#!/bin/sh\nexit 0\n',
    'chattr': '#!/bin/sh\nexit 0\n',
    'chown': '#!/bin/sh\nexit 0\n',
    'sleep': '#!/bin/sh\nexit 0\n',
}


def shell_replay(d: Path, mod: Path, ticks: int) -> Path:
    """v2 守护完整副本：绝对路径重定向到假目录，主循环改为步进协议，跑满轮数后走退出清理。"""
    s = daemon_source()
    s = s.replace('SELFDIR=$(dirname "$0")', 'SELFDIR="$XTC_MODDIR"')
    head, loop = s.split('\nwhile :; do\n  sleep 2\n', 1)
    body, _ = loop.rsplit('\ndone', 1)
    gate = '''
step_wait() { while [ ! -e "$XTC_STEP/step-$1" ]; do command sleep 0.005; done; }
step_done() { : > "$XTC_STEP/done-$1"; }
j=0
while [ "$j" -lt "$XTC_TICKS" ]; do
  j=$((j+1)); step_wait "$j"
'''
    s = head + gate + body + '\n  step_done "$j"\ndone\nexit 0\n'
    for old, new in [('/sys/', '$XTC_FAKE/sys/'), ('/dev/*/*/business-votable', '$XTC_FAKE/dev/*/*/business-votable'),
                     ('/proc/', '$XTC_FAKE/proc/'), ('/data/vendor/thermal/config', '$XTC_FAKE/data/vendor/thermal/config'),
                     ('/odm/etc', '$XTC_FAKE/odm/etc'), ('/data/adb/modules/Eclipse', '$XTC_FAKE/data/adb/modules/Eclipse'),
                     ('/data/adb/xiaomi_charge_thermal', '$XTC_FAKE/xtc-data')]:
        s = s.replace(old, new)
    s = s.replace('export PATH="/data/adb/ksu/bin:/data/adb/magisk:/system/bin:$PATH"', 'export PATH="$XTC_FAKE/bin:$PATH"')
    for bad in ('/sys/', '/odm/', '/data/adb/'):
        left = s.replace('$XTC_FAKE' + bad, '')
        assert bad not in left, f'未重定向的路径 {bad}: ' + left[max(0, left.index(bad) - 80):left.index(bad) + 80]
    p = d / 'replay.sh'
    p.write_text(s)
    return p


# ---------------------------------------------------------------- 比较
def snapshot(d: Path):
    out = {}
    for p in sorted(d.rglob('*')):
        if not p.is_file():
            continue
        rel = p.relative_to(d).as_posix()
        if rel.startswith(('step/', 'bin/', 'mod/', 'replay.sh')) or rel in ('xtc-data/engine.pid', 'xtc-data/daemon.lock/pid', 'xtc-data/daemon.lock/conf.ref', 'restarts'):
            continue
        try:
            text = p.read_bytes().decode('utf-8', 'replace')
        except OSError:
            text = '<unreadable>'
        if rel == 'xtc-data/state.txt':
            lines = [l for l in text.splitlines() if l.split('=', 1)[0] not in IGNORE_STATE | V3_ONLY_KEYS]
            text = '\n'.join(lines)
        elif rel == 'xtc-data/engine.log':
            text = '\n'.join(re.sub(r'^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d ', '', l) for l in text.splitlines())
        text = text.replace(str(d), '$ROOT')
        out[rel] = text
    return out


def diff(a, b):
    lines = []
    for k in sorted(set(a) | set(b)):
        if a.get(k) != b.get(k):
            lines.append(f'--- {k}\n  shell: {a.get(k)!r}\n  go:    {b.get(k)!r}')
    return lines


# ---------------------------------------------------------------- 运行
class Side:
    def __init__(self, d, mod, proc):
        self.d, self.mod, self.proc = d, mod, proc

    def step(self, k):
        (self.d / 'step' / f'step-{k}').touch()

    def wait_done(self, k, timeout=30):
        """返回 'done'、'exited'（本轮没做完就退出了，例如模块目录消失）或 'timeout'。"""
        t0 = time.time()
        while not (self.d / 'step' / f'done-{k}').exists():
            if self.proc.poll() is not None:
                return 'exited'
            if time.time() - t0 > timeout:
                return 'timeout'
            time.sleep(0.005)
        return 'done'


def apply_inputs(d: Path, inputs: dict, tick: int):
    for rel, v in inputs.items():
        p = d / rel
        if v is None:
            if p.is_dir():
                shutil.rmtree(p)
            elif p.exists():
                p.unlink()
            continue
        if rel == 'xtc-data/config.conf':
            p.write_text(v)
            os.utime(p, (1700000000 + tick, 1700000000 + tick))   # 整秒递增：两侧的秒级与纳秒级 mtime 比较都能发现
            continue
        if isinstance(v, tuple) and v[0] == 'chmod':
            p.chmod(v[1])
            continue
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(v + ('' if v.endswith('\n') else '\n'))


def run_scenario(name, sc, go_bin, keep, shell_only):
    base = Path(tempfile.mkdtemp(prefix=f'xtc_parity_{name}_'))
    conf = sc.get('conf', BASE_CONF)
    sides = {}
    for side in (['shell'] if shell_only else ['shell', 'go']):
        d = base / side
        d.mkdir()
        mod = build_tree(d, conf, layer_ok=sc.get('layer_ok', True), go_side=(side == 'go'))
        # 第 1 轮的输入在两侧进程启动前写好：启动段（节点发现、首轮接管）不经步进门，
        # 启动后再写会与启动段竞速（Go 启动比 sh 快，可能一侧看到改动一侧没看到）
        apply_inputs(d, sc['inputs'].get(1, {}), 1)
        env = dict(os.environ, XTC_FAKE=str(d), XTC_DATA=str(d / 'xtc-data'), XTC_MODDIR=str(mod), XTC_STEP=str(d / 'step'),
                   XTC_TICKS=str(sc['ticks']), XTC_LAYER_DST=str(d / 'data/vendor/thermal/config'), XTC_LAYER_ODM=str(d / 'odm/etc'),
                   XTC_LAYER_PEER=str(d / 'data/adb/modules/Eclipse'), PATH=f'{d / "bin"}:{os.environ["PATH"]}')
        if side == 'shell':
            cmd = [os.environ.get('TEST_SHELL', 'sh'), str(shell_replay(d, mod, sc['ticks']))]
        else:
            env.update(XTC_SYSROOT=str(d), XTC_TOOLBIN=str(d / 'bin'), XTC_V2_COMPAT='1', XTC_TICK_MS='0', XTC_MAX_TICKS=str(sc['ticks']), XTC_NODE_WAIT_S='0',
                       XTC_STEP_DIR=str(d / 'step'))
            cmd = [str(go_bin)]
        logf = open(d / 'stdout.txt', 'w')
        proc = subprocess.Popen(cmd, env=env, cwd=str(d), stdout=logf, stderr=subprocess.STDOUT, stdin=subprocess.DEVNULL)
        sides[side] = Side(d, mod, proc)
    problems = []
    try:
        for k in range(1, sc['ticks'] + 1):
            inputs = sc['inputs'].get(k, {}) if k > 1 else {}
            for s in sides.values():
                apply_inputs(s.d, inputs, k)
                s.step(k)
            status = {side: s.wait_done(k) for side, s in sides.items()}
            for side, st in status.items():
                if st == 'timeout':
                    problems.append(f'第 {k} 轮：{side} 侧超时没有完成')
            if problems:
                break
            if len(set(status.values())) > 1:
                problems.append(f'第 {k} 轮：两侧进度不同 {status}')
                break
            if status[next(iter(status))] == 'exited':
                break   # 两侧都在本轮退出（如模块目录消失），退出后再比较一次
            if not shell_only:
                dl = diff(snapshot(sides['shell'].d), snapshot(sides['go'].d))
                if dl:
                    problems.append(f'第 {k} 轮有差异：\n' + '\n'.join(dl))
                    break
        for s in sides.values():
            if problems:   # 已有差异：两侧可能还卡在步进等待，直接结束
                s.proc.kill()
                continue
            try:
                s.proc.wait(timeout=20)
            except subprocess.TimeoutExpired:
                s.proc.kill()
                problems.append('退出超时')
        if not problems and not shell_only:
            dl = diff(snapshot(sides['shell'].d), snapshot(sides['go'].d))
            if dl:
                problems.append('退出清理后有差异：\n' + '\n'.join(dl))
        for side, s in sides.items():
            if s.proc.returncode not in (0, None):
                problems.append(f'{side} 侧退出码 {s.proc.returncode}：' + (s.d / 'stdout.txt').read_text()[-400:])
    finally:
        for s in sides.values():
            if s.proc.poll() is None:
                s.proc.kill()
        if keep or problems:
            print(f'  目录保留: {base}')
        else:
            shutil.rmtree(base, ignore_errors=True)
    return problems


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument('--go')
    ap.add_argument('--scenario', action='append')
    ap.add_argument('--keep', action='store_true')
    ap.add_argument('--shell-only', action='store_true')
    a = ap.parse_args(argv)
    go_bin = None
    bin_tmp = None
    if not a.shell_only:
        if a.go:
            go_bin = Path(a.go).resolve()
        else:
            bin_tmp = Path(tempfile.mkdtemp(prefix='xtc_parity_bin_'))
            go_bin = bin_tmp / 'xtcd'
            subprocess.run(['bash', str(ROOT / 'scripts/build_daemon.sh'), '--host', str(go_bin)], check=True, stdout=subprocess.DEVNULL)
    names = a.scenario or list(SCENARIOS)
    failed = 0
    for n in names:
        problems = run_scenario(n, SCENARIOS[n], go_bin, a.keep, a.shell_only)
        print(('PASS ' if not problems else 'FAIL ') + n)
        for p in problems:
            print('  ' + p.replace('\n', '\n  '))
        failed += bool(problems)
    print(f'SUMMARY: {len(names) - failed} PASS, {failed} FAIL')
    if bin_tmp is not None:
        shutil.rmtree(bin_tmp, ignore_errors=True)
    return 1 if failed else 0


if __name__ == '__main__':
    sys.exit(main())
