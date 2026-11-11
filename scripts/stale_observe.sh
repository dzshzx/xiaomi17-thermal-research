#!/system/bin/sh
# 观察 state.txt 的 ts_epoch 与当前时间的差，检验 WebUI 30 秒过期阈值在真机长轮次下是否误报（只读）
# usage: stale_observe.sh <输出目录> <秒数>
O=$1; N=${2:-3600}
D=/data/adb/xiaomi_charge_thermal
mkdir -p "$O"
echo "start $(date '+%F %T') N=$N" > "$O/summary.txt"
max=0; over15=0; over30=0; i=0
while [ $i -lt "$N" ]; do
  ts=$(sed -n 's/^ts_epoch=//p' "$D/state.txt" 2>/dev/null)
  now=$(date +%s)
  case "$ts" in ''|*[!0-9]*) echo "$now noread" >> "$O/gaps.txt" ;;
  *) g=$((now-ts))
     [ $g -gt $max ] && max=$g
     [ $g -gt 15 ] && { over15=$((over15+1)); echo "$now gap=$g $(sed -n 's/^layer=//p;s/^layer_reload=//p' "$D/state.txt" | tr '\n' ' ')" >> "$O/gaps.txt"; }
     [ $g -gt 30 ] && over30=$((over30+1)) ;;
  esac
  i=$((i+1))
  [ $((i % 60)) = 0 ] && echo "t=$i max=$max over15=$over15 over30=$over30" > "$O/progress.txt"
  sleep 1
done
echo "end $(date '+%F %T') samples=$i max_gap=$max over15=$over15 over30=$over30" >> "$O/summary.txt"
