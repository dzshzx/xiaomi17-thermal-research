#!/system/bin/sh
# 电池保险丝换载荷真机测试（用户 2026-10-07 20:2x 同意，未充电）。
# A: FUSE_TEMP 临时降到 440 -> 电池触发；B: 恢复 FUSE_TEMP 并临时把 REARM_TEMP 提到 480、REARM_HOLD 20 -> 重新武装；
# C: 原样恢复用户配置文件。任何退出路径都恢复配置。
D=/data/adb/xiaomi_charge_thermal
M=/data/adb/modules/xiaomi17_charge_thermal
O=/data/local/tmp/thermal_work/fuse-swap-20261007
mkdir -p $O
BK=$O/config.before
cp -p $D/config.conf $BK
restore() { cp -p $BK $D/config.conf; touch $D/config.conf; echo "$(date +%T) RESTORE sha=$(sha256sum $D/config.conf | cut -c1-16)" >> $O/test.log; }
trap 'restore; exit 1' INT TERM
snap() {
  s=$(grep -E '^(mode|trip_src|layer|layer_set|tj_state|dyntj|hwtrip|gpu_trip|trip_bad|batt|rt_active|gpu_active|gpu_cdev)=' $D/state.txt | tr '\n' ' ')
  echo "$(date +%T) $1 $s gpu_seg=$(grep -c MONITOR-GPU /data/vendor/thermal/decrypt.txt) mi=$(pidof mi_thermald) files=$(ls /data/vendor/thermal/config | wc -l)" >> $O/test.log
}
: > $O/test.log
echo "config before sha=$(sha256sum $BK | cut -c1-16)" >> $O/test.log
snap base
sh $M/ctl.sh set FUSE_TEMP 440 >/dev/null; echo "$(date +%T) SET FUSE_TEMP=440" >> $O/test.log
i=0; while [ $i -lt 40 ]; do sleep 1; snap A; i=$((i+1)); done
sh $M/ctl.sh set FUSE_TEMP 485 >/dev/null; sleep 2
sh $M/ctl.sh set REARM_TEMP 480 >/dev/null; sleep 2
sh $M/ctl.sh set REARM_HOLD 20 >/dev/null; echo "$(date +%T) SET FUSE_TEMP=485 REARM_TEMP=480 REARM_HOLD=20" >> $O/test.log
i=0; while [ $i -lt 60 ]; do sleep 1; snap B; i=$((i+1)); done
restore
i=0; while [ $i -lt 10 ]; do sleep 1; snap C; i=$((i+1)); done
cmp $D/config.conf $BK && echo "config restored byte-identical" >> $O/test.log
grep -E "$(date +%F) 20:[2-5][0-9]" $D/engine.log | grep -E 'fuse|re-arm|layer|tj:|config' >> $O/test.log
echo DONE >> $O/test.log
