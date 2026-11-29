#!/system/bin/sh
# 采集已启用的 MCA 充电环形日志。不修改日志开关或硬件配置。
OUT=$1
[ -d "$OUT" ] || exit 2
L=/sys/class/xm_power/charge_log
[ -r "$L/dump_log_buff" ] || exit 3
i=0
while :; do
 if [ $((i%1800)) -eq 0 ]; then
  seg=$(printf '%06d' $((i/1800)))
  F=$OUT/charge-ring-$seg.log
  [ ! -e "$F" ] || exit 1
 fi
 {
  printf '=== read=%s time=%s uptime=' "$i" "$(date '+%Y-%m-%dT%H:%M:%S%z')"
  IFS= read -r u < /proc/uptime; echo "$u"
  printf 'cur_buff='; cat "$L/cur_buff"
  cat "$L/dump_log_buff"
  echo '--- charge_info ---'; cat "$L/charge_log_info"
  echo "=== end_read=$i ==="
 } >> "$F" 2>&1
 i=$((i+1)); sleep 2
done
