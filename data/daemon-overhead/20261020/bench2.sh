#!/system/bin/sh
# 只读微基准：剩余外部命令与候选写法的 CPU 开销（本进程 + 已回收子进程，CLK_TCK=100）。
# 只读 sysfs/proc，写入仅限本目录临时文件。用法：/system/bin/sh bench2.sh <次数>
N=${1:-200}
W=$(dirname "$0")/bench.tmp; mkdir -p "$W"
ticks() { read -r _s < /proc/$$/stat; set -- ${_s#*) }; echo $(( ${12} + ${13} + ${14} + ${15} )); }
run() { # $1=名称 其余=每次执行的命令
  _name=$1; shift
  a=$(ticks); i=0; while [ $i -lt $N ]; do eval "$*"; i=$((i+1)); done; b=$(ticks)
  echo "$_name ms_per_call=$(( (b-a)*10000/N ))e-1"
}
f() { echo 1; }
touch "$W/conf" "$W/ref"
run subst_fn 'v=$(f)'
run builtin_noop 'v=1'
run exec_sleep0 'sleep 0'
run exec_date 'v=$(date "+%Y-%m-%d %H:%M:%S %s")'
run exec_stat 'v=$(stat -c %Y "$W/conf")'
run test_nt_ot '[ "$W/conf" -nt "$W/ref" ] || [ "$W/conf" -ot "$W/ref" ]'
run exec_mv 'echo x > "$W/s.tmp"; mv "$W/s.tmp" "$W/s"'
run grep_mounts 'v=$(grep -c "thermal_message/cpu_nolimit_temp" /proc/mounts)'
run read_mounts 'v=0; while IFS= read -r l; do case "$l" in *thermal_message/cpu_nolimit_temp*) v=$((v+1));; esac; done < /proc/mounts'
run read_uptime 'read -r u x < /proc/uptime; u=${u%%.*}'
run cut_uptime 'u=$(cut -d. -f1 /proc/uptime)'
echo "mounts_lines=$(wc -l < /proc/mounts) mounts_bytes=$(wc -c < /proc/mounts)"
rm -rf "$W"
