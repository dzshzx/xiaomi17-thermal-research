#!/system/bin/sh
# 只读观察电池保险丝期间配置层换载荷的时序：状态有变化才记一行。
# 用法: fuse_swap_watch.sh <秒> <输出文件>
N=${1:-10800}; O=${2:-/data/local/tmp/thermal_work/fuse-swap-20261007/watch.log}
mkdir -p "$(dirname "$O")"
D=/data/adb/xiaomi_charge_thermal
T=/data/vendor/thermal/decrypt.txt
end=$(( $(cut -d. -f1 /proc/uptime) + N ))
last=""
echo "# start $(date '+%F %T') dur=${N}s" >> "$O"
while [ "$(cut -d. -f1 /proc/uptime)" -lt "$end" ]; do
  s=$(grep -E '^(mode|trip_src|layer|layer_set|tj_state|dyntj|hwtrip|gpu_trip|trip_bad)=' $D/state.txt 2>/dev/null | tr '\n' ' ')
  g=$(grep -c MONITOR-GPU $T 2>/dev/null)
  k="$s gpu_seg=$g mi=$(pidof mi_thermald)"
  if [ "$k" != "$last" ]; then
    b=$(grep -E '^(batt|usb|ch_mode)=' $D/state.txt | tr '\n' ' ')
    echo "$(date +%T) $(cut -d' ' -f1 /proc/uptime) $k | $b" >> "$O"
    last=$k
  fi
  sleep 1
done
echo "# end $(date '+%F %T')" >> "$O"
