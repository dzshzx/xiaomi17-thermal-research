#!/system/bin/sh
# lmh_matrix.sh v2 OUT_DIR "label:cpus:kind:load_s[:fixf_kHz[:dyntj_mC[:hwtrip_mC]]] ..." [cool_mC=62000] [cool_max_s=150]
# Waits for both CPU clusters < cool_mC and battery < 430 before each step.
# Stops the whole matrix when a step aborts.
OUT=$1; STEPS=$2; COOL=${3:-62000}; CMAX=${4:-150}
mkdir -p "$OUT" || exit 1
P6=/sys/devices/system/cpu/cpufreq/policy6
RESTORE_MIN=$(cat $P6/scaling_min_freq) RESTORE_MAX=$(cat $P6/scaling_max_freq) RESTORE_DTJ=$(cat /sys/devices/virtual/thermal/thermal_message/dynamic_tj)
export RESTORE_MIN RESTORE_MAX RESTORE_DTJ
for z in /sys/class/thermal/thermal_zone*; do case "$(cat "$z/type")" in cpu-hw-trip-0) RESTORE_HT0=$(cat "$z/trip_point_0_temp"); export RESTORE_HT0;; cpu-hw-trip-1) RESTORE_HT1=$(cat "$z/trip_point_0_temp"); export RESTORE_HT1;; esac; done
echo "$(cat /proc/uptime) restore_targets min=$RESTORE_MIN max=$RESTORE_MAX dyntj=$RESTORE_DTJ hwtrip=$RESTORE_HT0/$RESTORE_HT1" >> "$OUT/matrix.log"
maxof() {
  m=0
  for z in /sys/class/thermal/thermal_zone*; do
    read -r t < "$z/type"
    # shellcheck disable=SC2254 # $1 是 zone type 的通配模式（如 'cpu-1-*'），要按模式匹配
    case "$t" in $1) read -r v < "$z/temp"; [ "$v" -gt "$m" ] && m=$v;; esac
  done
  echo "$m"
}
for s in $STEPS; do
  IFS=: read -r label cpus kind load fixf dyntj hwtrip <<EOF
$s
EOF
  w=0
  while [ $w -lt "$CMAX" ]; do
    a=$(maxof 'cpu-1-*'); b=$(maxof 'cpu-0-*'); bt=$(cat /sys/class/power_supply/battery/temp)
    [ "$a" -lt "$COOL" ] && [ "$b" -lt "$COOL" ] && [ "$bt" -lt 430 ] && break
    sleep 2; w=$((w+2))
  done
  echo "$(cat /proc/uptime) step=$label fixf=${fixf:-} dyntj=${dyntj:-} hwtrip=${hwtrip:-} cool_wait=$w c1=$a c0=$b batt=$bt" >> "$OUT/matrix.log"
  FIXF=$fixf DYNTJ=$dyntj HWTRIP=$hwtrip taskset 20 sh /data/local/tmp/eta/lmh_step.sh "$OUT" "$label" "$cpus" "$kind" "$load" 3 10 >> "$OUT/matrix.log" 2>&1 || {
    echo "MATRIX STOPPED at $label $(cat /proc/uptime)" >> "$OUT/matrix.log"; exit 1; }
done
echo "MATRIX DONE $(cat /proc/uptime)" >> "$OUT/matrix.log"
