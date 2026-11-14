#!/usr/bin/env -S uv run --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# ///
"""Offline tests for scripts/deploy_inplace.sh (issue #1 F8).

Runs the real script in sh against a temporary module directory and work directory
(XTC_DEPLOY_MOD / XTC_DEPLOY_WORK). `busybox unzip` is provided by a Python stub,
`cp` is wrapped only to inject faults (corrupted copy, failed copy); the real cp and
cmp do the work. ctl.sh inside the test ZIP only records "restart". Never touches
the real module or sysfs.
"""
import hashlib
import os
import shutil
import subprocess
import sys
import tempfile
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'scripts/deploy_inplace.sh'
REAL_CP = shutil.which('cp')

OLD = {'module.prop': 'version=old\n', 'xtcd': 'echo old-run\n', 'ctl.sh': 'echo "$1" >> "$XTC_TEST_LOG"\n',
       'thermal/a.conf': 'old-a\n', 'thermal/stale.conf': 'stale\n', 'thermal/manifest.txt': 'a.conf x y\nstale.conf x z\n'}
NEW = {'module.prop': 'id=xiaomi17_charge_thermal\nversion=new\n', 'xtcd': 'echo new-run\n', 'ctl.sh': 'echo "$1" >> "$XTC_TEST_LOG"\n[ -z "$XTC_RESTART_FAIL" ]\n',
       'thermal/a.conf': 'new-a\n', 'thermal/manifest.txt': 'a.conf x w\n', 'newfile.txt': 'added\n',
       'customize.sh': 'echo install-only\n', 'META-INF/com/google/android/updater-script': '#MAGISK\n'}

BUSYBOX = '''#!/bin/sh
[ "$1" = unzip ] || exit 127
shift; z=""; d=""
while [ $# -gt 0 ]; do case "$1" in -d) d=$2; shift 2;; -*) shift;; *) z=$1; shift;; esac; done
exec python3 -c 'import sys,zipfile; zipfile.ZipFile(sys.argv[1]).extractall(sys.argv[2])' "$z" "$d"
'''
# 只对写入模块目录的复制注入故障：corrupt = 复制后改写目标字节；fail = 不复制并返回 1；
# etxtbsy = 直接写模块目录下的 xtcd 一律失败（内核拒绝覆盖正在运行的程序），经临时名 mv 不受影响。
# once = 只注入一次（回滚时的复制正常）；always = 每次都注入（模拟回滚也失败）
# 对备份目录的复制另有两种：backup_fail = 备份复制失败；backup_corrupt = 备份复制成功但内容与模块目录不一致。
CPWRAP = '''#!/bin/sh
eval "dst=\\${$#}"
if [ "$XTC_FAULT" = etxtbsy ]; then
  case "$dst" in "$XTC_MOD"/xtcd) echo "cp: $dst: Text file busy" >&2; exit 1;; esac
  exec "$REAL_CP" "$@"
fi
case "$dst" in "$XTC_WORK"/module-backup-*)
  if [ "$XTC_FAULT" = backup_fail ]; then echo "cp: injected failure" >&2; exit 1; fi
  if [ "$XTC_FAULT" = backup_corrupt ]; then "$REAL_CP" "$@" || exit $?; echo corrupted >> "$dst/module.prop"; exit 0; fi;;
esac
case "$dst" in "$XTC_MOD"/*"$XTC_FAULT_FILE")
  if [ "$XTC_FAULT_WHEN" = always ] || [ ! -e "$XTC_FLAG" ]; then
    : > "$XTC_FLAG"
    [ -n "$XTC_RM_BACKUP" ] && rm -rf "$XTC_WORK"/module-backup-*
    if [ "$XTC_FAULT" = fail ]; then echo "cp: injected failure" >&2; exit 1; fi
    "$REAL_CP" "$@" || exit $?
    echo corrupted >> "$dst"; exit 0
  fi;;
esac
exec "$REAL_CP" "$@"
'''
CHMODWRAP = '''#!/bin/sh
eval "dst=\\${$#}"
case "$dst" in "$XTC_MOD"/*"$XTC_CHMOD_FAIL") [ -n "$XTC_CHMOD_FAIL" ] && [ ! -e "$XTC_FLAG.chmod" ] && { : > "$XTC_FLAG.chmod"; echo "chmod: injected failure" >&2; exit 1; };; esac
exec "$REAL_CHMOD" "$@"
'''


def tree(d):
    d = Path(d)
    return {str(p.relative_to(d)): p.read_bytes() for p in sorted(d.rglob('*')) if p.is_file()}


def setup(t):
    t = Path(t)
    mod, work, bin_ = t / 'mod', t / 'work', t / 'bin'
    for p in (mod, work, bin_):
        p.mkdir()
    for k, v in OLD.items():
        (mod / k).parent.mkdir(parents=True, exist_ok=True)
        (mod / k).write_text(v)
    z = t / 'cand.zip'
    with zipfile.ZipFile(z, 'w') as zf:
        for k, v in NEW.items():
            zf.writestr(k, v)
    for name, body in (('busybox', BUSYBOX), ('cp', CPWRAP), ('chmod', CHMODWRAP)):
        (bin_ / name).write_text(body)
        (bin_ / name).chmod(0o755)
    return mod, work, bin_, z


def arrange(mod, z, nested, other_id, v2):
    """按用例改坏候选 ZIP 或模块目录。"""
    if nested:   # 打包时多套了一层目录
        with zipfile.ZipFile(z, 'w') as zf:
            for k, v in NEW.items():
                zf.writestr('xiaomi17_charge_thermal/' + k, v)
    if other_id:   # 根目录有 xtcd，但 module.prop 属于其他模块：只靠 id 判断拦截
        with zipfile.ZipFile(z, 'w') as zf:
            for k, v in NEW.items():
                zf.writestr(k, 'id=other\nversion=new\n' if k == 'module.prop' else v)
    if v2:   # 模块目录还是 v2 的 shell 守护安装
        (mod / 'run.sh').write_text('echo v2-run\n')


def deploy_env(t, mod, work, bin_, fault, fault_file, when, chmod_fail, restart_fail, rm_backup):
    return dict(os.environ, PATH=f'{bin_}:{os.environ["PATH"]}', REAL_CP=REAL_CP,
                XTC_DEPLOY_MOD=str(mod), XTC_DEPLOY_WORK=str(work), XTC_MOD=str(mod),
                XTC_TEST_LOG=f'{t}/ctl.log', XTC_FLAG=f'{t}/flag',
                REAL_CHMOD=shutil.which('chmod'), XTC_CHMOD_FAIL=chmod_fail, XTC_RESTART_FAIL=restart_fail,
                XTC_WORK=str(work), XTC_RM_BACKUP=rm_backup,
                XTC_FAULT=fault or '', XTC_FAULT_FILE=fault_file if fault else '/nonexistent', XTC_FAULT_WHEN=when)


def observe(t, mod, work, before, r):
    """部署脚本跑完后的模块目录、重启记录、备份与临时目录。"""
    after = tree(mod)
    restarts = Path(f'{t}/ctl.log').read_text().split() if Path(f'{t}/ctl.log').exists() else []
    backups = sorted(p.name for p in work.iterdir() if p.name.startswith('module-backup-'))
    leftovers = sorted(p.name for p in work.iterdir() if p.name.startswith('unz-'))
    expected_new = {k: v.encode() for k, v in NEW.items() if not k.startswith('META-INF/') and k != 'customize.sh'}
    backup_ok = bool(backups) and tree(work / backups[0]) == before
    return {'rc': r.returncode, 'wiped': not after, 'out': r.stdout + r.stderr, 'restarted': restarts.count('restart'),
            'same_as_before': after == before, 'same_as_new': after == expected_new,
            'backups': len(backups), 'backup_ok': backup_ok, 'leftovers': len(leftovers)}


def run(name, fault=None, fault_file='ctl.sh', when='once', sha=None, chmod_fail='', restart_fail='', nested=False, rm_backup='', other_id=False, v2=False):
    with tempfile.TemporaryDirectory(prefix='xtc_deploy_') as t:
        mod, work, bin_, z = setup(t)
        arrange(mod, z, nested, other_id, v2)
        before = tree(mod)
        env = deploy_env(t, mod, work, bin_, fault, fault_file, when, chmod_fail, restart_fail, rm_backup)
        digest = sha or hashlib.sha256(z.read_bytes()).hexdigest()
        r = subprocess.run([os.environ.get('TEST_SHELL', 'sh'), str(SCRIPT), str(z), digest],
                           env=env, text=True, capture_output=True, check=False)
        return observe(t, mod, work, before, r)


CASES = [
    ('正常部署', {}, {'rc': 0, 'restarted': 1, 'same_as_new': True, 'backups': 1, 'backup_ok': True, 'leftovers': 0}),
    ('哈希不符不动模块', {'sha': '0' * 64}, {'rc': 1, 'restarted': 0, 'same_as_before': True, 'backups': 0}),
    ('复制后字节不符：回滚且不重启', {'fault': 'corrupt'}, {'rc': 1, 'restarted': 0, 'same_as_before': True, 'backups': 1, 'backup_ok': True}),
    ('复制失败：回滚且不重启', {'fault': 'fail'}, {'rc': 1, 'restarted': 0, 'same_as_before': True, 'backups': 1, 'backup_ok': True}),
    ('载荷文件复制后不符：回滚', {'fault': 'corrupt', 'fault_file': 'thermal/a.conf'}, {'rc': 1, 'restarted': 0, 'same_as_before': True}),
    ('回滚也失败：报告失败、保留备份、不重启', {'fault': 'corrupt', 'when': 'always'}, {'rc': 2, 'restarted': 0, 'backups': 1, 'backup_ok': True}),
    ('权限设置失败：回滚且不重启', {'chmod_fail': 'xtcd'}, {'rc': 1, 'restarted': 0, 'same_as_before': True, 'backups': 1}),
    ('文件已更新但守护重启失败：单独退出码', {'restart_fail': '1'}, {'rc': 3, 'restarted': 1, 'same_as_new': True, 'backups': 1}),
    ('ZIP 多套一层目录：不部署不重启', {'nested': True}, {'rc': 1, 'restarted': 0, 'same_as_before': True, 'backups': 0, 'leftovers': 0}),
    ('ZIP 根目录是其他模块（id=other）：不部署不重启', {'other_id': True}, {'rc': 1, 'restarted': 0, 'same_as_before': True, 'backups': 0, 'leftovers': 0}),
    ('模块目录是 v2 安装：不部署不重启', {'v2': True}, {'rc': 1, 'restarted': 0, 'same_as_before': True, 'backups': 0, 'leftovers': 0}),
    ('回滚时备份已不在：不删光模块目录', {'fault': 'fail', 'rm_backup': '1'}, {'rc': 2, 'restarted': 0, 'wiped': False}),
    ('xtcd 写临时名失败：报复制失败并回滚', {'fault': 'fail', 'fault_file': '.xtcd.new'}, {'rc': 1, 'restarted': 0, 'same_as_before': True, 'backups': 1, 'backup_ok': True}),
    ('备份复制失败：不动模块', {'fault': 'backup_fail', 'fault_file': '/nonexistent'}, {'rc': 1, 'restarted': 0, 'same_as_before': True, 'backups': 0, 'leftovers': 0}),
    ('备份内容与模块目录不一致：不动模块', {'fault': 'backup_corrupt', 'fault_file': '/nonexistent'}, {'rc': 1, 'restarted': 0, 'same_as_before': True, 'backup_ok': False, 'leftovers': 0}),
    ('正在运行的 xtcd 不能原地覆盖：经临时名替换后部署成功', {'fault': 'etxtbsy', 'when': 'always'}, {'rc': 0, 'restarted': 1, 'same_as_new': True, 'backups': 1, 'leftovers': 0}),
]

MUST_SAY = {'复制后字节不符：回滚且不重启': '已回滚', '复制失败：回滚且不重启': '已回滚',
            '回滚也失败：报告失败、保留备份、不重启': '回滚未确认', '权限设置失败：回滚且不重启': '已回滚',
            '文件已更新但守护重启失败：单独退出码': '文件已更新', 'ZIP 多套一层目录：不部署不重启': 'ZIP 结构不对',
            'ZIP 根目录是其他模块（id=other）：不部署不重启': 'ZIP 结构不对',
            '模块目录是 v2 安装：不部署不重启': '不支持原地升级',
            '回滚时备份已不在：不删光模块目录': '回滚未确认',
            'xtcd 写临时名失败：报复制失败并回滚': '复制 xtcd 失败',
            '备份复制失败：不动模块': '备份未确认', '备份内容与模块目录不一致：不动模块': '备份未确认'}

if __name__ == '__main__':
    fails = 0
    for name, kw, expect in CASES:
        got = run(name, **kw)
        bad = {k: got[k] for k in expect if got[k] != expect[k]}
        if name in MUST_SAY and MUST_SAY[name] not in got['out']:
            bad['out'] = got['out'][-300:]
        ok = not bad
        fails += not ok
        print(f"{name}: {'PASS' if ok else 'FAIL'}")
        if not ok:
            print('  mismatch:', bad)
            print('  output:', got['out'].strip()[-600:])
    print(f'SUMMARY: {len(CASES) - fails} PASS, {fails} FAIL')
    sys.exit(1 if fails else 0)
