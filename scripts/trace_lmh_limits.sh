#!/system/bin/sh
set -eu
ROOT=/sys/kernel/tracing
OUT=$(mktemp -d /data/local/tmp/thermal_work/lmh-mechanism/limits-trace.XXXXXX)
I=$ROOT/instances/eta_lmh_$$
mkdir "$I"
cleanup() {
 echo 0 > "$I/tracing_on" 2>/dev/null || true
 echo 0 > "$I/events/enable" 2>/dev/null || true
 rmdir "$I" 2>/dev/null || true
}
trap cleanup EXIT
trap 'exit 2' INT TERM HUP
echo 0 > "$I/tracing_on"
echo 128 > "$I/buffer_size_kb"
for e in scmi/scmi_fc_call scmi/scmi_xfer_begin; do
 echo 'protocol_id == 19 && (msg_id == 5 || msg_id == 7)' > "$I/events/$e/filter"
 echo 1 > "$I/events/$e/enable"
 cp "$I/events/$e/format" "$OUT/$(basename "$e").format"
done
echo 1 > "$I/events/lmh_stats/thermal_hw_freq_limit/enable"
cp /data/adb/xiaomi_charge_thermal/config.conf "$OUT/config.before"
cat /sys/kernel/lmh_stats_0/dcvsh_freq_limit_residency > "$OUT/lmh0.before"
cat /sys/kernel/lmh_stats_6/dcvsh_freq_limit_residency > "$OUT/lmh6.before"
echo 1 > "$I/tracing_on"
sleep 20
echo 0 > "$I/tracing_on"
cat "$I/trace" > "$OUT/trace.txt"
for f in "$I"/per_cpu/cpu*/stats; do echo "$f"; cat "$f"; done > "$OUT/buffer-stats.txt"
cat /sys/kernel/lmh_stats_0/dcvsh_freq_limit_residency > "$OUT/lmh0.after"
cat /sys/kernel/lmh_stats_6/dcvsh_freq_limit_residency > "$OUT/lmh6.after"
cp /data/adb/xiaomi_charge_thermal/config.conf "$OUT/config.after"
echo "OUT=$OUT"
wc -l "$OUT/trace.txt"
if cmp -s "$OUT/config.before" "$OUT/config.after"; then echo CONFIG_UNCHANGED; fi
