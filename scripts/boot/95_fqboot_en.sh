#!/system/bin/sh
# 95_fqboot_en.sh — 启动早期启用 freq_qos 探针（一次性；需触发文件）
F=/data/local/tmp/thermal_work/fq_boot_capture.enable
[ -f "$F" ] || exit 0
cd /sys/kernel/tracing 2>/dev/null || exit 0
grep -qa 'fqa' kprobe_events || echo 'p:fqa freq_qos_add_request qos=%x0 req=%x1 type=%x2 val=%x3' >> kprobe_events
grep -qa 'fqu' kprobe_events || echo 'p:fqu freq_qos_update_request req=%x0 val=%x1' >> kprobe_events
grep -qa 'fqr' kprobe_events || echo 'p:fqr freq_qos_remove_request req=%x0' >> kprobe_events
echo 1 > events/kprobes/fqa/enable 2>/dev/null
echo 1 > events/kprobes/fqu/enable 2>/dev/null
echo 1 > events/kprobes/fqr/enable 2>/dev/null
echo > trace 2>/dev/null
echo 1 > tracing_on 2>/dev/null
exit 0
