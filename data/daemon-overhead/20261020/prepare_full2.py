#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Generate isolated full-loop replays for HEAD (v2.0.14) and the working-tree candidate.
Adapted from daemon-overhead-20261012-1218/prepare_full.py: all hardware/config paths are
redirected to regular-file copies under this directory; service/process control is stubbed."""
from pathlib import Path
import shutil, re, subprocess
D = Path('/workspace/overhead2-20261020'); A = Path('/data/local/tmp/eta/overhead2-20261020')
OLD = Path('/workspace/mounts/data/local/tmp/eta/daemon-overhead-20261012-1218')
R = Path('/workspace/repos/xiaomi17-thermal-research')
head = subprocess.run(['git', '-C', str(R), 'show', 'HEAD:module/v2/run.sh'], capture_output=True, text=True, check=True).stdout
cand = (R / 'module/v2/run.sh').read_text()
(D / 'baseline.run.sh').write_text(head); (D / 'candidate.run.sh').write_text(cand)


def fn(s, name):
    m = re.search(r'^' + name + r'\(\).*?^}\n', s, re.M | re.S)
    return m.group(0) if m else ''


for v, s in [('baseline', head), ('candidate', cand)]:
    F = D / ('full-' + v); shutil.rmtree(F, ignore_errors=True); F.mkdir()
    shutil.copytree(OLD / 'full-input', F, dirs_exist_ok=True)
    shutil.copytree(OLD / 'layer-fixture/mod', F / 'mod', dirs_exist_ok=True)
    for n in ['module.prop', 'freq_table.conf', 'gpu_freq_table.conf']:
        shutil.copyfile(R / 'module/v2' / n, F / 'mod' / n)
    shutil.copytree(OLD / 'layer-fixture/odm', F / 'odm', dirs_exist_ok=True)
    shutil.copytree(OLD / 'layer-fixture/dst', F / 'dst', dirs_exist_ok=True)
    (F / 'data').mkdir(exist_ok=True)
    shutil.copyfile(OLD / 'full-input/config.conf', F / 'data/config.conf')
    shutil.copyfile(OLD / 'layer-fixture/data/layer.manifest', F / 'data/layer.manifest')
    (F / 'data/engine.log').write_text('')
    AF = A / F.name
    defs = '# ============ 默认配置' + s.split('# ============ 默认配置', 1)[1].split('# ============ 启动', 1)[0]
    loop = s.split('\nwhile :; do\n  sleep 2\n', 1)[1].rsplit('\ndone', 1)[0]
    cleanup = fn(s, 'cleanup')
    nodes = s[s.index('TM=/sys/'):s.index('# votable 根目录')]
    freqs = s[s.index('CDEV_F0=""'):s.index('mkdir -p "$DATA"')]
    if 'conf_mark()' in s:
        conf = 'CONF_REF="$LOCK/conf.ref"\n' + fn(s, 'conf_dirty') + fn(s, 'conf_mark') + 'mkdir -p "$LOCK"; conf_mark\nBIND_AGE=0; NL_BIND=""\n'
    else:
        conf = 'CONF_MT=$(stat -c %Y "$CONF")\n'
    header = f'''#!/system/bin/sh
# Isolated full-loop replay. All hardware/config paths redirected to regular copies.
D='{AF}'; N=${{1:-5}}; DUE=${{2:-0}}
SELFDIR="$D/mod"; DATA="$D/data"; CONF="$DATA/config.conf"; LOG="$DATA/engine.log"
PIDF="$DATA/engine.pid"; STATEF="$DATA/state.txt"; LOCK="$DATA/daemon.lock"
XTC_DATA="$DATA"; XTC_MODDIR="$SELFDIR"; export XTC_DATA XTC_MODDIR
XTC_LAYER_DST="$D/dst"; XTC_LAYER_ODM="$D/odm"; XTC_LAYER_PEER="$D/no-peer"
'''
    setup = '''
setprop() { echo UNEXPECTED_setprop >&2; return 1; }
kill() { echo UNEXPECTED_kill >&2; return 1; }
mount() { echo UNEXPECTED_mount >&2; return 1; }
umount() { echo UNEXPECTED_umount >&2; return 1; }
chattr() { :; }; restorecon() { :; }; chown() { :; }
log() { :; }
load_conf; discover; discover_tj
''' + conf + '''CONF_SHA=$(sha_of "$CONF")
state=ARMED; hold=0; miss=0; RT_REL=0; RT_ACTIVE=1; RT_DESC=nolimit; RT_LAST=nolimit
CH_MODE=bypass; CH_BAND=0; TRIP_REASON=""; TRIP_SRC=""; BOOST_ACTIVE=0; BOOST_WARN=""; VOTE_WARNED=0
GPU_ACTIVE=1; GPU_DESC=nolimit; GPU_LAST=nolimit
LAYER=active; LAYER_SET=nogpu-nochg; LAYER_WANT=1:nogpu-nochg; LAYER_AGE=$DUE
TJ_STATE=armed
read_ticks() {
 IFS= read -r _bs < /proc/$$/stat; _bs=${_bs##*) }; set -- $_bs; shift 11
 S=$(($1+$2)); C=$(($3+$4)); IFS=' ' read -r U _rest < /proc/uptime
}
read_ticks; START_S=$S; START_C=$C; START_U=$U
j=0
while [ "$j" -lt "$N" ]; do
'''
    footer = '''
 j=$((j+1))
done
read_ticks
printf '%s,%s,%s,%s,%s,%s,%s\\n' "${D##*/}" "$N" "$DUE" "$START_U" "$U" "$((S-START_S))" "$((C-START_C))"
'''
    text = header + nodes + freqs + defs + cleanup + setup + loop + footer
    for old, new in [('/sys/', str(AF / 'sys') + '/'), ('/dev/*/*/business-votable/curr_max', str(AF / 'vote')),
                     ('/proc/mounts', str(AF / 'mounts')), ('/data/adb/modules/Eclipse', str(AF / 'no-peer'))]:
        text = text.replace(old, new)
    assert '/sys/' not in text.replace(str(AF / 'sys') + '/', '')
    assert '/data/adb/' not in text
    assert 'trap ' not in text
    (D / ('full-' + v + '.sh')).write_text(text)
print('Full loop fixtures generated')
