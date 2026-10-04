#!/system/bin/sh
# fq_watch.sh — freq_qos 事件+状态长时监视（运行到重启或手动停止）
W=/data/local/tmp/thermal_work
LOG=$W/fq_watch.log
P0=/sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq
P6=/sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq
B=/sys/class/power_supply/battery/temp
TR=/sys/kernel/tracing/trace
log(){ echo "$(date '+%F %T') $*" >> "$LOG"; }
echo "=== fq_watch start (pid $$) ===" >> "$LOG"
cd /sys/kernel/tracing 2>/dev/null || exit 1
grep -qa 'fqa' kprobe_events || echo 'p:fqa freq_qos_add_request qos=%x0 req=%x1 type=%x2 val=%x3' >> kprobe_events
grep -qa 'fqu' kprobe_events || echo 'p:fqu freq_qos_update_request req=%x0 val=%x1' >> kprobe_events
grep -qa 'fqr' kprobe_events || echo 'p:fqr freq_qos_remove_request req=%x0' >> kprobe_events
echo 1 > events/kprobes/fqa/enable 2>/dev/null
echo 1 > events/kprobes/fqu/enable 2>/dev/null
echo 1 > events/kprobes/fqr/enable 2>/dev/null
echo 1 > tracing_on 2>/dev/null
i=0
while :; do
  sleep 12
  i=$((i+1))
  if [ $((i % 25)) -eq 1 ]; then
    WK=$(dumpsys power 2>/dev/null | grep -m1 -oE 'mWakefulness=[A-Za-z]+')
    log "state p0=$(cat $P0 2>/dev/null) p6=$(cat $P6 2>/dev/null) batt=$(cat $B 2>/dev/null) $WK"
  fi
  n=$(grep -acE 'fqa|fqu|fqr' "$TR" 2>/dev/null)
  if [ "${n:-0}" -gt 0 ]; then
    log "--- events ($n):"
    grep -aE 'fqa|fqu|fqr' "$TR" | tail -n 80 >> "$LOG"
    echo > "$TR"
  fi
  sz=$(wc -c < "$LOG" 2>/dev/null)
  if [ -n "$sz" ] && [ "$sz" -gt 524288 ]; then tail -n 800 "$LOG" > "$LOG.t" && mv "$LOG.t" "$LOG"; fi
done
