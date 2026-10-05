#!/system/bin/sh
# Read-only per-cluster LMH evidence. No load generation, no sysfs writes.
# Usage: sh monitor.sh OUTPUT_DIR [sample_count=60] [interval_seconds=1]
OUT=$1
COUNT=${2:-60}
PERIOD=${3:-1}
case "$COUNT" in ''|*[!0-9]*) exit 2;; esac
case "$PERIOD" in ''|*[!0-9]*) exit 2;; esac
[ "$COUNT" -ge 1 ] && [ "$COUNT" -le 1800 ] && [ "$PERIOD" -ge 1 ] || exit 2
mkdir -p "$OUT" || exit 1
[ ! -e "$OUT/samples.csv" ] || { echo 'Refusing overwrite'; exit 1; }
: > "$OUT/sensors.tsv"
for z in /sys/class/thermal/thermal_zone*; do
 IFS= read -r t < "$z/type" || continue
 case "$t" in cpu-0-*|cpullc-0-*) group=c0;; cpu-1-*|cpullc-1-*) group=c1;; qmx-0-*) group=qmx0;; qmx-1-*) group=qmx1;; gpuss-*) group=gpu;; cpu_therm) group=cpu_therm;; cpu-hw-trip-*) group=threshold;; *) continue;; esac
 printf '%s\t%s\t%s\n' "$group" "$t" "$z/temp" >> "$OUT/sensors.tsv"
done
: > "$OUT/power.tsv"
for q in /sys/class/powercap/qpt:*; do
 [ -r "$q/power_uw" ] || continue
 IFS= read -r name < "$q/name"
 printf '%s\t%s\n' "$name" "$q/power_uw" >> "$OUT/power.tsv"
done
cp /data/adb/xiaomi_charge_thermal/config.conf "$OUT/config.start"
readv() { local v; if IFS= read -r v < "$1" 2>/dev/null; then printf '%s' "$v"; else printf 'NA'; fi; }
echo 'uptime_start,uptime_end,tj0_max_mC,tj1_max_mC,gpu_max_mC,cpu_therm_mC,batt_dC,body_dC,lmh0_pre,lmh6_pre,lmh0_post,lmh6_post,p0_max,p6_max,gpu_max_hz,dyntj_mC,usb,state_age_s,qmx0_max_mC,qmx1_max_mC' > "$OUT/samples.csv"
i=0
while [ "$i" -lt "$COUNT" ]; do
 start=$(readv /proc/uptime); start=${start%% *}
 l0=$(readv /sys/kernel/lmh_stats_0/dcvsh_freq_limit)
 l6=$(readv /sys/kernel/lmh_stats_6/dcvsh_freq_limit)
 m0=-999999; m1=-999999; mg=-999999; mq0=-999999; mq1=-999999; ct=NA
 while read -r group name path; do
  value=$(readv "$path")
  printf '%s\t%s\t%s\n' "$start" "$name" "$value" >> "$OUT/temperatures.tsv"
  case "$value" in ''|*[!0-9-]*) continue;; esac
  case "$group" in
   c0) [ "$value" -gt "$m0" ] && m0=$value;;
   c1) [ "$value" -gt "$m1" ] && m1=$value;;
   qmx0) [ "$value" -gt "$mq0" ] && mq0=$value;;
   qmx1) [ "$value" -gt "$mq1" ] && mq1=$value;;
   gpu) [ "$value" -gt "$mg" ] && mg=$value;;
   cpu_therm) ct=$value;;
  esac
 done < "$OUT/sensors.tsv"
 while read -r name path; do printf '%s\t%s\t%s\n' "$start" "$name" "$(readv "$path")" >> "$OUT/power-readings.tsv"; done < "$OUT/power.tsv"
 body=NA
 while IFS='=' read -r key value; do [ "$key" = body ] && body=$value; done < /data/adb/xiaomi_charge_thermal/state.txt
 mt=$(stat -c %Y /data/adb/xiaomi_charge_thermal/state.txt)
 age=$(($(date +%s)-mt))
 b=$(readv /sys/class/power_supply/battery/temp)
 p0=$(readv /sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq)
 p6=$(readv /sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq)
 gf=$(readv /sys/class/kgsl/kgsl-3d0/max_gpuclk)
 dt=$(readv /sys/class/thermal/thermal_message/dynamic_tj)
 usb=$(readv /sys/class/power_supply/usb/online)
 l0b=$(readv /sys/kernel/lmh_stats_0/dcvsh_freq_limit)
 l6b=$(readv /sys/kernel/lmh_stats_6/dcvsh_freq_limit)
 end=$(readv /proc/uptime); end=${end%% *}
 echo "$start,$end,$m0,$m1,$mg,$ct,$b,$body,$l0,$l6,$l0b,$l6b,$p0,$p6,$gf,$dt,$usb,$age,$mq0,$mq1" >> "$OUT/samples.csv"
 i=$((i+1)); [ "$i" -lt "$COUNT" ] && sleep "$PERIOD"
done
cp /data/adb/xiaomi_charge_thermal/config.conf "$OUT/config.end"
echo "DONE $OUT $COUNT samples"
