#!/system/bin/sh
# 由三个负载观察脚本加载，退出时各自决定何时还原节点和停止负载。
# 变量名对应原有日志的列名，实际路径只按 type 解析，重复时取首个。
discover_cdevs() {
  C8="" C9="" C30="" C32="" C33="" C34="" C35="" C36=""
  for dir in /sys/class/thermal/cooling_device*; do
    IFS= read -r typ < "$dir/type" || continue
    case "$typ" in
      cpu-hotplug7) C8=${C8:-$dir/cur_state};;
      cpu-hotplug6) C9=${C9:-$dir/cur_state};;
      display-fps) C30=${C30:-$dir/cur_state};;
      cpu-cluster0) C32=${C32:-$dir/cur_state};;
      cpu-cluster1) C33=${C33:-$dir/cur_state};;
      battery) C34=${C34:-$dir/cur_state};;
      kgsl) C35=${C35:-$dir/cur_state};;
      gpu) C36=${C36:-$dir/cur_state};;
    esac
  done
}

manager=""
session=""
start_load() {
  session=$(mktemp -d "$W/load.XXXXXX") || return 1
  sh "$W/load_cpu.sh" "$@" "$session" >/dev/null 2>&1 &
  manager=$!
  tries=0
  while [ "$tries" -lt 50 ] && kill -0 "$manager" 2>/dev/null; do
    if [ -f "$session/ready" ]; then return 0; fi
    sleep 0.1
    tries=$((tries+1))
  done
  echo "负载管理器未就绪" >&2
  return 1
}

stop_load() {
  [ -n "$session" ] || return 0
  # 只通知本轮管理器。即使它提前退出，也不会给复用 PID 的其他进程发送信号。
  touch "$session/stop"
  tries=0
  while [ -n "$manager" ] && kill -0 "$manager" 2>/dev/null; do
    if [ "$tries" -ge 30 ]; then
      echo "负载管理器未按时退出，保留停止请求 $session/stop" >&2
      return 1
    fi
    sleep 0.1
    tries=$((tries+1))
  done
  if [ -n "$manager" ]; then wait "$manager" 2>/dev/null; fi
  rm -f "$session/ready" "$session/stop"
  rmdir "$session"
  session="" manager=""
}
