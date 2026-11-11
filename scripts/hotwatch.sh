#!/system/bin/sh
# hotwatch.sh — 空闲→热负载全周期观测（找"谁在限频"）
# 采样：电池温度 / CPU温度 / CPU上限(p0,p6) / 关键冷却设备 / 热插拔 / 泄温节点
W=/data/local/tmp/thermal_work
T=/sys/class/thermal; P=/sys/devices/system/cpu/cpufreq
OUT=$W/hotwatch.log
: > $OUT
ZT=$(for z in "$T"/thermal_zone*/; do [ "$(cat "$z/type" 2>/dev/null)" = cpu_therm ] && { echo "$z/temp"; break; }; done)
snap(){ printf '%s batt=%s cputh=%s p0max=%s p6max=%s c8=%s c9=%s c30=%s c32=%s c33=%s c34=%s c35=%s c36=%s on4=%s on5=%s on7=%s nolim=%s sp=%s\n' \
 "$1" "$(cat /sys/class/power_supply/battery/temp 2>/dev/null)" "$(cat "$ZT" 2>/dev/null)" \
 "$(cat $P/policy0/scaling_max_freq 2>/dev/null)" "$(cat $P/policy6/scaling_max_freq 2>/dev/null)" \
 "$(cat $T/cooling_device8/cur_state 2>/dev/null)" "$(cat $T/cooling_device9/cur_state 2>/dev/null)" \
 "$(cat $T/cooling_device30/cur_state 2>/dev/null)" "$(cat $T/cooling_device32/cur_state 2>/dev/null)" \
 "$(cat $T/cooling_device33/cur_state 2>/dev/null)" "$(cat $T/cooling_device34/cur_state 2>/dev/null)" \
 "$(cat $T/cooling_device35/cur_state 2>/dev/null)" "$(cat $T/cooling_device36/cur_state 2>/dev/null)" \
 "$(cat /sys/devices/system/cpu/cpu4/online 2>/dev/null)" "$(cat /sys/devices/system/cpu/cpu5/online 2>/dev/null)" "$(cat /sys/devices/system/cpu/cpu7/online 2>/dev/null)" \
 "$(cat $T/thermal_message/cpu_nolimit_temp 2>/dev/null)" "$(cat $T/thermal_message/special_cpu_limit 2>/dev/null)" >> $OUT; }
echo "watch start $(date '+%T') zt=$ZT" >> $OUT
# 空闲 30s
i=1; while [ $i -le 6 ]; do snap "I$i"; sleep 5; i=$((i+1)); done
echo "load start $(date '+%T')" >> $OUT
sh $W/load_cpu.sh 8 >/dev/null 2>&1
# 兜底停载（300s 后无论如何停）
( sleep 300; sh $W/load_cpu.sh stop ) >/dev/null 2>&1 &
i=1
while [ $i -le 48 ]; do snap "L$i"; sleep 5; i=$((i+1)); done
echo "load stop $(date '+%T')" >> $OUT
sh $W/load_cpu.sh stop >/dev/null 2>&1
sleep 5; snap FINAL
echo "DONE $(date '+%T')" >> $OUT
