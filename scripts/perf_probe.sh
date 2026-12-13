#!/system/bin/sh
# perf_probe.sh — 日常温控对抗探针 v1（可回滚；实验用）
# 验证：把 CPU/GPU 上限写高后，系统（mi_thermald）是否会回压、多快回压。
# 用法：sh perf_probe.sh
# 流程：记录原值 → 写高(policy0=3628800, policy6=4396800, gpu cdev=0) → 6 进程负载 100s
#       → 每秒采样 → 停止负载 → 还原原值。日志/CSV 落在 thermal_work/。
W=/data/local/tmp/thermal_work
TS=$(date +%Y%m%d_%H%M%S)
CSV=$W/perf_probe_${TS}.csv
LOG=$W/perf_probe_${TS}.log
P0=/sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq
P6=/sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq
cdev() {
  for d in /sys/class/thermal/cooling_device*; do
    if [ "$(cat "$d/type" 2>/dev/null)" = "$1" ]; then echo "$d/cur_state"; return 0; fi
  done
  return 1
}
G=$(cdev gpu) || exit 1
[ ! -e "$W/load.pids" ] || exit 1
BT=/sys/class/power_supply/battery/temp
KGC=/sys/class/kgsl/kgsl-3d0/devfreq/cur_freq

rd(){ cat "$1" 2>/dev/null | tr -d ' \r\n'; }
log(){ echo "$(date '+%F %T') $*" >> "$LOG"; }

O0=$(rd $P0); O6=$(rd $P6); OG=$(rd $G)
for saved in "$O0" "$O6" "$OG"; do case "$saved" in ''|*[!0-9]*) exit 1;; esac; done
log "=== perf_probe start === orig: p0=$O0 p6=$O6 gpu_cdev=$OG"

manager=""
stop_load() {
  [ -n "$manager" ] || return 0
  kill "$manager" 2>/dev/null
  wait "$manager" 2>/dev/null
  manager=""
}
finish(){
  trap - EXIT
  trap '' INT TERM HUP
  stop_load
  echo "$O0" > $P0 2>/dev/null; echo "$O6" > $P6 2>/dev/null; echo "$OG" > $G 2>/dev/null
  log "restored: p0=$(rd $P0) p6=$(rd $P6) gpu_cdev=$(rd $G)"
}

trap finish EXIT
trap 'log "trap INT/TERM"; exit 3' INT TERM HUP

echo 'epoch,batt_t,p0_max,p0_cur,p6_max,p6_cur,gpu_cdev,kgsl_cur' > "$CSV"
echo 3628800 > $P0 2>/dev/null
echo 4396800 > $P6 2>/dev/null
echo 0 > $G 2>/dev/null
log "wrote: p0=$(rd $P0) p6=$(rd $P6) gpu_cdev=$(rd $G)"

sh "$W/load_cpu.sh" 6 150 >/dev/null 2>&1 &
manager=$!

first=1; i=1
while [ $i -le 100 ]; do
  P0M=$(rd $P0); P0C=$(rd /sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq)
  P6M=$(rd $P6); P6C=$(rd /sys/devices/system/cpu/cpu6/cpufreq/scaling_cur_freq)
  GC=$(rd $G); KC=$(rd $KGC); B=$(rd $BT)
  echo "$(date +%s),$B,$P0M,$P0C,$P6M,$P6C,$GC,$KC" >> "$CSV"
  if [ $first -eq 1 ] && [ -n "$P0M" ]; then
    if [ "$P0M" != "3628800" ] || [ "$P6M" != "4396800" ] || [ "$GC" != "0" ]; then
      first=0; log "REVERT: +${i}s p0=$P0M p6=$P6M gpu_cdev=$GC"
    fi
  fi
  case "$B" in ''|*[!0-9]*) log '电池温度读取失败'; exit 1;; *) if [ "$B" -ge 460 ]; then log "fuse batt=$B at +${i}s"; break; fi;; esac
  i=$((i+1)); sleep 1
done

finish
log "end csv=$CSV"
echo "probe done: $CSV"
