#!/system/bin/sh
# hotwatch.sh — 空闲→热负载全周期观测（找"谁在限频"）
# 采样：电池温度 / CPU温度 / CPU上限(p0,p6) / 关键冷却设备 / 热插拔 / 泄温节点
W=/data/local/tmp/thermal_work
T=/sys/class/thermal; P=/sys/devices/system/cpu/cpufreq
OUT=$W/hotwatch.log
: > $OUT
ZT=$(for z in "$T"/thermal_zone*/; do [ "$(cat "$z/type" 2>/dev/null)" = cpu_therm ] && { echo "$z/temp"; break; }; done)
[ -r "$W/load_common.sh" ] && [ -r "$W/load_cpu.sh" ] || { echo "缺少负载脚本" >&2; exit 1; }
. "$W/load_common.sh" || exit 1
discover_cdevs
snap(){ printf '%s batt=%s cputh=%s p0max=%s p6max=%s c8=%s c9=%s c30=%s c32=%s c33=%s c34=%s c35=%s c36=%s on4=%s on5=%s on7=%s nolim=%s sp=%s\n' \
 "$1" "$(cat /sys/class/power_supply/battery/temp 2>/dev/null)" "$(cat "$ZT" 2>/dev/null)" \
 "$(cat $P/policy0/scaling_max_freq 2>/dev/null)" "$(cat $P/policy6/scaling_max_freq 2>/dev/null)" \
 "$(cat "$C8" 2>/dev/null)" "$(cat "$C9" 2>/dev/null)" \
 "$(cat "$C30" 2>/dev/null)" "$(cat "$C32" 2>/dev/null)" \
 "$(cat "$C33" 2>/dev/null)" "$(cat "$C34" 2>/dev/null)" \
 "$(cat "$C35" 2>/dev/null)" "$(cat "$C36" 2>/dev/null)" \
 "$(cat /sys/devices/system/cpu/cpu4/online 2>/dev/null)" "$(cat /sys/devices/system/cpu/cpu5/online 2>/dev/null)" "$(cat /sys/devices/system/cpu/cpu7/online 2>/dev/null)" \
 "$(cat $T/thermal_message/cpu_nolimit_temp 2>/dev/null)" "$(cat $T/thermal_message/special_cpu_limit 2>/dev/null)" >> $OUT; }
echo "watch start $(date '+%T') zt=$ZT" >> $OUT
# 空闲 30s
i=1; while [ $i -le 6 ]; do snap "I$i"; sleep 5; i=$((i+1)); done
echo "load start $(date '+%T')" >> $OUT
trap stop_load EXIT
trap 'exit 130' INT TERM HUP
[ ! -e "$W/load.pids" ] || exit 1
start_load 8 300 || exit 1
i=1
while [ $i -le 48 ]; do snap "L$i"; sleep 5; i=$((i+1)); done
echo "load stop $(date '+%T')" >> $OUT
stop_load || exit 1
sleep 5; snap FINAL
echo "DONE $(date '+%T')" >> $OUT
