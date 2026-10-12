from pathlib import Path
import shutil,re,json
D=Path(__file__).parent;A=Path('/data/local/tmp/eta/daemon-overhead-20261012-1153');R=Path('/workspace/repos/xiaomi17-thermal-research');src=(R/'module/v2/run.sh').read_text()
# Stage real immutable inputs under an isolated directory. No system command is run here.
F=D/'layer-fixture';F.mkdir(exist_ok=True)
M=Path('/workspace/mounts/data/adb/modules/xiaomi17_charge_thermal')
for n in ['thermal','thermal-nogpu','thermal-nochg','thermal-nogpu-nochg']:shutil.copytree(M/n,F/'mod'/n,dirs_exist_ok=True)
for n in ['data','odm','dst','tm']:(F/n).mkdir(exist_ok=True)
manifest=(F/'mod/thermal-nogpu-nochg/manifest.txt').read_text();names=[x.split()[0] for x in manifest.splitlines() if x.strip()]
for n in names:
 shutil.copyfile(Path('/workspace/mounts/odm/etc')/n,F/'odm'/n)
 shutil.copyfile(Path('/workspace/mounts/data/vendor/thermal/config')/n,F/'dst'/n)
shutil.copyfile(Path('/workspace/mounts/data/adb/xiaomi_charge_thermal/layer.manifest'),F/'data/layer.manifest')
(F/'tm/dynamic_tj').write_text('105000\n')
layer='# ============ 配置层'+src.split('# ============ 配置层',1)[1].split('# ============ 芯片温度阈值',1)[0]
# Prevent any unexpected path from touching native control services even in the sandbox.
header='''#!/system/bin/sh
D=$1
case "$D" in /data/local/tmp/eta/daemon-overhead-*/layer-fixture) ;; *) exit 2;; esac
SELFDIR="$D/mod"; DATA="$D/data"; TM="$D/tm"
XTC_LAYER_DST="$D/dst"; XTC_LAYER_ODM="$D/odm"; XTC_LAYER_PEER="$D/no-peer"
log() { echo "$*" >> "$D/log"; }
setprop() { echo UNEXPECTED_setprop >&2; return 1; }
chattr() { :; }; restorecon() { :; }; chown() { :; }
'''
measure='''
thermald_restart() { echo UNEXPECTED_RESTART >&2; return 1; }
layer_drop() { echo UNEXPECTED_DROP >&2; return 1; }
LAYER=active; LAYER_SET=nogpu-nochg; LAYER_WANT=1:nogpu-nochg; LAYER_AGE=298
read_ticks() {
 IFS= read -r _bs < /proc/$$/stat; _bs=${_bs##*) }; set -- $_bs; shift 11
 S=$(($1+$2)); C=$(($3+$4)); IFS=' ' read -r U _rest < /proc/uptime
}
read_ticks; SS=$S; SC=$C; SU=$U
layer_tick 1 nogpu-nochg
read_ticks
printf 'layer,%s,%s,%s,%s,%s,%s\\n' "$SU" "$U" "$((S-SS))" "$((C-SC))" "$LAYER" "$LAYER_SET"
[ "$LAYER" = active ] && [ "$LAYER_SET" = nogpu-nochg ]
'''
(D/'layer-bench.sh').write_text(header+layer+measure)
# Replay the same read-only bodies against live nodes, not the main daemon.
L=D/'live';(L/'fixture').mkdir(parents=True,exist_ok=True)
for v in ['baseline','combined']:shutil.copyfile(D/(v+'.funcs.sh'),L/(v+'.funcs.sh'))
env=(D/'fixture/env.sh').read_text().replace(str(A/'fixture')+'/thermal_zone','/sys/class/thermal/thermal_zone').replace(str(A/'fixture/batt'),'/sys/class/power_supply/battery/temp').replace(str(A/'fixture/tdie'),'/sys/class/xm_power/cp_master/tdie')
(L/'fixture/env.sh').write_text(env)
print('layer files',len(names),'live read-only setup ready')
