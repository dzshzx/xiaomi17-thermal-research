#!/system/bin/sh
# 用法：lmh_matrix.sh OUT_DIR "label:cpus:kind:load_s[:fixf_kHz[:dyntj_mC[:hwtrip_mC]]] ..." [cool_mC=62000] [cool_max_s=150]
# 每步开始前等待两个 CPU 簇温度低于 cool_mC 且电池温度低于 430。
# 任意一步中止时停止整组矩阵测试。
OUT=$1; STEPS=$2; COOL=${3:-62000}; CMAX=${4:-150}
mkdir -p "$OUT" || exit 1
P6=/sys/devices/system/cpu/cpufreq/policy6
RESTORE_MIN=$(cat $P6/scaling_min_freq) RESTORE_MAX=$(cat $P6/scaling_max_freq) RESTORE_DTJ=$(cat /sys/devices/virtual/thermal/thermal_message/dynamic_tj)
export RESTORE_MIN RESTORE_MAX RESTORE_DTJ
RESTORE_HT0=""; RESTORE_HT1=""
export RESTORE_HT0 RESTORE_HT1
for z in /sys/class/thermal/thermal_zone*; do case "$(cat "$z/type")" in cpu-hw-trip-0) RESTORE_HT0=$(cat "$z/trip_point_0_temp"); export RESTORE_HT0;; cpu-hw-trip-1) RESTORE_HT1=$(cat "$z/trip_point_0_temp"); export RESTORE_HT1;; esac; done
echo "$(cat /proc/uptime) restore_targets min=$RESTORE_MIN max=$RESTORE_MAX dyntj=$RESTORE_DTJ hwtrip=$RESTORE_HT0/$RESTORE_HT1" >> "$OUT/matrix.log"
number() { case "$1" in ''|*[!0-9]*) return 1;; esac; [ "$1" -ge 0 ] 2>/dev/null; }
parse_step() {
  IFS=: read -r label cpus kind load fixf dyntj hwtrip <<EOF
$1
EOF
}
# 整组所需的恢复目标必须在第一步写入前全部读到。
for s in $STEPS; do
  parse_step "$s"
  if [ -n "$fixf" ]; then number "$RESTORE_MIN" && number "$RESTORE_MAX" || exit 1; fi
  if [ -n "$dyntj" ]; then number "$RESTORE_DTJ" || exit 1; fi
  if [ -n "$hwtrip" ]; then number "$RESTORE_HT0" && number "$RESTORE_HT1" || exit 1; fi
done
read_temperatures() {
  a="" b=""
  for z in /sys/class/thermal/thermal_zone*; do
    IFS= read -r t < "$z/type" || continue
    case "$t" in cpu-0-*|cpu-1-*) ;; *) continue;; esac
    read -r v < "$z/temp" && number "$v" || return 1
    case "$t" in
      cpu-1-*) if [ -z "$a" ] || [ "$v" -gt "$a" ]; then a=$v; fi;;
      cpu-0-*) if [ -z "$b" ] || [ "$v" -gt "$b" ]; then b=$v; fi;;
    esac
  done
  [ -n "$a" ] && [ -n "$b" ] &&
    read -r bt < /sys/class/power_supply/battery/temp && number "$bt"
}
for s in $STEPS; do
  parse_step "$s"
  w=0
  while [ $w -lt "$CMAX" ]; do
    read_temperatures ||
      { echo "温度失读，停止矩阵" >&2; exit 1; }
    [ "$a" -lt "$COOL" ] && [ "$b" -lt "$COOL" ] && [ "$bt" -lt 430 ] && break
    sleep 2; w=$((w+2))
  done
  [ "$w" -lt "$CMAX" ] || { echo "冷却超时，停止矩阵" >&2; exit 1; }
  echo "$(cat /proc/uptime) step=$label fixf=${fixf:-} dyntj=${dyntj:-} hwtrip=${hwtrip:-} cool_wait=$w c1=$a c0=$b batt=$bt" >> "$OUT/matrix.log"
  FIXF=$fixf DYNTJ=$dyntj HWTRIP=$hwtrip taskset 20 sh /data/local/tmp/eta/lmh_step.sh "$OUT" "$label" "$cpus" "$kind" "$load" 3 10 >> "$OUT/matrix.log" 2>&1 || {
    echo "MATRIX STOPPED at $label $(cat /proc/uptime)" >> "$OUT/matrix.log"; exit 1; }
done
echo "MATRIX DONE $(cat /proc/uptime)" >> "$OUT/matrix.log"
