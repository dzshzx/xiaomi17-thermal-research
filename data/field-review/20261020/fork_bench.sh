#!/system/bin/sh
# 只读微基准：同一个温度节点，比较“命令替换调用函数”(每次 fork) 与“函数直接写变量”(不 fork) 的 CPU 开销。
# 只读取 sysfs，不写任何节点。用法：/system/bin/sh fork_bench.sh <次数>
N=${1:-300}
Z=$(for z in /sys/class/thermal/thermal_zone*; do [ "$(cat $z/type)" = battery ] && { echo $z/temp; break; }; done)
read_value() {   # 与 run.sh v2.0.14 相同的快路径
  [ -n "$1" ] || return 1
  _rv_value=""; _rv_sep=""
  { while IFS= read -r _rv_line || [ -n "$_rv_line" ]; do _rv_value="$_rv_value$_rv_sep$_rv_line"; _rv_sep='
'; done < "$1"; } 2>/dev/null || return 1
  case "$_rv_value" in ''|*[!0-9-]*) cat "$1" 2>/dev/null ;; *) echo "$_rv_value" ;; esac
}
read_value_to() { # 候选写法：结果放进 RV，不经命令替换
  RV=""; [ -n "$1" ] || return 1
  _rv_sep=""
  { while IFS= read -r _rv_line || [ -n "$_rv_line" ]; do RV="$RV$_rv_sep$_rv_line"; _rv_sep='
'; done < "$1"; } 2>/dev/null || return 1
  case "$RV" in ''|*[!0-9-]*) RV=$(cat "$1" 2>/dev/null) ;; esac
}
ticks() { awk '{print $14+$15+$16+$17}' /proc/$$/stat; }
a=$(ticks); i=0; while [ $i -lt $N ]; do v=$(read_value "$Z"); i=$((i+1)); done; b=$(ticks)
c=$(ticks); i=0; while [ $i -lt $N ]; do read_value_to "$Z"; v=$RV; i=$((i+1)); done; d=$(ticks)
e=$(ticks); i=0; while [ $i -lt $N ]; do v=$(date +%s); i=$((i+1)); done; f=$(ticks)
echo "node=$Z N=$N last=$v"
echo "subst_fork_ms_per_call=$(( (b-a)*10000/N ))e-1"
echo "no_fork_ms_per_call=$(( (d-c)*10000/N ))e-1"
echo "exec_date_ms_per_call=$(( (f-e)*10000/N ))e-1"
