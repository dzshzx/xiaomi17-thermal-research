#!/system/bin/sh
# load_cpu.sh — CPU 负载发生器 v2（stop-file 机制，抗 kill -9）
# 用法：sh load_cpu.sh [n] [最长秒数]  # 默认 6 个进程，不设时限
#       sh load_cpu.sh stop  # 停止（写 stop 文件让所有循环自然退出）
W=/data/local/tmp/thermal_work
STOP=$W/load.stop
PIDS=$W/load.pids
case "$1" in
  stop)
    [ -f "$PIDS" ] || exit 0
    read -r owner < "$PIDS" || exit 1
    case "$owner" in ''|*[!0-9]*) exit 1;; esac
    # 管理器最后才删除占用标记。只给当前这一轮发停止请求。
    request=$W/load.stop.$owner
    touch "$request" || exit 1
    tries=0
    while [ "$tries" -lt 50 ]; do
      if [ ! -f "$PIDS" ] || [ "$(head -1 "$PIDS")" != "$owner" ]; then
        rm -f "$request"
        exit 0
      fi
      if [ ! -d "/proc/$owner" ]; then
        # 管理器被强杀后，只有抢到清理权且再次核对过记录的停止命令能删残留。
        mkdir "$request.cleanup" 2>/dev/null || exit 1
        if [ -f "$PIDS" ] && [ "$(head -1 "$PIDS")" = "$owner" ]; then
          rm -f "$STOP" "$PIDS"
        fi
        rm -f "$request"
        rmdir "$request.cleanup"
        exit 0
      fi
      sleep 0.1
      tries=$((tries+1))
    done
    echo "负载管理器尚未退出" >&2
    exit 1 ;;
esac
N=${1:-6}
case "$N" in ''|*[!0-9]*) N=6 ;; esac
[ "$N" -lt 1 ] && N=1
[ "$N" -gt 8 ] && N=8
limit=${2:-0}
case "$limit" in ''|*[!0-9]*) exit 2;; esac
# 只允许一个管理器占用停止文件，旧任务的停止请求不能被新任务清除。
session=${3:-}
request=$W/load.stop.$$
( set -C; echo "$$" > "$PIDS" ) 2>/dev/null || { echo "已有负载记录，请先核实" >&2; exit 1; }
children=""
cleanup() {
  trap - EXIT
  trap '' INT TERM HUP
  touch "$STOP"
  for child in $children; do kill "$child" 2>/dev/null; done
  for child in $children; do wait "$child" 2>/dev/null; done
  rm -f "$STOP" "$request"
  rm -f "$PIDS"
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
  echo "$!" >> "$PIDS" || exit 1
  i=$((i+1))
done
for child in $children; do kill -0 "$child" 2>/dev/null || exit 1; done
if [ -n "$session" ]; then touch "$session/ready" || exit 1; fi
echo "started $N loops; stop-file=$STOP"
while :; do
  if [ -f "$STOP" ] || [ -f "$request" ]; then break; fi
  if [ -n "$session" ] && [ -f "$session/stop" ]; then break; fi
  read -r up _ < /proc/uptime || exit 1
  if [ "$limit" -gt 0 ] && [ "${up%%.*}" -ge "$end" ]; then break; fi
  sleep 2
done
echo "manager exit"
exit 0
