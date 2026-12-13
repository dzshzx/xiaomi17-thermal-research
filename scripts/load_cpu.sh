#!/system/bin/sh
# load_cpu.sh — CPU 负载发生器 v2（stop-file 机制，抗 kill -9）
# 用法：sh load_cpu.sh [n] [最长秒数]  # 默认 6 个进程，不设时限
#       sh load_cpu.sh stop  # 停止（写 stop 文件让所有循环自然退出）
W=/data/local/tmp/thermal_work
STOP=$W/load.stop
PIDS=$W/load.pids
case "$1" in
  stop)
    touch "$STOP"
    sleep 3
    left=0
    if [ -f "$PIDS" ]; then
      while read -r p; do [ -d "/proc/$p" ] && left=$((left+1)); done < "$PIDS"
    fi
    if [ "$left" = 0 ]; then rm -f "$STOP" "$PIDS"; fi
    echo "stop requested; leftover=$left"
    exit 0 ;;
esac
N=${1:-6}
case "$N" in ''|*[!0-9]*) N=6 ;; esac
[ "$N" -lt 1 ] && N=1
[ "$N" -gt 8 ] && N=8
limit=${2:-0}
case "$limit" in ''|*[!0-9]*) exit 2;; esac
# 只允许一个管理器占用停止文件，旧任务的停止请求不能被新任务清除。
( set -C; : > "$PIDS" ) 2>/dev/null || { echo "已有负载记录，请先核实" >&2; exit 1; }
children=""
cleanup() {
  trap - EXIT
  trap '' INT TERM HUP
  touch "$STOP"
  for child in $children; do kill "$child" 2>/dev/null; done
  for child in $children; do wait "$child" 2>/dev/null; done
  rm -f "$STOP" "$PIDS"
}
trap cleanup EXIT
trap 'exit 130' INT TERM HUP
rm -f "$STOP"
read -r up _ < /proc/uptime || exit 1
end=$((${up%%.*} + limit))
i=0
while [ "$i" -lt "$N" ]; do
  ( while [ ! -f "$STOP" ] && [ -d "/proc/$$" ]; do :; done ) &
  children="$children $!"
  echo "$!" >> "$PIDS"
  i=$((i+1))
done
echo "started $N loops; stop-file=$STOP"
while :; do
  [ -f "$STOP" ] && break
  read -r up _ < /proc/uptime || exit 1
  if [ "$limit" -gt 0 ] && [ "${up%%.*}" -ge "$end" ]; then break; fi
  sleep 2
done
echo "manager exit"
exit 0
