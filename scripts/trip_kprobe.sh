#!/system/bin/sh
# trip_kprobe.sh start [reads] | stop OUT_FILE
# Trace-only kprobes on the dynTj -> cpu-hw-trip write path. No control writes.
# "start reads" also probes the read side (trip_point_temp_show, dynamic_tj show).
T=/sys/kernel/tracing
I=$T/instances/eta_kp
EV="dtj_store settrip hwset hwset_ret trip_show dtj_show"
case "$1" in
start)
  echo 'p:eta/dtj_store mi_thermal_interface:thermal_dynamic_tj_store' >> $T/kprobe_events || exit 1
  echo 'p:eta/settrip thermal_zone_set_trip_temp temp=%x2:s32' >> $T/kprobe_events || exit 1
  echo 'p:eta/hwset qti_dynamic_hw_trip:qcom_dynamic_hw_set_trip_temp temp=%x2:s32' >> $T/kprobe_events || exit 1
  echo "r:eta/hwset_ret qti_dynamic_hw_trip:qcom_dynamic_hw_set_trip_temp ret=\$retval:s32" >> $T/kprobe_events || exit 1
  if [ "$2" = reads ]; then
    echo 'p:eta/trip_show trip_point_temp_show' >> $T/kprobe_events || exit 1
    echo 'p:eta/dtj_show mi_thermal_interface:thermal_dynamic_tj_show' >> $T/kprobe_events || exit 1
  fi
  mkdir -p $I; echo boot > $I/trace_clock; echo 4096 > $I/buffer_size_kb; : > $I/trace
  echo 1 > $I/events/eta/enable; echo 1 > $I/tracing_on
  echo started;;
stop)
  echo 0 > $I/tracing_on 2>/dev/null
  [ -n "$2" ] && cat $I/trace > "$2"
  echo 0 > $I/events/eta/enable 2>/dev/null
  rmdir $I 2>/dev/null
  for e in $EV; do grep -q "eta/$e " $T/kprobe_events && echo "-:eta/$e" >> $T/kprobe_events; done
  grep -c eta/ $T/kprobe_events; ls $T/instances;;
esac
