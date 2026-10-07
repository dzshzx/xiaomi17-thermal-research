#!/system/bin/sh
# 模拟 ROM 升级后 /odm/etc 与载荷清单不符：只改模块目录中 nogpu 清单第一行的原厂哈希，测完恢复。
M=/data/adb/modules/xiaomi17_charge_thermal
D=/data/adb/xiaomi_charge_thermal
O=/data/local/tmp/thermal_work/odm-mismatch-20261007
mkdir -p $O
MAN=$M/thermal-nogpu/manifest.txt
cp -p $MAN $O/manifest.orig
snap() {
  echo "== $1 $(date +%T) mi=$(pidof mi_thermald) files=$(ls /data/vendor/thermal/config 2>/dev/null | wc -l)"
  grep -E '^(layer|layer_set|tj_state|dyntj|hwtrip|gpu_trip|trip_bad)=' $D/state.txt | tr '\n' ' '; echo
  echo "decrypt: MONITOR-GPU=$(grep -c MONITOR-GPU /data/vendor/thermal/decrypt.txt) dynamic_ttj=$(grep -c dynamic_ttj /data/vendor/thermal/decrypt.txt)"
}
{
snap before
awk 'NR==1{$2="0000000000000000000000000000000000000000000000000000000000000000"} {print}' $O/manifest.orig > $MAN
echo "edited: $(head -1 $MAN | cut -c1-60)"
sh $M/ctl.sh restart
sleep 25
snap mismatch
cp -p $O/manifest.orig $MAN
cmp $MAN $O/manifest.orig && echo "manifest restored"
sh $M/ctl.sh restart
sleep 25
snap restored
grep -E 'layer:|tj:' $D/engine.log | tail -8
} 2>&1 | tee $O/run.txt
