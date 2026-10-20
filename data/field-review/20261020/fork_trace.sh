#!/system/bin/sh
# 只读观察：用独立 tracefs 实例记录 30 秒内的 fork/exec/exit 事件，结束后删除实例。
# 不改温控节点、不碰守护；输出 fork_trace.txt 与守护 CPU 计数。
T=/sys/kernel/tracing
I=$T/instances/eta_fork
OUT=${1:-/data/local/tmp/eta/power-analysis-20261020-1127}
DUR=${2:-30}
D=$(cat /data/adb/xiaomi_charge_thermal/engine.pid)
[ -d "$I" ] && rmdir "$I"
mkdir "$I" || exit 1
echo 8192 > "$I/buffer_size_kb"
for e in sched_process_fork sched_process_exec sched_process_exit; do echo 1 > "$I/events/sched/$e/enable"; done
a=$(awk '{print $14+$15+$16+$17}' /proc/$D/stat); u0=$(cat /proc/uptime)
echo 1 > "$I/tracing_on"
sleep "$DUR"
echo 0 > "$I/tracing_on"
b=$(awk '{print $14+$15+$16+$17}' /proc/$D/stat); u1=$(cat /proc/uptime)
cat "$I/trace" > "$OUT/fork_trace.txt"
for e in sched_process_fork sched_process_exec sched_process_exit; do echo 0 > "$I/events/sched/$e/enable"; done
rmdir "$I"
echo "daemon=$D ticks=$a->$b uptime=$u0 -> $u1" > "$OUT/fork_trace_meta.txt"
cat "$OUT/fork_trace_meta.txt"; ls "$T/instances"
