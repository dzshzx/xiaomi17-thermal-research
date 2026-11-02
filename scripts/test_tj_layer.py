#!/usr/bin/env -S uv run --locked --quiet --script
# /// script
# requires-python = ">=3.12"
# dependencies = []
#
# [tool.uv]
# exclude-newer = "3 days"
# ///
"""Offline tests for the run.sh configuration layer and chip-threshold guard.

Extracts the real layer_* / tj_* / tj_conf_check functions from module/v2/run.sh (with the
libraries it sources, run_core.sh and run_layer.sh, inlined in place) and
runs them in sh against temporary directories that stand in for /odm/etc,
/data/vendor/thermal/config, thermal_message/dynamic_tj and thermal zones.
setprop / pidof / chattr / restorecon are stubbed. Never touches sysfs.
"""
from pathlib import Path
import hashlib, os, re, subprocess, tempfile

ROOT = Path(__file__).resolve().parents[1]
MOD = ROOT / 'module/v2'
# run.sh 用 `. "$SELFDIR/<库>"` 载入函数库：截取前把这些行原地换成库文件内容，得到与单文件等价的源码
SOURCE_RE = re.compile(r'^\. "\$SELFDIR/([\w.-]+\.sh)"\n', re.M)


def daemon_source():
    text = (MOD / 'run.sh').read_text(encoding='utf-8')
    return SOURCE_RE.sub(lambda m: (MOD / m.group(1)).read_text(encoding='utf-8'), text)


SRC = daemon_source()


def block(start, end):
    return SRC.split(start, 1)[1].split(end, 1)[0]


def fn(name):
    # 单行函数（`name() { ...; }` 写在一行）只取该行，否则取到行首的 `}`
    m = re.search(r'^' + name + r'\(\)[^\n]*\n', SRC, re.M)
    assert m, name
    if m.group(0).rstrip().endswith('}'):
        return m.group(0)
    m = re.search(r'^' + name + r'\(\).*?^}\n', SRC, re.M | re.S)
    assert m, name
    return m.group(0)


LAYER = '# ============ 配置层' + block('# ============ 配置层', '# ============ 芯片温度阈值')
TJ = '# ============ 芯片温度阈值' + block('# ============ 芯片温度阈值', '# ============ 启动')
FUNCS = LAYER + TJ + fn('read_value') + fn('rval') + fn('dec_norm') + fn('tj_conf_check') + fn('cleanup')
UNINSTALL = (ROOT / 'module/v2/uninstall.sh').read_text(encoding='utf-8')


def sha(b):
    return hashlib.sha256(b).hexdigest()


def fixture(d):
    d = Path(d)
    for sub in ('mod/thermal', 'odm', 'dst', 'data', 'tm', 'z/cpu', 'z/gpu', 'z/hw'):
        (d / sub).mkdir(parents=True, exist_ok=True)
    lines = []
    for name, src, out in (('thermal-normal.conf', b'stock-normal', b'layer-normal'),
                           ('thermal-camera.conf', b'stock-camera', b'layer-camera')):
        (d / 'odm' / name).write_bytes(src)
        (d / 'mod/thermal' / name).write_bytes(out)
        lines.append('%s %s %s\n' % (name, sha(src), sha(out)))
    (d / 'mod/thermal/manifest.txt').write_text(''.join(lines))
    # second payload: GPU monitors stripped (normal differs, camera identical to base)
    (d / 'mod/thermal-nogpu').mkdir(parents=True, exist_ok=True)
    glines = []
    for name, src, out in (('thermal-normal.conf', b'stock-normal', b'layer-normal-nogpu'),
                           ('thermal-camera.conf', b'stock-camera', b'layer-camera')):
        (d / 'mod/thermal-nogpu' / name).write_bytes(out)
        glines.append('%s %s %s\n' % (name, sha(src), sha(out)))
    (d / 'mod/thermal-nogpu/manifest.txt').write_text(''.join(glines))
    # third/fourth payloads: charge throttles stripped (normal differs again; camera identical)
    for setname, tag in (('thermal-nochg', 'nochg'), ('thermal-nogpu-nochg', 'nogpu-nochg')):
        (d / 'mod' / setname).mkdir(parents=True, exist_ok=True)
        cl = []
        for name, src, out in (('thermal-normal.conf', b'stock-normal', ('layer-normal-' + tag).encode()),
                               ('thermal-camera.conf', b'stock-camera', b'layer-camera')):
            (d / 'mod' / setname / name).write_bytes(out)
            cl.append('%s %s %s\n' % (name, sha(src), sha(out)))
        (d / 'mod' / setname / 'manifest.txt').write_text(''.join(cl))
    (d / 'tm/dynamic_tj').write_text('95000\n')
    (d / 'z/cpu/temp').write_text('60000\n')
    (d / 'z/gpu/temp').write_text('55000\n')
    (d / 'z/hw/temp').write_text('95000\n')
    (d / 'z/gpu/trip_point_2_temp').write_text('95000\n')
    (d / 'restarts').write_text('')
    return d


def prelude(d):
    return f'''
D="{d}"; SELFDIR="$D/mod"; DATA="$D/data"; TM="$D/tm"
XTC_LAYER_DST="$D/dst"; XTC_LAYER_ODM="$D/odm"; XTC_LAYER_PEER="$D/peer"
log() {{ echo "LOG $*" >> "$D/log"; }}
setprop() {{ echo x >> "$D/restarts"; }}
pidof() {{ wc -l < "$D/restarts" | tr -d ' '; }}
chattr() {{ :; }}; restorecon() {{ :; }}; chown() {{ :; }}; charge_original() {{ :; }}
sleep() {{ :; }}
ENABLE=1; TJ_LAYER=1; TJ_TARGET=105000; TJ_GUARD=107000; TJ_GUARD_HOLD=4
TJ_GUARD_REARM=95000; TJ_GUARD_COOL=60; state=ARMED; TRIP_SRC=""
'''


def tail(d):
    # fake monotonic clock: every tj_step call advances STEP seconds (default 2, the loop sleep)
    return f'''
TJ_ZONES="$D/z/cpu/temp $D/z/gpu/temp"
CLOCK=1000; STEP=2
uptime_v() {{ UPS=$CLOCK; }}
step() {{ CLOCK=$((CLOCK+STEP)); tj_step; }}
'''


CASES = []


def case(name, body, expect, setup=None):
    CASES.append((name, body, expect, setup))


# 1. clean apply: empty dst, matching odm -> active, files copied, one restart, manifest stored
case('空目录应用', 'layer_sync 1; echo "L=$LAYER n=$(ls $D/dst | wc -l) r=$(wc -l < $D/restarts) man=$([ -f $D/data/layer.manifest ] && echo y)"',
     'L=active n=2 r=1 man=y')
# 2. idempotent: second sync with files present -> active, no extra restart
case('重复同步不重启', 'layer_sync 1; layer_sync 1; echo "L=$LAYER r=$(wc -l < $D/restarts)"', 'L=active r=1')
# 3. odm mismatch (ROM update) -> skip, nothing written
case('原厂哈希不符跳过', 'echo changed > $D/odm/thermal-camera.conf; layer_sync 1; echo "L=$LAYER n=$(ls $D/dst | wc -l) r=$(wc -l < $D/restarts)"',
     'L=skip:odm_mismatch n=0 r=0')
# 4. ROM changes after layer active -> revert own files
case('应用后ROM变化撤下', 'layer_sync 1; echo changed > $D/odm/thermal-camera.conf; layer_sync 1; echo "L=$LAYER n=$(ls $D/dst | wc -l) r=$(wc -l < $D/restarts)"',
     'L=skip:odm_mismatch n=0 r=2')
# 5. foreign file present -> skip, foreign untouched
case('他人文件不覆盖', 'echo theirs > $D/dst/thermal-normal.conf; layer_sync 1; echo "L=$LAYER foreign=$(cat $D/dst/thermal-normal.conf) n=$(ls $D/dst | wc -l)"',
     'L=skip:foreign_config foreign=theirs n=1')
# 6. peer module installed -> skip
case('Eclipse存在跳过', 'mkdir -p $D/peer; layer_sync 1; echo "L=$LAYER n=$(ls $D/dst | wc -l)"', 'L=skip:conflict_eclipse n=0')
# 7. peer disabled -> allowed
case('Eclipse已禁用允许', 'mkdir -p $D/peer; touch $D/peer/disable; layer_sync 1; echo "L=$LAYER"', 'L=active')
# 8. disable layer -> revert, dynamic_tj factory, restart
case('关闭撤下并复位阈值', 'layer_sync 1; echo 105000 > $TM/dynamic_tj; layer_sync 0; echo "L=$LAYER n=$(ls $D/dst | wc -l) dtj=$(cat $TM/dynamic_tj) r=$(wc -l < $D/restarts) man=$([ -f $D/data/layer.manifest ] && echo y || echo n)"',
     'L=off n=0 dtj=95000 r=2 man=n')
# 9. revert only removes own files, keeps foreign added later
case('撤下只删自己的文件', 'layer_sync 1; echo theirs > $D/dst/extra.conf; layer_sync 0; echo "left=$(ls $D/dst)"', 'left=extra.conf')
# 10. payload corrupt -> skip
case('载荷损坏跳过', 'echo bad > $D/mod/thermal/thermal-normal.conf; layer_sync 1; echo "L=$LAYER n=$(ls $D/dst | wc -l)"', 'L=skip:payload_corrupt n=0')
# 11. no payload -> skip
case('无载荷跳过', 'rm $D/mod/thermal/manifest.txt; layer_sync 1; echo "L=$LAYER"', 'L=skip:no_payload')
# 12. module dir gone: revert uses stored manifest
case('模块目录消失仍可撤下', 'layer_sync 1; rm -rf $D/mod; layer_sync 0; echo "n=$(ls $D/dst | wc -l)"', 'n=0')
# 13. step holds target when active
case('持有目标阈值', 'layer_sync 1; step; echo "S=$TJ_STATE dtj=$(cat $TM/dynamic_tj)"', 'S=armed dtj=105000')
# 14. step does nothing when layer not active
case('配置层未生效不写阈值', 'echo changed > $D/odm/thermal-camera.conf; layer_sync 1; step; echo "S=$TJ_STATE dtj=$(cat $TM/dynamic_tj)"', 'S=off dtj=95000')
# 15. guard trips after hold seconds, re-arms after cool
case('Tj保险触发与恢复',
     'layer_sync 1; step; echo 108000 > $D/z/cpu/temp; step; step; a="$TJ_STATE/$(cat $TM/dynamic_tj)"; step; b="$TJ_STATE/$(cat $TM/dynamic_tj)"; '
     'echo 90000 > $D/z/cpu/temp; i=0; while [ $i -lt 30 ]; do step; i=$((i+1)); done; c="$TJ_STATE/$(cat $TM/dynamic_tj)"; step; d="$TJ_STATE/$(cat $TM/dynamic_tj)"; echo "$a $b $c $d"',
     'armed/105000 guard/95000 guard/95000 armed/105000')
# 16. guard counter resets on dip
case('保险计数遇回落清零',
     'layer_sync 1; step; echo 108000 > $D/z/gpu/temp; step; echo 100000 > $D/z/gpu/temp; step; echo 108000 > $D/z/gpu/temp; step; echo "S=$TJ_STATE dtj=$(cat $TM/dynamic_tj)"',
     'S=armed dtj=105000')
# 17. battery fuse forces factory threshold
case('电池保险丝回出厂', 'layer_sync 1; step; state=TRIPPED; TRIP_SRC=batt; step; echo "S=$TJ_STATE dtj=$(cat $TM/dynamic_tj)"', 'S=fuse dtj=95000')
# 18. tdie trip keeps threshold
case('die保险丝不动阈值', 'layer_sync 1; step; state=TRIPPED; TRIP_SRC=tdie; step; echo "S=$TJ_STATE dtj=$(cat $TM/dynamic_tj)"', 'S=armed dtj=105000')
# 19. external overwrite corrected next round
case('外部改写被纠正', 'layer_sync 1; step; echo 1095095 > $TM/dynamic_tj; step; echo "dtj=$(cat $TM/dynamic_tj)"', 'dtj=105000')
# 20. conf check: out-of-range values fall back
case('非法阈值回落默认',
     'TJ_TARGET=120000; TJ_GUARD=90000; TJ_GUARD_REARM=200000; TJ_GUARD_HOLD=0; TJ_LAYER=7; tj_conf_check; echo "$TJ_LAYER $TJ_TARGET $TJ_GUARD $TJ_GUARD_REARM $TJ_GUARD_HOLD"',
     '1 105000 107000 95000 4')
case('目标降低时保险随之有效', 'TJ_TARGET=100000; TJ_GUARD=100000; tj_conf_check; echo "$TJ_TARGET $TJ_GUARD"', '100000 102000')

# 22. guard uses elapsed seconds since the first hot sample: 3 s loop -> 3 s still armed, 6 s guard
case('保险按秒计时（慢循环）', 'layer_sync 1; step; STEP=3; echo 108000 > $D/z/cpu/temp; step; step; a=$TJ_STATE; step; echo "$a $TJ_STATE"', 'armed guard')
# 23. cool-down counts seconds: 60 s at 2.5 s/loop needs 25 loops after the first cool sample
case('恢复按秒计时', 'layer_sync 1; step; echo 108000 > $D/z/cpu/temp; step; step; step; echo 90000 > $D/z/cpu/temp; STEP=5; i=0; while [ $i -lt 12 ]; do step; i=$((i+1)); done; a=$TJ_STATE; step; echo "$a $TJ_STATE"', 'guard armed')

# 24. switch base -> nogpu replaces only the differing file and restarts once more
case('切换到去GPU载荷', 'layer_sync 1 base; r0=$(wc -l < $D/restarts); layer_sync 1 nogpu; echo "L=$LAYER/$LAYER_SET normal=$(cat $D/dst/thermal-normal.conf) r=$(( $(wc -l < $D/restarts) - r0 ))"', 'L=active/nogpu normal=layer-normal-nogpu r=1')
# 25. files of the other set are recognised as ours (no foreign skip)
case('另一套载荷文件不算他人', 'layer_sync 1 nogpu; layer_sync 1 base; echo "L=$LAYER/$LAYER_SET normal=$(cat $D/dst/thermal-normal.conf)"', 'L=active/base normal=layer-normal')
# 24b. four sets: switch among them replaces only normal and restarts once each; revert removes all
case('切换到去充电载荷', 'layer_sync 1 nogpu; r0=$(wc -l < $D/restarts); layer_sync 1 nogpu-nochg; a=$LAYER/$LAYER_SET:$(cat $D/dst/thermal-normal.conf); layer_sync 1 nochg; echo "$a $LAYER/$LAYER_SET:$(cat $D/dst/thermal-normal.conf) r=$(( $(wc -l < $D/restarts) - r0 )) n=$(ls $D/dst | wc -l)"', 'active/nogpu-nochg:layer-normal-nogpu-nochg active/nochg:layer-normal-nochg r=2 n=2')
case('撤下去充电载荷', 'layer_sync 1 nogpu-nochg; layer_sync 0; echo "n=$(ls $D/dst | wc -l)"', 'n=0')
case('模块消失后撤下去充电载荷', 'layer_sync 1 nochg; rm -rf $D/mod; layer_sync 0; echo "n=$(ls $D/dst | wc -l)"', 'n=0')
case('去充电载荷清单缺失跳过', 'rm $D/mod/thermal-nochg/manifest.txt; layer_sync 1 nochg; echo "L=$LAYER n=$(ls $D/dst | wc -l)"', 'L=skip:no_payload n=0')
# 26. revert removes nogpu files too
case('撤下去GPU载荷', 'layer_sync 1 nogpu; layer_sync 0; echo "n=$(ls $D/dst | wc -l)"', 'n=0')
# 27. stored union manifest lets uninstall-path revert nogpu files with module gone
case('模块消失后撤下去GPU载荷', 'layer_sync 1 nogpu; rm -rf $D/mod; layer_sync 0; echo "n=$(ls $D/dst | wc -l)"', 'n=0')
# 28. idempotent nogpu: no restart on re-sync
case('去GPU载荷重复同步不重启', 'layer_sync 1 nogpu; layer_sync 1 nogpu; echo "r=$(wc -l < $D/restarts)"', 'r=1')

# 29-32. trip readback / repair (firmware may reject one trip write with -13)
TR = 'TRIPS="$D/z/t0 $D/z/t1"; echo 105000 > $D/z/t0; echo 95000 > $D/z/t1; '
case('被拒的降频点6秒后直写校正', 'layer_sync 1; ' + TR + 'step; step; step; step; a=$(cat $D/z/t1); step; echo "$a $(cat $D/z/t1) fixes=$TRIP_FIXES bad=$TRIP_BAD"',
     '95000 105000 fixes=1 bad=0')
case('传播延迟内自愈不直写', 'layer_sync 1; ' + TR + 'step; step; echo 105000 > $D/z/t1; step; step; step; step; echo "fixes=$TRIP_FIXES bad=$TRIP_BAD t0=${TRIP_BAD_T0:-none}"',
     'fixes=0 bad=0 t0=none')
case('保险期间按95000校正', 'layer_sync 1; TRIPS="$D/z/t0 $D/z/t1"; echo 105000 > $D/z/t0; echo 105000 > $D/z/t1; step; echo 108000 > $D/z/cpu/temp; step; step; step; '
     'echo 95000 > $D/z/t0; i=0; while [ $i -lt 5 ]; do step; i=$((i+1)); done; echo "$TJ_STATE $(cat $D/z/t0) $(cat $D/z/t1) fixes=$TRIP_FIXES"',
     'guard 95000 95000 fixes=1')
case('配置层未生效不校正', 'echo changed > $D/odm/thermal-camera.conf; layer_sync 1; ' + TR + 'i=0; while [ $i -lt 6 ]; do step; i=$((i+1)); done; echo "$(cat $D/z/t1) fixes=$TRIP_FIXES"',
     '95000 fixes=0')


# 33-38. chip sensors unreadable: never treated as cool; no reading -> factory threshold, guard kept
HOT = 'layer_sync 1; step; echo 108000 > $D/z/cpu/temp; step; step; step; '
LOSE = 'rm $D/z/cpu/temp $D/z/gpu/temp; '
LOOP40 = 'i=0; while [ $i -lt 40 ]; do step; i=$((i+1)); done; '
case('保护中全部失读不解除', HOT + 'a="$TJ_STATE/$(cat $TM/dynamic_tj)"; ' + LOSE + LOOP40 + 'echo "$a $TJ_STATE/$(cat $TM/dynamic_tj) max=${TJ_NOW:-none}"',
     'guard/95000 guard/95000 max=none')
case('保护中失读后读数仍高保持', HOT + LOSE + LOOP40 + 'echo 108000 > $D/z/cpu/temp; echo 55000 > $D/z/gpu/temp; step; step; step; echo "$TJ_STATE/$(cat $TM/dynamic_tj)"',
     'guard/95000')
case('保护中失读恢复后按秒计凉', HOT + LOSE + LOOP40 + 'echo 90000 > $D/z/cpu/temp; echo 55000 > $D/z/gpu/temp; i=0; while [ $i -lt 30 ]; do step; i=$((i+1)); done; a=$TJ_STATE; step; echo "$a $TJ_STATE/$(cat $TM/dynamic_tj)"',
     'guard armed/105000')
case('正常时全部失读回出厂阈值', 'layer_sync 1; step; ' + LOSE + 'step; a="$TJ_STATE/$(cat $TM/dynamic_tj)"; echo 60000 > $D/z/cpu/temp; echo 55000 > $D/z/gpu/temp; step; echo "$a $TJ_STATE/$(cat $TM/dynamic_tj)"',
     'fault/95000 armed/105000')
case('非数字读数视为失读', 'layer_sync 1; step; echo bad > $D/z/cpu/temp; echo "" > $D/z/gpu/temp; step; echo "$TJ_STATE/$(cat $TM/dynamic_tj)"', 'fault/95000')
case('部分失读仍按有效读数触发', 'layer_sync 1; step; rm $D/z/gpu/temp; echo 108000 > $D/z/cpu/temp; step; step; step; echo "$TJ_STATE/$(cat $TM/dynamic_tj)"', 'guard/95000')
case('失读叠加电池保险丝', 'layer_sync 1; step; ' + LOSE + 'state=TRIPPED; TRIP_SRC=batt; step; echo "$TJ_STATE/$(cat $TM/dynamic_tj)"', 'fuse/95000')


# 40-45. F5: revert failure must not report off while the relaxed threshold stays
RMFAIL = 'rm() { case "$*" in *"$D/dst/"*) return 1;; *) command rm "$@";; esac; }; '
case('撤下失败不报关闭并回出厂阈值', 'layer_sync 1; step; ' + RMFAIL + 'layer_sync 0; step; echo "L=$LAYER S=$TJ_STATE dtj=$(cat $TM/dynamic_tj) n=$(ls $D/dst | wc -l) man=$([ -f $D/data/layer.manifest ] && echo y)"',
     'L=error:revert S=off dtj=95000 n=2 man=y')
case('撤下失败后恢复可重试成功', 'layer_sync 1; step; ' + RMFAIL + 'layer_sync 0; a=$LAYER; unset -f rm; layer_sync 0; echo "$a L=$LAYER n=$(ls $D/dst | wc -l) man=$([ -f $D/data/layer.manifest ] && echo y || echo n)"',
     'error:revert L=off n=0 man=n')
case('部分删除失败同样报错', 'layer_sync 1; step; rm() { case "$*" in *"$D/dst/thermal-normal.conf"*) return 1;; *) command rm "$@";; esac; }; layer_sync 0; echo "L=$LAYER dtj=$(cat $TM/dynamic_tj) n=$(ls $D/dst | wc -l)"',
     'L=error:revert dtj=95000 n=1')
case('期望载荷清单缺失先撤下', 'layer_sync 1 nogpu; step; rm $D/mod/thermal-nogpu/manifest.txt; layer_sync 1 nogpu; echo "L=$LAYER dtj=$(cat $TM/dynamic_tj) n=$(ls $D/dst | wc -l)"',
     'L=skip:no_payload dtj=95000 n=0')
case('只丢备份清单仍可撤下', 'layer_sync 1; rm $D/data/layer.manifest; layer_sync 0; echo "L=$LAYER n=$(ls $D/dst | wc -l)"', 'L=off n=0')
case('退出清理在撤下失败时也回出厂阈值', 'layer_sync 1; step; ' + RMFAIL + 'layer_sync 0; echo 105000 > $TM/dynamic_tj; case "$LAYER" in active|error:*) dyntj_write $TJ_FACTORY;; esac; echo "dtj=$(cat $TM/dynamic_tj)"',
     'dtj=95000')

# 46-50. F6: payload output hashes change while old files are applied
def newpay(files):
    # 改写模块载荷中指定文件的输出字节与两套清单的输出哈希（原厂哈希不变）
    out = ''
    for f in files:
        out += (f'printf "v2-{f}" > $D/mod/thermal/{f}; printf "v2-{f}-nogpu" > $D/mod/thermal-nogpu/{f}; ')
    out += ('for set in thermal thermal-nogpu; do : > $D/m.tmp; while read -r n s o; do '
            'echo "$n $s $(sha256sum $D/mod/$set/$n | cut -d" " -f1)" >> $D/m.tmp; done < $D/mod/$set/manifest.txt; '
            'mv $D/m.tmp $D/mod/$set/manifest.txt; done; ')
    return out
case('部分载荷哈希变化后重新接管', 'layer_sync 1; ' + newpay(['thermal-normal.conf']) + 'layer_sync 1; echo "L=$LAYER normal=$(cat $D/dst/thermal-normal.conf) n=$(ls $D/dst | wc -l)"',
     'L=active normal=v2-thermal-normal.conf n=2')
case('全部载荷哈希变化后重新接管', 'layer_sync 1; ' + newpay(['thermal-normal.conf', 'thermal-camera.conf']) + 'layer_sync 1; echo "L=$LAYER camera=$(cat $D/dst/thermal-camera.conf)"',
     'L=active camera=v2-thermal-camera.conf')
case('载荷变化后关闭撤下旧文件', 'layer_sync 1; echo 105000 > $TM/dynamic_tj; ' + newpay(['thermal-normal.conf', 'thermal-camera.conf']) + 'layer_sync 0; echo "L=$LAYER n=$(ls $D/dst | wc -l) dtj=$(cat $TM/dynamic_tj)"',
     'L=off n=0 dtj=95000')
case('新守护接管旧载荷文件', 'layer_sync 1; ' + newpay(['thermal-normal.conf']) + 'LAYER=off; LAYER_SET=""; layer_sync 1; echo "L=$LAYER normal=$(cat $D/dst/thermal-normal.conf)"',
     'L=active normal=v2-thermal-normal.conf')
case('接管后备份清单不再保留旧哈希', 'layer_sync 1; old=$(sha256sum $D/dst/thermal-normal.conf | cut -d" " -f1); ' + newpay(['thermal-normal.conf']) + 'layer_sync 1; echo "old_in_man=$(grep -c $old $D/data/layer.manifest)"',
     'old_in_man=0')
case('载荷变化后他人文件仍保护', 'layer_sync 1; ' + newpay(['thermal-normal.conf']) + 'echo theirs > $D/dst/extra.conf; layer_sync 1; echo "L=$LAYER extra=$(cat $D/dst/extra.conf)"',
     'L=skip:foreign_config extra=theirs')

# 52-56. R3: ownership record must be persisted before any payload is applied
RECFAIL = 'mkdir -p $D/data/layer.manifest.tmp; '
RECOK = 'rmdir $D/data/layer.manifest.tmp; '
case('清单写不进不接管', RECFAIL + 'layer_sync 1; step; echo "L=$LAYER n=$(ls $D/dst | wc -l) dtj=$(cat $TM/dynamic_tj) S=$TJ_STATE"',
     'L=skip:record_failed n=0 dtj=95000 S=off')
case('清单恢复后接管', RECFAIL + 'layer_sync 1; ' + RECOK + 'layer_sync 1; step; echo "L=$LAYER n=$(ls $D/dst | wc -l) dtj=$(cat $TM/dynamic_tj) man=$([ -f $D/data/layer.manifest ] && echo y)"',
     'L=active n=2 dtj=105000 man=y')
case('接管后更新清单失败撤下', 'layer_sync 1; step; ' + RECFAIL + 'layer_sync 1 nogpu; echo "L=$LAYER n=$(ls $D/dst | wc -l) dtj=$(cat $TM/dynamic_tj)"',
     'L=skip:record_failed n=0 dtj=95000')
case('丢失全部清单时关闭仍回出厂阈值', 'layer_sync 1; step; rm $D/data/layer.manifest; rm -rf $D/mod; layer_sync 0; echo "L=$LAYER dtj=$(cat $TM/dynamic_tj)"',
     'L=off dtj=95000')
case('未接管时关闭不动阈值', 'echo 1095095 > $TM/dynamic_tj; layer_sync 0; echo "L=$LAYER dtj=$(cat $TM/dynamic_tj)"', 'L=off dtj=1095095')

# 57-66. N6-N9: record target sanity, atomic payload copy, post-revert restore confirmation
case('清单路径是目录不接管', 'mkdir -p $D/data/layer.manifest; layer_sync 1; step; echo "L=$LAYER n=$(ls $D/dst | wc -l) dtj=$(cat $TM/dynamic_tj) nested=$(ls $D/data/layer.manifest | wc -l)"',
     'L=skip:record_failed n=0 dtj=95000 nested=0')
BIG = ('dd if=/dev/zero bs=1024 count=32 2>/dev/null | tr "\\0" a > $D/mod/thermal/thermal-normal.conf; '
       's=$(sha256sum $D/mod/thermal/thermal-normal.conf | cut -d" " -f1); '
       'sed "s/^\\(thermal-normal.conf [0-9a-f]*\\) [0-9a-f]*/\\1 $s/" $D/mod/thermal/manifest.txt > $D/m.tmp && mv $D/m.tmp $D/mod/thermal/manifest.txt; ')
CPLIM = 'LIM=4; cp() { ( ulimit -f $LIM; command cp "$@" ) 2>/dev/null; }; '
case('复制中途失败不留半文件', BIG + CPLIM + 'layer_sync 1; echo "L=$LAYER final=$([ -e $D/dst/thermal-normal.conf ] && echo y || echo n) n=$(ls -A $D/dst | wc -l)"',
     'L=skip:copy_failed final=n n=0')
case('复制失败恢复后正常接管', BIG + CPLIM + 'layer_sync 1; LIM=unlimited; layer_sync 1; echo "L=$LAYER bytes=$(wc -c < $D/dst/thermal-normal.conf | tr -d " ") n=$(ls -A $D/dst | wc -l)"',
     'L=active bytes=32768 n=2')
case('残留临时文件被清理', 'touch $D/dst/.xtc.thermal-normal.conf.tmp; layer_sync 1; echo "L=$LAYER n=$(ls -A $D/dst | wc -l)"', 'L=active n=2')
case('他人同名临时外文件仍保护', 'echo theirs > $D/dst/.hidden-theirs; layer_sync 1; layer_sync 0; echo "left=$(ls -A $D/dst)"', 'left=.hidden-theirs')
SPFAIL = 'setprop() { :; }; '
SPOK = 'setprop() { echo x >> "$D/restarts"; }; '
case('撤下后服务重启失败不报关闭', 'layer_sync 1 nogpu; ' + SPFAIL + 'layer_sync 0; echo "L=$LAYER n=$(ls $D/dst | wc -l) dtj=$(cat $TM/dynamic_tj)"',
     'L=error:restore n=0 dtj=95000')
case('服务恢复后补重启', 'layer_sync 1 nogpu; r0=$(wc -l < $D/restarts); ' + SPFAIL + 'layer_sync 0; ' + SPOK + 'layer_sync 0; echo "L=$LAYER extra=$(( $(wc -l < $D/restarts) - r0 ))"',
     'L=off extra=1')
DTJBAD = 'mv $TM/dynamic_tj $TM/dt.real; mkdir $TM/dynamic_tj; '
DTJOK = 'rmdir $TM/dynamic_tj; mv $TM/dt.real $TM/dynamic_tj; '
case('撤下时阈值写不进不报关闭', 'layer_sync 1; step; ' + DTJBAD + 'layer_sync 0; echo "L=$LAYER n=$(ls $D/dst | wc -l)"',
     'L=error:restore n=0')
case('阈值恢复可写后补写95000', 'layer_sync 1; step; ' + DTJBAD + 'layer_sync 0; ' + DTJOK + 'layer_sync 0; step; echo "L=$LAYER tj=$TJ_STATE dtj=$(cat $TM/dynamic_tj)"',
     'L=off tj=off dtj=95000')
case('跳过路径同样确认恢复', 'layer_sync 1; step; ' + DTJBAD + 'mkdir -p $D/peer; layer_sync 1; a=$LAYER; ' + DTJOK + 'layer_sync 1; echo "$a $LAYER dtj=$(cat $TM/dynamic_tj)"',
     'error:restore skip:conflict_eclipse dtj=95000')
case('重新接管清除待恢复', 'layer_sync 1; step; ' + DTJBAD + 'layer_sync 0; ' + DTJOK + 'layer_sync 1; step; echo "L=$LAYER pend=$LAYER_RS_DTJ$LAYER_RS_TD dtj=$(cat $TM/dynamic_tj)"',
     'L=active pend=00 dtj=105000')

# 67-73. M1/M2/M4: restart backoff, restart after partial revert, temp-file cleanup on every drop path
SPCNT = 'setprop() { echo s >> $D/sp; }; sleep() { echo z >> $D/sl; }; : > $D/sp; : > $D/sl; '
case('恢复确认持续失败按退避重启', 'layer_sync 1 nogpu; LAYER_WANT=1:nogpu; ' + SPCNT +
     'i=0; while [ $i -lt 150 ]; do layer_tick 0 base; i=$((i+1)); done; echo "L=$LAYER setprop=$(wc -l < $D/sp) sleeps=$(wc -l < $D/sl)"',
     'L=error:restore setprop=4 sleeps=80')
case('退避期间阈值仍每次重试', 'layer_sync 1; step; ' + DTJBAD + SPFAIL + 'layer_sync 0; layer_sync 0; ' + DTJOK +
     'layer_sync 0; echo "L=$LAYER dtj=$(cat $TM/dynamic_tj) pend=$LAYER_RS_DTJ$LAYER_RS_TD"',
     'L=error:restore dtj=95000 pend=01')
case('退避后服务恢复仍能确认', 'layer_sync 1 nogpu; ' + SPFAIL + 'layer_sync 0; layer_sync 0; layer_sync 0; a=$LAYER; ' + SPOK +
     'layer_sync 0; echo "a=$a L=$LAYER n=$LAYER_RS_N"',
     'a=error:restore L=off n=0')
CAMFAIL = 'rm() { case "$*" in *"$D/dst/thermal-camera.conf"*) return 1;; *) command rm "$@";; esac; }; '
case('部分撤下立即重启已删文件', 'layer_sync 1; r0=$(wc -l < $D/restarts); ' + CAMFAIL +
     'layer_sync 0; a="$LAYER +$(( $(wc -l < $D/restarts)-r0 ))"; layer_sync 0; b="$LAYER +$(( $(wc -l < $D/restarts)-r0 ))"; '
     'unset -f rm; layer_sync 0; echo "$a | $b | $LAYER +$(( $(wc -l < $D/restarts)-r0 ))"',
     'error:revert +1 | error:revert +1 | off +2')
case('部分撤下重启未确认后续补做', 'layer_sync 1; ' + CAMFAIL + SPFAIL + 'layer_sync 0; a="$LAYER td=$LAYER_RS_TD"; r0=$(wc -l < $D/restarts); ' + SPOK +
     'layer_sync 0; echo "$a | $LAYER td=$LAYER_RS_TD +$(( $(wc -l < $D/restarts)-r0 ))"',
     'error:revert td=1 | error:revert td=0 +1')
case('关闭时清理残留临时文件', 'layer_sync 1; touch $D/dst/.xtc.thermal-normal.conf.tmp; layer_sync 0; echo "L=$LAYER left=$(ls -A $D/dst | tr \"\\n\" \" \")end"',
     'L=off left=end')
case('无载荷跳过时清理残留临时文件', 'layer_sync 1; touch $D/dst/.xtc.thermal-camera.conf.tmp; rm $D/mod/thermal/manifest.txt; layer_sync 1; echo "L=$LAYER left=$(ls -A $D/dst | tr \"\\n\" \" \")end"',
     'L=skip:no_payload left=end')


# 74-80. 第五轮 L1/L2/L3：接管后重载未确认要重试；待恢复落盘跨守护重启；新放文件被删不算新删除
NEWD = ('LAYER=off; LAYER_SET=""; LAYER_RS_DTJ=0; LAYER_RS_TD=0; LAYER_RS_N=0; LAYER_RS_WAIT=0; LAYER_WANT=""; LAYER_AGE=0; '
        'LAYER_FRESH=""; TJ_STATE=off; layer_pend_load; ')   # 模拟新守护进程：内存状态全部丢失，只剩数据目录
PF = '$([ -e $D/data/layer.pending ] && cat $D/data/layer.pending || echo none)'
case('服务重启未确认跨守护重启仍补做', 'layer_sync 1 nogpu; LAYER_WANT=1:nogpu; ' + SPFAIL + 'layer_tick 0 base; a="$LAYER pf=' + PF + '"; '
     + NEWD + SPOK + 'r0=$(wc -l < $D/restarts); layer_tick 0 base; echo "$a | $LAYER +$(( $(wc -l < $D/restarts)-r0 )) pf=' + PF + '"',
     'error:restore pf=dtj=0 td=1 | off +1 pf=none')
case('阈值未回写跨守护重启仍补写', 'layer_sync 1; step; LAYER_WANT=1:base; ' + DTJBAD + 'layer_tick 0 base; a="$LAYER pf=' + PF + '"; ' + DTJOK
     + NEWD + 'layer_tick 0 base; step; echo "$a | L=$LAYER tj=$TJ_STATE dtj=$(cat $TM/dynamic_tj) pf=' + PF + '"',
     'error:restore pf=dtj=1 td=0 | L=off tj=off dtj=95000 pf=none')
case('待恢复记录在重新接管后清除', 'layer_sync 1 nogpu; LAYER_WANT=1:nogpu; ' + SPFAIL + 'layer_tick 0 base; ' + NEWD + SPOK
     + 'layer_tick 1 nogpu; step; echo "L=$LAYER dtj=$(cat $TM/dynamic_tj) pf=' + PF + '"',
     'L=active dtj=105000 pf=none')
case('接管后服务重启未确认按30秒重试', SPFAIL + 'layer_tick 1 nogpu; a="$LAYER/$LAYER_SET td=$LAYER_RS_TD pf=' + PF + '"; ' + SPOK
     + 'r0=$(wc -l < $D/restarts); i=0; while [ $i -lt 20 ]; do layer_tick 1 nogpu; i=$((i+1)); done; '
     'echo "$a | $LAYER td=$LAYER_RS_TD +$(( $(wc -l < $D/restarts)-r0 )) pf=' + PF + '"',
     'active/nogpu td=1 pf=dtj=0 td=1 | active td=0 +1 pf=none')
case('接管后服务持续不重载按退避', SPCNT + 'i=0; while [ $i -lt 151 ]; do layer_tick 1 nogpu; i=$((i+1)); done; echo "L=$LAYER td=$LAYER_RS_TD setprop=$(wc -l < $D/sp) sleeps=$(wc -l < $D/sl)"',
     'L=active td=1 setprop=4 sleeps=80')
# L3：一个旧的自有文件既删不掉也覆盖不了，另一个文件能新放进去：不能每 30 秒"放→删→重启服务"
STUCK = ('layer_sync 1; rm $D/dst/thermal-camera.conf; ' + newpay(['thermal-normal.conf']) +
         'rm() { case "$*" in *"$D/dst/thermal-normal.conf"*) return 1;; *) command rm "$@";; esac; }; '
         'mv() { case "$*" in *"$D/dst/thermal-normal.conf"*) return 1;; *) command mv "$@";; esac; }; ')
case('撤不掉的旧文件不引发反复重启', STUCK + 'LAYER_WANT=""; ' + SPCNT + 'i=0; while [ $i -lt 150 ]; do layer_tick 1 base; i=$((i+1)); done; '
     'echo "L=$LAYER setprop=$(wc -l < $D/sp) camera=$([ -e $D/dst/thermal-camera.conf ] && echo y || echo n)"',
     'L=error:revert setprop=0 camera=n')
case('待重启期间新删文件不清零退避', 'layer_sync 1 nogpu; LAYER_WANT=1:nogpu; ' + SPCNT + 'layer_tick 0 base; layer_tick 0 base; '
     'a="n=$LAYER_RS_N w=$LAYER_RS_WAIT"; LAYER_FRESH=""; layer_rs_td_new; echo "$a | n=$LAYER_RS_N w=$LAYER_RS_WAIT td=$LAYER_RS_TD"',
     'n=1 w=0 | n=1 w=0 td=1')

# 第六轮 R6-3：撤下或接管途中收到 TERM（dash 在当前命令后执行 trap）：真实 cleanup 落盘待重启，新守护补重启。
# on_term 模拟 run.sh 的 trap：先跑真实 cleanup 记下 pending，再以新守护身份同步一次；KILL 在指定时刻给自己发 TERM。
def on_term(want):
    return ('on_term() { unset -f rm mv; cleanup; a="pf=' + PF + '"; ' + NEWD + SPOK + 'r0=$(wc -l < $D/restarts); layer_tick ' + want + '; '
            'echo "$a | $LAYER td=$LAYER_RS_TD +$(( $(wc -l < $D/restarts)-r0 )) pf=' + PF + '"; exit 0; }; trap on_term TERM; ')
KILL = 'kill -TERM $$; '
case('撤下时服务重启中被结束新守护补重启', 'layer_sync 1 nogpu; LAYER_WANT=1:nogpu; ' + on_term('0 base') + 'setprop() { ' + KILL + '}; layer_tick 0 base; echo notreached',
     'pf=dtj=0 td=1 | off td=0 +1 pf=none')
case('接管时服务重启中被结束新守护补重启', on_term('1 nogpu') + 'setprop() { ' + KILL + '}; layer_tick 1 nogpu; echo notreached',
     'pf=dtj=0 td=1 | active td=0 +1 pf=none')
# 文件刚删完或刚放好、还没记待重启时被结束：须在改动前已落盘
case('撤下删完文件即被结束新守护补重启', 'layer_sync 1 nogpu; LAYER_WANT=1:nogpu; ' + on_term('0 base')
     + 'rm() { command rm "$@"; [ -n "$(ls $D/dst)" ] || ' + KILL + '}; layer_tick 0 base; echo notreached',
     'pf=dtj=0 td=1 | off td=0 +1 pf=none')
case('接管放好文件即被结束新守护补重启', on_term('1 nogpu')
     + 'mv() { command mv "$@"; case "$*" in *"$D/dst/thermal-camera.conf") ' + KILL + ';; esac; }; layer_tick 1 nogpu; echo notreached',
     'pf=dtj=0 td=1 | active td=0 +1 pf=none')
case('切换载荷覆盖文件即被结束新守护补重启', 'layer_sync 1 base; LAYER_WANT=1:base; ' + on_term('1 nogpu')
     + 'mv() { command mv "$@"; case "$*" in *"$D/dst/thermal-normal.conf") ' + KILL + ';; esac; }; layer_tick 1 nogpu; echo notreached',
     'pf=dtj=0 td=1 | active td=0 +1 pf=none')
# 对照：只放了新文件又撤回（服务没加载过）不留待重启、不重启服务（L3 语义）
case('只撤本轮新放文件不记待重启', BIG + CPLIM + 'layer_tick 1 base; echo "L=$LAYER td=$LAYER_RS_TD r=$(wc -l < $D/restarts) pf=' + PF + '"',
     'L=skip:copy_failed td=0 r=0 pf=none')
case('对照：正常退出清理不留待恢复', 'layer_tick 1 base; cleanup; echo "L=$LAYER dtj=$(cat $TM/dynamic_tj) pf=' + PF + '"',
     'L=active dtj=95000 pf=none')


def uninstall_case(d):
    # real uninstall.sh with literal path substitution; sysfs nodes point into the fixture
    u = UNINSTALL
    for a, b in (('/data/adb/xiaomi_charge_thermal', f'{d}/data'),
                 ('/data/vendor/thermal/config', f'{d}/dst'),
                 ('/sys/class/thermal/thermal_message/dynamic_tj', f'{d}/tm/dynamic_tj'),
                 ('/sys/class/thermal/thermal_message/cpu_nolimit_temp', f'{d}/tm/nl'),
                 ('/sys/class/xm_power/charger/charger_thermal/wired_thermal_remove', f'{d}/tm/wtr'),
                 ('/sys/class/thermal/cooling_device*', f'{d}/nocdev*'),
                 ('/dev/*/*/business-votable/curr_max', f'{d}/novote')):
        assert a in u, a
        u = u.replace(a, b)
    return 'setprop() { echo x >> "' + str(d) + '/restarts"; }\nchattr() { :; }\n' + u


def run_case(name, body, expect):
    with tempfile.TemporaryDirectory(prefix='xtc_tj_') as d:
        fixture(d)
        script = prelude(d) + FUNCS + tail(d) + body + '\n'
        r = subprocess.run([os.environ.get('TEST_SHELL', 'sh')], input=script, text=True, capture_output=True)
        actual = r.stdout.strip().splitlines()[-1] if r.stdout.strip() else ''
        ok = actual == expect and r.returncode == 0
        print(f"{name}: {'PASS' if ok else 'FAIL'}\n  expected: {expect}\n  actual:   {actual}")
        if r.stderr.strip():
            print('  stderr:', r.stderr.strip()[:400])
        return ok


def run_uninstall():
    with tempfile.TemporaryDirectory(prefix='xtc_tj_') as d:
        fixture(d)
        setup = prelude(d) + FUNCS + tail(d) + 'layer_sync 1; echo 105000 > $TM/dynamic_tj; echo theirs > $D/dst/extra.conf; touch $D/dst/.xtc.thermal-normal.conf.tmp\n'
        shell = os.environ.get('TEST_SHELL', 'sh')
        subprocess.run([shell], input=setup, text=True, capture_output=True)
        r = subprocess.run([shell], input=uninstall_case(d), text=True, capture_output=True)
        left = sorted(os.listdir(Path(d) / 'dst'))
        dtj = (Path(d) / 'tm/dynamic_tj').read_text().strip()
        man = (Path(d) / 'data/layer.manifest').exists()
        actual = f'left={left} dtj={dtj} man={man}'
        expect = "left=['extra.conf'] dtj=95000 man=False"
        ok = actual == expect
        print(f"卸载撤下配置层: {'PASS' if ok else 'FAIL'}\n  expected: {expect}\n  actual:   {actual}")
        if r.stderr.strip():
            print('  stderr:', r.stderr.strip()[:400])
        return ok


def run_uninstall_pending():
    # 守护记下待恢复（文件已撤、服务重启没确认）后被卸载：卸载脚本补回写 95000 并重启服务
    with tempfile.TemporaryDirectory(prefix='xtc_tj_') as d:
        fixture(d)
        shell = os.environ.get('TEST_SHELL', 'sh')
        setup = (prelude(d) + FUNCS + tail(d) + 'layer_sync 1 nogpu; LAYER_WANT=1:nogpu; setprop() { :; }; layer_tick 0 base; '
                 'echo 105000 > $TM/dynamic_tj\n')
        subprocess.run([shell], input=setup, text=True, capture_output=True)
        before = (Path(d) / 'data/layer.pending').exists()
        r0 = len((Path(d) / 'restarts').read_text().splitlines())
        r = subprocess.run([shell], input=uninstall_case(d), text=True, capture_output=True)
        r1 = len((Path(d) / 'restarts').read_text().splitlines())
        actual = (f"pending_before={before} dtj={(Path(d) / 'tm/dynamic_tj').read_text().strip()} "
                  f"restarts=+{r1 - r0} pending_after={(Path(d) / 'data/layer.pending').exists()}")
        expect = 'pending_before=True dtj=95000 restarts=+1 pending_after=False'
        ok = actual == expect
        print(f"卸载补做待恢复: {'PASS' if ok else 'FAIL'}\n  expected: {expect}\n  actual:   {actual}")
        if r.stderr.strip():
            print('  stderr:', r.stderr.strip()[:400])
        return ok


if __name__ == '__main__':
    results = [run_case(n, b, e) for n, b, e, _ in CASES]
    results.append(run_uninstall())
    results.append(run_uninstall_pending())
    fails = results.count(False)
    print(f'SUMMARY: {len(results) - fails} PASS, {fails} FAIL')
    raise SystemExit(1 if fails else 0)
