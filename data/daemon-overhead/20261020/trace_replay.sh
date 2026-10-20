#!/system/bin/sh
# 只读观察：临时 tracefs 实例记录完整回放进程树的 fork/exec/exit，结束即删除实例。
# 用法：trace_replay.sh <baseline|candidate> <轮数>；输出 trace-<v>.txt 与 trace-<v>.meta
O=/data/local/tmp/eta/overhead2-20261020
V=$1; N=${2:-20}
T=/sys/kernel/tracing; I=$T/instances/eta_fork2
[ -d "$I" ] && rmdir "$I"
mkdir "$I" || exit 1
echo 8192 > "$I/buffer_size_kb"
for e in sched_process_fork sched_process_exec sched_process_exit; do echo 1 > "$I/events/sched/$e/enable"; done
echo 1 > "$I/tracing_on"
/system/bin/sh "$O/full-$V.sh" "$N" 0 > "$O/trace-$V.meta" 2>&1 &
P=$!
wait "$P"
echo 0 > "$I/tracing_on"
cat "$I/trace" > "$O/trace-$V.txt"
for e in sched_process_fork sched_process_exec sched_process_exit; do echo 0 > "$I/events/sched/$e/enable"; done
rmdir "$I"
echo "pid=$P" >> "$O/trace-$V.meta"
ls "$T/instances"
