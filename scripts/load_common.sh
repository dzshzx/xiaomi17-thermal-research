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
start_load() {
  sh "$W/load_cpu.sh" "$@" >/dev/null 2>&1 &
  manager=$!
}

stop_load() {
  [ -n "$manager" ] || return 0
  kill "$manager" 2>/dev/null
  wait "$manager" 2>/dev/null
  manager=""
}
