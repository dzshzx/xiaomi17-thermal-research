#!/system/bin/sh
# load_cpu.sh — CPU 负载发生器 v2（stop-file 机制，抗 kill -9）
# 用法：sh load_cpu.sh [n]    # 启动 n 个满载进程（默认 6）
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
    rm -f "$STOP" "$PIDS"
    echo "stop requested; leftover=$left"
    exit 0 ;;
esac
N=${1:-6}
case "$N" in ''|*[!0-9]*) N=6 ;; esac
[ "$N" -lt 1 ] && N=1
[ "$N" -gt 8 ] && N=8
rm -f "$STOP"
: > "$PIDS"
i=0
while [ "$i" -lt "$N" ]; do
  ( while [ ! -f "$STOP" ]; do :; done ) &
  echo $! >> "$PIDS"
  i=$((i+1))
done
echo "started $N loops; stop-file=$STOP"
while :; do
  sleep 2
  [ -f "$STOP" ] && break
done
sleep 1
rm -f "$PIDS"
echo "manager exit"
exit 0
