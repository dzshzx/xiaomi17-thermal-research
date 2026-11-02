#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Export the repository's TJ/layer cases and the new hot-path cases for native phone shells.
Fixtures are written under this directory (Debian view) and paths are rewritten to the Android view."""
from pathlib import Path
import os, runpy, shutil, subprocess, sys
D = Path('/workspace/overhead2-20261020'); A = '/data/local/tmp/eta/overhead2-20261020'
R = Path('/workspace/repos/xiaomi17-thermal-research')
t = runpy.run_path(str(R / 'scripts/test_tj_layer.py'))
for tag in ('sh', 'bbash'):  # 每种 Shell 一份新夹具：用例会改写夹具，不能两种 Shell 共用
    N = D / ('native-tj-' + tag); shutil.rmtree(N, ignore_errors=True); N.mkdir(); ids = []
    for i, (name, body, expect, _) in enumerate(t['CASES']):
        d = N / str(i); d.mkdir(); t['fixture'](d)
        script = t['prelude'](d) + t['FUNCS'] + t['tail'](d) + body + '\n'
        (d / 'case.sh').write_text(script.replace(str(D), A))
        (d / 'expect').write_text(expect + '\n'); (d / 'name').write_text(name + '\n'); ids.append(str(i))
    (N / 'cases').write_text('\n'.join(ids) + '\n')
(D / 'run-tj.sh').write_text(f'''#!/system/bin/sh
O={A}/native-tj-$2
SH=$1; TAG=$2; fail=0; pass=0
while IFS= read -r id; do
 d="$O/$id"
 "$SH" "$d/case.sh" > "$d/$TAG.out" 2> "$d/$TAG.err"; rc=$?
 tail -n1 "$d/$TAG.out" > "$d/$TAG.last"
 if [ "$rc" = 0 ] && cmp -s "$d/$TAG.last" "$d/expect"; then pass=$((pass+1)); else
  fail=$((fail+1)); echo "FAIL $id rc=$rc $(cat "$d/name")"; cat "$d/expect" "$d/$TAG.last" "$d/$TAG.err"
 fi
done < "$O/cases"
echo "NATIVE_TJ $TAG PASS=$pass FAIL=$fail"
[ "$fail" = 0 ]
''')
(D / 'bbash').write_text('#!/system/bin/sh\nexec /data/adb/ksu/bin/busybox ash "$@"\n')
print('exported', len(ids), 'TJ cases')
# test_safety: its own exporter writes one script with portable ${D} fixtures
env = dict(os.environ, EXPORT_SHELL=str(D / 'native-safety.sh'))
r = subprocess.run(['uv', 'run', '--locked', '--script', str(R / 'scripts/test_safety.py')], env=env, capture_output=True, text=True, cwd=R)
print('safety export rc', r.returncode, r.stdout.strip().splitlines()[-1] if r.stdout.strip() else r.stderr[-300:])
# new hot-path cases
H = D / 'native-hot'; shutil.rmtree(H, ignore_errors=True); H.mkdir()
env = dict(os.environ, XTC_EXPORT_DIR=str(H), XTC_EXPORT_AS=A + '/native-hot')
r = subprocess.run(['uv', 'run', '--locked', '--script', str(R / 'scripts/test_daemon_overhead.py')], env=env, capture_output=True, text=True, cwd=R)
print('hot export rc', r.returncode, r.stdout.strip().splitlines()[-1] if r.stdout.strip() else r.stderr[-300:])
