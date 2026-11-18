#!/system/bin/sh
# 只读：真实守护在一段时间内的CPU（自身+已回收子进程，CLK_TCK=100）与状态文件更新间隔。
# 用法：measure.sh <PID> <秒数>；每秒用内建read读一次state.txt的ts_epoch，不启动外部命令。
P=$1; DUR=${2:-120}; S=/data/adb/xiaomi_charge_thermal/state.txt
ticks() {
  read -r _s < "/proc/$P/stat"
  # shellcheck disable=SC2086 # 要按空白拆开 stat 的各字段
  set -- ${_s#*) }
  T=$(( ${12} + ${13} + ${14} + ${15} ))
}
up() { read -r U _r < /proc/uptime; }
ts() { E=""; while IFS= read -r l; do case "$l" in ts_epoch=*) E=${l#ts_epoch=}; break;; esac; done < "$S"; }
ticks; T0=$T; up; U0=$U; ts; prev=$E; maxgap=0; n=0
i=0
while [ $i -lt "$DUR" ]; do
  sleep 1; i=$((i+1))
  ts
  if [ -n "$E" ] && [ "$E" != "$prev" ]; then
    g=$((E - prev)); [ "$g" -gt "$maxgap" ] && maxgap=$g; prev=$E; n=$((n+1))
  fi
done
ticks; T1=$T; up; U1=$U
echo "pid=$P ticks=$T0->$T1 d=$((T1-T0)) uptime=$U0->$U1 updates=$n maxgap=${maxgap}s"
awk -v d=$((T1-T0)) -v a="$U0" -v b="$U1" 'BEGIN{printf "cpu_single_core_pct=%.2f\n", d/100/(b-a)*100}'
