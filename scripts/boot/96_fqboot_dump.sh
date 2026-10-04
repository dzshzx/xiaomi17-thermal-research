#!/system/bin/sh
# 96_fqboot_dump.sh — 启动阶段采集：fq 事件 + p0/p6 状态（一次性；需触发文件）
F=/data/local/tmp/thermal_work/fq_boot_capture.enable
[ -f "$F" ] || exit 0
W=/data/local/tmp/thermal_work
LOG=$W/fq_boot.log
TR=/sys/kernel/tracing
(
  echo "=== fq_boot dump start $(date '+%F %T') ==="
  cd "$TR" 2>/dev/null || exit 1
  grep -qa 'fqa' kprobe_events || echo 'p:fqa freq_qos_add_request qos=%x0 req=%x1 type=%x2 val=%x3' >> kprobe_events
  grep -qa 'fqu' kprobe_events || echo 'p:fqu freq_qos_update_request req=%x0 val=%x1' >> kprobe_events
  grep -qa 'fqr' kprobe_events || echo 'p:fqr freq_qos_remove_request req=%x0' >> kprobe_events
  echo 1 > events/kprobes/fqa/enable 2>/dev/null
  echo 1 > events/kprobes/fqu/enable 2>/dev/null
  echo 1 > events/kprobes/fqr/enable 2>/dev/null
  echo > trace 2>/dev/null
  echo 1 > tracing_on 2>/dev/null
  (
    j=0
    while [ $j -lt 150 ]; do
      echo "$(date '+%F %T') p0=$(cat /sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq 2>/dev/null) p6=$(cat /sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq 2>/dev/null) batt=$(cat /sys/class/power_supply/battery/temp 2>/dev/null)" >> "$LOG.state"
      sleep 2; j=$((j+1))
    done
  ) &
  i=0
  while [ $i -lt 150 ]; do
    sleep 2
    n=$(grep -acE 'fqa|fqu|fqr' trace 2>/dev/null)
    if [ "${n:-0}" -gt 0 ]; then
      echo "--- $(date '+%F %T') p0=$(cat /sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq) p6=$(cat /sys/devices/system/cpu/cpufreq/policy6/scaling_max_freq)"
      grep -aE 'fqa|fqu|fqr' trace | tail -n 150
      echo > trace
    fi
    i=$((i+1))
  done
  echo "=== fq_boot dump end $(date '+%F %T') ==="
  rm -f "$F"
) >> "$LOG" 2>&1 &
exit 0
