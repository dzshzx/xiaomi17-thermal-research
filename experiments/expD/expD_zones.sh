#!/system/bin/sh
# expD_zones.sh — 扩展 zone 采样（实验 D/E 用）
# 用法：sh expD_zones.sh [输出文件]   # 默认 /data/local/tmp/thermal_work/expD_zones.csv
# 采样：charger_therm / battery / batt_temp / conn_therm / cp_tdie，每 4s 一行
# 停止：touch /data/local/tmp/thermal_work/zones.stop
W=/data/local/tmp/thermal_work
OUT=${1:-$W/expD_zones.csv}
STOP=$W/zones.stop
rm -f "$STOP"
Z75=""; Z69=""; Z71=""; Z85=""
for z in /sys/class/thermal/thermal_zone*/; do
  t=$(cat "$z/type" 2>/dev/null)
  case "$t" in
    charger_therm) Z75="$z/temp" ;;
    battery) Z69="$z/temp" ;;
    batt_temp) Z71="$z/temp" ;;
    conn_therm) Z85="$z/temp" ;;
  esac
done
if [ -z "$Z75" ] || [ -z "$Z69" ] || [ -z "$Z71" ] || [ -z "$Z85" ]; then
  echo "zone resolve failed: $Z75|$Z69|$Z71|$Z85"
  exit 1
fi
echo "zones: charger=$Z75 battery=$Z69 batt_temp=$Z71 conn=$Z85 out=$OUT"
echo 'epoch,charger_therm,battery,batt_temp,conn_therm,cp_tdie' > "$OUT"
while :; do
  [ -f "$STOP" ] && break
  printf '%s,%s,%s,%s,%s,%s\n' "$(date +%s)" \
    "$(cat $Z75 2>/dev/null)" "$(cat $Z69 2>/dev/null)" "$(cat $Z71 2>/dev/null)" \
    "$(cat $Z85 2>/dev/null)" "$(cat /sys/class/xm_power/cp_master/tdie 2>/dev/null)" >> "$OUT"
  sleep 4
done
rm -f "$STOP"
echo "zones sampler exit"
