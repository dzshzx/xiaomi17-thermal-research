#!/system/bin/sh
# lmh_step.sh v2 — one load step with fast per-sensor sampling.
# Usage: sh lmh_step.sh OUT_DIR LABEL CPUS KIND LOAD_S [PRE_S=3] [POST_S=10]
#   CPUS: comma list, e.g. 7 or 6,7 or 0,1,2,3,4
#   KIND: spin (shell busy loop) | sha (sha256sum /dev/zero) | idle
# Optional env (writes; restored on exit):
#   FIXF=<kHz>   pin policy6 min=max=FIXF from PRE start until load end
#   DYNTJ=<mC>   hold thermal_message/dynamic_tj at DYNTJ until step end (80000..105000);
#                mi_thermald propagates it to cpu-hw-trip-* and also GPU/NSP trips
#   HWTRIP=<mC>  hold cpu-hw-trip-0/1 trip_point_0_temp directly (80000..105000);
#                CPU only, dynamic_tj and other zones untouched
# Safety: aborts load if battery >= ABORT_BATT (0.1C, default 450),
#   USB online, or any CPU sensor >= ABORT_TJ (mC). ABORT_TJ defaults to
#   97000, or min(DYNTJ+2000, 106000) when DYNTJ is above 95000.
OUT=$1; LABEL=$2; CPUS=$3; KIND=$4; LOAD=$5; PRE=${6:-3}; POST=${7:-10}
[ -n "$OUT" ] && [ -n "$LABEL" ] && [ -n "$CPUS" ] && [ -n "$KIND" ] && [ -n "$LOAD" ] || { echo usage; exit 2; }
case "$LOAD" in ''|*[!0-9]*) exit 2;; esac
[ "$LOAD" -le 120 ] || exit 2
ABORT_BATT=${ABORT_BATT:-450}
case "${FIXF:-0}" in *[!0-9]*) exit 2;; esac
case "${DYNTJ:-0}" in *[!0-9]*) exit 2;; esac
case "${HWTRIP:-0}" in *[!0-9]*) exit 2;; esac
[ -n "$DYNTJ" ] && [ -n "$HWTRIP" ] && { echo "DYNTJ and HWTRIP are exclusive"; exit 2; }
if [ -n "$HWTRIP" ]; then [ "$HWTRIP" -ge 80000 ] && [ "$HWTRIP" -le 105000 ] || { echo "HWTRIP out of 80000..105000"; exit 2; }; fi
if [ -n "$DYNTJ" ]; then [ "$DYNTJ" -ge 80000 ] && [ "$DYNTJ" -le 105000 ] || { echo "DYNTJ out of 80000..105000"; exit 2; }; fi
if [ -z "$ABORT_TJ" ]; then
  ABORT_TJ=97000
  if [ -n "$DYNTJ" ] && [ "$DYNTJ" -gt 95000 ]; then ABORT_TJ=$((DYNTJ+2000)); [ "$ABORT_TJ" -gt 106000 ] && ABORT_TJ=106000; fi
  if [ -n "$HWTRIP" ] && [ "$HWTRIP" -gt 95000 ]; then ABORT_TJ=$((HWTRIP+2000)); [ "$ABORT_TJ" -gt 106000 ] && ABORT_TJ=106000; fi
fi
[ "$ABORT_TJ" -le 106000 ] || { echo "ABORT_TJ above 106000"; exit 2; }
D=$OUT/$LABEL
[ -e "$D" ] && { echo "exists $D"; exit 1; }
mkdir -p "$D" || exit 1
SAMPLER_CPU=${SAMPLER_CPU:-5}
SMASK=$(printf %x $((1<<SAMPLER_CPU)))
P6=/sys/devices/system/cpu/cpufreq/policy6
DTJ=/sys/devices/virtual/thermal/thermal_message/dynamic_tj
BATT=/sys/class/power_supply/battery/temp
USB=/sys/class/power_supply/usb/online
# scaling_min/max read back the aggregate of all QoS clients, not our own request;
# lmh_matrix.sh captures them once before any write and passes them in.
ORIG_MIN=${RESTORE_MIN:-$(cat $P6/scaling_min_freq)}; ORIG_MAX=${RESTORE_MAX:-$(cat $P6/scaling_max_freq)}; ORIG_DTJ=${RESTORE_DTJ:-$(cat $DTJ)}
TRIP1=""; HT0=""; HT1=""
for z in /sys/class/thermal/thermal_zone*; do
  case "$(cat "$z/type")" in cpu-hw-trip-0) HT0=$z/trip_point_0_temp;; cpu-hw-trip-1) HT1=$z/trip_point_0_temp; TRIP1=$z/temp;; esac
done
if [ -n "$HWTRIP" ]; then [ -n "$HT0" ] && [ -n "$HT1" ] || { echo "cpu-hw-trip zones not found"; exit 1; }; fi
ORIG_HT0=${RESTORE_HT0:-$(cat "$HT0" 2>/dev/null)}; ORIG_HT1=${RESTORE_HT1:-$(cat "$HT1" 2>/dev/null)}
LP=""
log() { echo "$(cut -d' ' -f1 /proc/uptime) $*" >> "$D/hold.log"; }

restore() {
  for p in $LP; do kill "$p" 2>/dev/null; done
  if [ -n "$FIXF" ]; then
    echo "$ORIG_MIN" > $P6/scaling_min_freq; echo "$ORIG_MAX" > $P6/scaling_max_freq
    log "restore policy6 min=$(cat $P6/scaling_min_freq) max=$(cat $P6/scaling_max_freq)"
  fi
  if [ -n "$DYNTJ" ]; then
    echo "$ORIG_DTJ" > $DTJ
    log "restore dyntj=$(cat $DTJ) trip1=$(cat "$TRIP1" 2>/dev/null)"
  fi
  if [ -n "$HWTRIP" ]; then
    echo "$ORIG_HT0" > "$HT0"; echo "$ORIG_HT1" > "$HT1"
    log "restore hwtrip=$(cat "$HT0")/$(cat "$HT1") dyntj=$(cat $DTJ)"
  fi
}
cleanup() { restore; FIXF=""; DYNTJ=""; HWTRIP=""; }
trap cleanup EXIT
trap 'cleanup; exit 130' INT TERM HUP

: > "$D/sensors.tsv"
for z in /sys/class/thermal/thermal_zone*; do
  IFS= read -r t < "$z/type" || continue
  case "$t" in cpu-1-*|cpullc-1-*) g=c1;; cpu-0-*|cpullc-0-*) g=c0;; *) continue;; esac
  printf '%s\t%s\t%s\n' "$g" "$t" "$z/temp" >> "$D/sensors.tsv"
done
C1P=$(awk -F'\t' '$1=="c1"{printf "%s ", $3}' "$D/sensors.tsv")
C0P=$(awk -F'\t' '$1=="c0"{printf "%s ", $3}' "$D/sensors.tsv")
C1N=$(awk -F'\t' '$1=="c1"{printf ",%s", $2}' "$D/sensors.tsv")
C0N=$(awk -F'\t' '$1=="c0"{printf ",%s", $2}' "$D/sensors.tsv")

TI=/sys/kernel/tracing/instances/eta_lmh
[ -d $TI ] || mkdir $TI
echo 0 > $TI/tracing_on
echo boot > $TI/trace_clock
echo 4096 > $TI/buffer_size_kb
: > $TI/trace
echo lmh_stats:thermal_hw_freq_limit > $TI/set_event
echo power:cpu_frequency_limits >> $TI/set_event
echo power:cpu_frequency >> $TI/set_event
echo 1 > $TI/tracing_on

{
  echo "label=$LABEL cpus=$CPUS kind=$KIND load_s=$LOAD pre_s=$PRE post_s=$POST sampler_cpu=$SAMPLER_CPU fixf=${FIXF:-none} dyntj=${DYNTJ:-none} hwtrip=${HWTRIP:-none} abort_tj=$ABORT_TJ abort_batt=$ABORT_BATT"
  echo "orig policy6_min=$ORIG_MIN policy6_max=$ORIG_MAX dyntj=$ORIG_DTJ trip1=$(cat "$TRIP1" 2>/dev/null) hwtrip0=$ORIG_HT0 hwtrip1=$ORIG_HT1"
  echo "usb=$(cat $USB) batt_temp=$(cat $BATT) cap=$(cat /sys/class/power_supply/battery/capacity) status=$(cat /sys/class/power_supply/battery/status)"
  echo "msm_cpu_max=$(cat /sys/kernel/msm_performance/parameters/cpu_max_freq 2>/dev/null)"
  sed 's/^/state./' /data/adb/xiaomi_charge_thermal/state.txt 2>/dev/null
  echo "uptime_start=$(cat /proc/uptime)"
} > "$D/meta.txt"

SAMP_DUR=$((PRE+LOAD+POST))
cat > "$D/.sampler.sh" <<EOF
end=\$(( \$(cut -d. -f1 /proc/uptime) + $SAMP_DUR + 1 ))
while :; do
  read u x < /proc/uptime
  s=\${u%%.*}; [ "\$s" -ge "\$end" ] && break
  m1=0; v1=""; for p in $C1P; do read v < \$p; v1="\$v1,\$v"; [ "\$v" -gt "\$m1" ] && m1=\$v; done
  m0=0; v0=""; for p in $C0P; do read v < \$p; v0="\$v0,\$v"; [ "\$v" -gt "\$m0" ] && m0=\$v; done
  read l0 < /sys/kernel/lmh_stats_0/dcvsh_freq_limit
  read l6 < /sys/kernel/lmh_stats_6/dcvsh_freq_limit
  read p0 < /sys/devices/system/cpu/cpufreq/policy0/scaling_max_freq
  read p6 < $P6/scaling_max_freq
  read f0 < /sys/devices/system/cpu/cpufreq/policy0/scaling_cur_freq
  read f6 < $P6/scaling_cur_freq
  read h6 < /sys/devices/system/cpu/cpu6/cpufreq/cpuinfo_cur_freq
  read h0 < /sys/devices/system/cpu/cpu0/cpufreq/cpuinfo_cur_freq
  read dt < $DTJ
  echo "\$u,\$m0,\$m1,\$l0,\$l6,\$p0,\$p6,\$f0,\$f6,\$h0,\$h6,\$dt\$v1\$v0"
  usleep 10000
done
EOF
echo "uptime,tj0_max,tj1_max,lmh0,lmh6,p0_max,p6_max,p0_cur,p6_cur,h0_cur,h6_cur,dyntj$C1N$C0N" > "$D/fast.csv"
taskset "$SMASK" sh "$D/.sampler.sh" >> "$D/fast.csv" 2>"$D/sampler.err" &
SP=$!
taskset "$SMASK" simpleperf stat -e cpu-cycles,instructions -a --per-core --interval 100 --duration $SAMP_DUR -o "$D/cycles.txt" >/dev/null 2>"$D/simpleperf.err" &
PP=$!

maxtj() { m=0; for p in $C1P $C0P; do read -r v < "$p"; [ "$v" -gt "$m" ] && m=$v; done; echo "$m"; }
enforce() {
  if [ -n "$FIXF" ]; then
    read -r a < $P6/scaling_max_freq; read -r b < $P6/scaling_min_freq
    if [ "$a" != "$FIXF" ] || [ "$b" != "$FIXF" ]; then
      echo "$FIXF" > $P6/scaling_max_freq; echo "$FIXF" > $P6/scaling_min_freq
      log "set policy6 was max=$a min=$b -> $(cat $P6/scaling_max_freq)/$(cat $P6/scaling_min_freq)"
    fi
  fi
  if [ -n "$DYNTJ" ]; then
    read -r a < $DTJ
    if [ "$a" != "$DYNTJ" ]; then
      echo "$DYNTJ" > $DTJ; log "set dyntj was=$a -> $(cat $DTJ) trip1=$(cat "$TRIP1" 2>/dev/null)"
    fi
  fi
  if [ -n "$HWTRIP" ]; then
    read -r a < "$HT0"; read -r b < "$HT1"
    if [ "$a" != "$HWTRIP" ] || [ "$b" != "$HWTRIP" ]; then
      echo "$HWTRIP" > "$HT0"; echo "$HWTRIP" > "$HT1"
      log "set hwtrip was=$a/$b -> $(cat "$HT0")/$(cat "$HT1") fw=$(cat "$TRIP1") dyntj=$(cat $DTJ)"
    fi
  fi
}
safe() {
  read -r b < $BATT; read -r u < $USB; t=$(maxtj)
  if [ "$b" -ge "$ABORT_BATT" ] || [ "$u" != 0 ] || [ "$t" -ge "$ABORT_TJ" ]; then
    log "ABORT batt=$b usb=$u tj=$t"; echo "ABORT batt=$b usb=$u tj=$t" >> "$D/meta.txt"; return 1
  fi
  return 0
}
hold_for() { # seconds; enforce at 10 Hz, safety check at 40 Hz
  n=$(( $1 * 10 )); i=0
  while [ $i -lt $n ]; do
    enforce
    j=0; while [ $j -lt 4 ]; do safe || return 1; usleep 25000; j=$((j+1)); done
    i=$((i+1))
  done
  return 0
}

ABORTED=0
hold_for "$PRE" || ABORTED=1
if [ $ABORTED = 0 ]; then
  [ -n "$TRIP1" ] && echo "pre_load trip1=$(cat "$TRIP1") dyntj=$(cat $DTJ) p6=$(cat $P6/scaling_min_freq)/$(cat $P6/scaling_max_freq)" >> "$D/meta.txt"
  echo "load_start=$(cat /proc/uptime)" >> "$D/meta.txt"
  IFS_SAVE=$IFS; IFS=,
  for c in $CPUS; do
    case "$KIND" in
      spin) taskset "$(printf %x $((1<<c)))" busybox timeout "$LOAD" sh -c 'while :; do :; done' & LP="$LP $!";;
      sha)  taskset "$(printf %x $((1<<c)))" busybox timeout "$LOAD" sha256sum /dev/zero >/dev/null & LP="$LP $!";;
      idle) :;;
    esac
  done
  IFS=$IFS_SAVE
  hold_for "$LOAD" || ABORTED=1
  for p in $LP; do kill "$p" 2>/dev/null; wait "$p" 2>/dev/null; done; LP=""
  echo "load_end=$(cat /proc/uptime)" >> "$D/meta.txt"
fi
# fixed-frequency pin ends with the load; dyntj is held through POST
if [ -n "$FIXF" ]; then
  echo "$ORIG_MIN" > $P6/scaling_min_freq; echo "$ORIG_MAX" > $P6/scaling_max_freq
  log "release policy6 min=$(cat $P6/scaling_min_freq) max=$(cat $P6/scaling_max_freq)"; FIXF=""
fi
if [ $ABORTED = 0 ]; then hold_for "$POST" || ABORTED=1; fi
cleanup
wait $SP 2>/dev/null
kill $PP 2>/dev/null; wait $PP 2>/dev/null
echo 0 > $TI/tracing_on
cat $TI/trace > "$D/trace.txt"
echo > $TI/set_event
echo "uptime_end=$(cat /proc/uptime) aborted=$ABORTED final policy6=$(cat $P6/scaling_min_freq)/$(cat $P6/scaling_max_freq) dyntj=$(cat $DTJ) hwtrip=$(cat "$HT0" 2>/dev/null)/$(cat "$HT1" 2>/dev/null)" >> "$D/meta.txt"
echo "DONE $D rows=$(($(wc -l < "$D/fast.csv")-1)) aborted=$ABORTED"
[ $ABORTED = 0 ]
