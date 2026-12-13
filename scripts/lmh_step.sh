#!/system/bin/sh
# lmh_step.sh v2 — 带高速分传感器采样的单次负载步进脚本。
# 用法：sh lmh_step.sh OUT_DIR LABEL CPUS KIND LOAD_S [PRE_S=3] [POST_S=10]
#   CPUS：逗号分隔的核号列表，如 7、6,7 或 0,1,2,3,4
#   KIND：spin（shell 忙等循环）| sha（sha256sum /dev/zero）| idle
# 可选环境变量（会写入节点，退出时恢复）：
#   FIXF=<kHz>   从 PRE 开始到负载结束将 policy6 的 min=max 固定为 FIXF
#   DYNTJ=<mC>   在步进结束前将 thermal_message/dynamic_tj 维持在 DYNTJ（80000..105000）；
#                mi_thermald 会将其同步到 cpu-hw-trip-* 以及 GPU/NSP 温控点
#   HWTRIP=<mC>  直接将 cpu-hw-trip-0/1 的 trip_point_0_temp 维持在目标值（80000..105000）；
#                仅影响 CPU，不触碰 dynamic_tj 及其他 thermal zone
# 安全保护：当电池温度 >= ABORT_BATT（0.1°C，默认 450）、USB 在线或任一 CPU 传感器 >= ABORT_TJ（m°C）时中止负载。
#   ABORT_TJ 默认为 97000，当 DYNTJ 高于 95000 时取 min(DYNTJ+2000, 106000)。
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
# scaling_min/max 读取的是所有 QoS 客户端汇总后的值，而非本脚本自己的请求；
# lmh_matrix.sh 会在任何写入前先捕获原始值并传入。
ORIG_MIN=${RESTORE_MIN-$(cat $P6/scaling_min_freq)}; ORIG_MAX=${RESTORE_MAX-$(cat $P6/scaling_max_freq)}; ORIG_DTJ=${RESTORE_DTJ-$(cat $DTJ)}
TRIP1=""; HT0=""; HT1=""
for z in /sys/class/thermal/thermal_zone*; do
  case "$(cat "$z/type")" in cpu-hw-trip-0) HT0=$z/trip_point_0_temp;; cpu-hw-trip-1) HT1=$z/trip_point_0_temp; TRIP1=$z/temp;; esac
done
if [ -n "$HWTRIP" ]; then [ -n "$HT0" ] && [ -n "$HT1" ] || { echo "cpu-hw-trip zones not found"; exit 1; }; fi
ORIG_HT0=${RESTORE_HT0-$(cat "$HT0" 2>/dev/null)}; ORIG_HT1=${RESTORE_HT1-$(cat "$HT1" 2>/dev/null)}
number() { case "$1" in ''|*[!0-9]*) return 1;; esac; [ "$1" -ge 0 ] 2>/dev/null; }
if [ -n "$FIXF" ]; then number "$ORIG_MIN" && number "$ORIG_MAX" || exit 1; fi
if [ -n "$DYNTJ" ]; then number "$ORIG_DTJ" || exit 1; fi
if [ -n "$HWTRIP" ]; then number "$ORIG_HT0" && number "$ORIG_HT1" || exit 1; fi
number "$ABORT_BATT" && number "$ABORT_TJ" || exit 2
LP=""; SP=""; PP=""; TI=""
log() { echo "$(cut -d' ' -f1 /proc/uptime) $*" >> "$D/hold.log"; }

# 按节点记录写入，检查失败或信号打断时只归还本轮动过的节点。
wrote_min=0 wrote_max=0 wrote_dtj=0 wrote_ht0=0 wrote_ht1=0
release_freq() {
  if [ "$wrote_min" = 1 ]; then echo "$ORIG_MIN" > "$P6/scaling_min_freq"; wrote_min=0; fi
  if [ "$wrote_max" = 1 ]; then echo "$ORIG_MAX" > "$P6/scaling_max_freq"; wrote_max=0; fi
}
restore() {
  for p in $LP; do kill "$p" 2>/dev/null; wait "$p" 2>/dev/null; done
  LP=""
  release_freq
  if [ "$wrote_dtj" = 1 ]; then
    echo "$ORIG_DTJ" > "$DTJ"
    wrote_dtj=0
    log "restore dyntj=$(cat $DTJ) trip1=$(cat "$TRIP1" 2>/dev/null)"
  fi
  if [ "$wrote_ht0" = 1 ]; then echo "$ORIG_HT0" > "$HT0"; wrote_ht0=0; fi
  if [ "$wrote_ht1" = 1 ]; then echo "$ORIG_HT1" > "$HT1"; wrote_ht1=0; fi
}
cleanup() {
  trap - EXIT
  trap '' INT TERM HUP
  restore
  for p in $SP $PP; do kill "$p" 2>/dev/null; wait "$p" 2>/dev/null; done
  if [ -n "$TI" ]; then
    echo 0 > "$TI/tracing_on"
    echo > "$TI/set_event"
  fi
}

core0="" core1=""
: > "$D/sensors.tsv"
for z in /sys/class/thermal/thermal_zone*; do
  IFS= read -r t < "$z/type" || continue
  case "$t" in
    cpu-1-*) core1=1; g=c1;;
    cpu-0-*) core0=1; g=c0;;
    cpullc-1-*) g=c1;;
    cpullc-0-*) g=c0;;
    *) continue;;
  esac
  printf '%s\t%s\t%s\n' "$g" "$t" "$z/temp" >> "$D/sensors.tsv"
done
C1P=$(awk -F'\t' '$1=="c1"{printf "%s ", $3}' "$D/sensors.tsv")
C0P=$(awk -F'\t' '$1=="c0"{printf "%s ", $3}' "$D/sensors.tsv")
C1N=$(awk -F'\t' '$1=="c1"{printf ",%s", $2}' "$D/sensors.tsv")
C0N=$(awk -F'\t' '$1=="c0"{printf ",%s", $2}' "$D/sensors.tsv")

maxtj() {
  [ -n "$core1" ] && [ -n "$core0" ] && [ -n "$C1P" ] && [ -n "$C0P" ] || return 1
  m=0
  for p in $C1P $C0P; do
    read -r v < "$p" && number "$v" || return 1
    [ "$v" -gt "$m" ] && m=$v
  done
  echo "$m"
}
safe() {
  if ! { read -r b < "$BATT" && number "$b" && read -r u < "$USB" && t=$(maxtj); }; then
    log "ABORT sensor"; echo "ABORT sensor" >> "$D/meta.txt"; return 1
  fi
  if [ "$b" -ge "$ABORT_BATT" ] || [ "$u" != 0 ] || [ "$t" -ge "$ABORT_TJ" ]; then
    log "ABORT batt=$b usb=$u tj=$t"; echo "ABORT batt=$b usb=$u tj=$t" >> "$D/meta.txt"; return 1
  fi
  return 0
}
safe || exit 1
trap cleanup EXIT
trap 'exit 130' INT TERM HUP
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

enforce() {
  if [ -n "$FIXF" ]; then
    read -r a < $P6/scaling_max_freq; read -r b < $P6/scaling_min_freq
    if [ "$a" != "$FIXF" ] || [ "$b" != "$FIXF" ]; then
      wrote_max=1; echo "$FIXF" > "$P6/scaling_max_freq" || exit 1
      wrote_min=1; echo "$FIXF" > "$P6/scaling_min_freq" || exit 1
      log "set policy6 was max=$a min=$b -> $(cat $P6/scaling_max_freq)/$(cat $P6/scaling_min_freq)"
    fi
  fi
  if [ -n "$DYNTJ" ]; then
    read -r a < $DTJ
    if [ "$a" != "$DYNTJ" ]; then
      wrote_dtj=1; echo "$DYNTJ" > "$DTJ" || exit 1
      log "set dyntj was=$a -> $(cat $DTJ) trip1=$(cat "$TRIP1" 2>/dev/null)"
    fi
  fi
  if [ -n "$HWTRIP" ]; then
    read -r a < "$HT0"; read -r b < "$HT1"
    if [ "$a" != "$HWTRIP" ] || [ "$b" != "$HWTRIP" ]; then
      wrote_ht0=1; echo "$HWTRIP" > "$HT0" || exit 1
      wrote_ht1=1; echo "$HWTRIP" > "$HT1" || exit 1
      log "set hwtrip was=$a/$b -> $(cat "$HT0")/$(cat "$HT1") fw=$(cat "$TRIP1") dyntj=$(cat $DTJ)"
    fi
  fi
}
hold_for() { # 参数为秒数；按 10 Hz 维持负载，按 40 Hz 做安全检查
  n=$(( $1 * 10 )); i=0
  while [ $i -lt $n ]; do
    j=0
    while [ "$j" -lt 4 ]; do
      safe || return 1
      if [ "$j" = 0 ]; then enforce; fi
      usleep 25000
      j=$((j+1))
    done
    i=$((i+1))
  done
  return 0
}

ABORTED=0
hold_for "$PRE" && safe || ABORTED=1
if [ $ABORTED = 0 ]; then
  [ -n "$TRIP1" ] && echo "pre_load trip1=$(cat "$TRIP1") dyntj=$(cat $DTJ) p6=$(cat $P6/scaling_min_freq)/$(cat $P6/scaling_max_freq)" >> "$D/meta.txt"
  echo "load_start=$(cat /proc/uptime)" >> "$D/meta.txt"
  for c in $(printf %s "$CPUS" | tr , " "); do
    number "$c" || exit 2
    case "$KIND" in
      spin) taskset "$(printf %x $((1<<c)))" busybox timeout "$LOAD" sh -c 'while :; do :; done' & LP="$LP $!";;
      sha)  taskset "$(printf %x $((1<<c)))" busybox timeout "$LOAD" sha256sum /dev/zero >/dev/null & LP="$LP $!";;
      idle) :;;
    esac
  done
  hold_for "$LOAD" || ABORTED=1
  for p in $LP; do kill "$p" 2>/dev/null; wait "$p" 2>/dev/null; done; LP=""
  echo "load_end=$(cat /proc/uptime)" >> "$D/meta.txt"
fi
# 固定频率在负载结束时解除；dyntj 会一直维持到 POST 阶段结束
if [ -n "$FIXF" ]; then
  release_freq
  log "release policy6 min=$(cat $P6/scaling_min_freq) max=$(cat $P6/scaling_max_freq)"; FIXF=""
fi
if [ $ABORTED = 0 ]; then hold_for "$POST" || ABORTED=1; fi
restore
FIXF=""; DYNTJ=""; HWTRIP=""
if [ "$ABORTED" = 1 ]; then kill "$SP" 2>/dev/null; fi
wait "$SP" 2>/dev/null; SP=""
kill "$PP" 2>/dev/null; wait "$PP" 2>/dev/null; PP=""
echo 0 > $TI/tracing_on
cat $TI/trace > "$D/trace.txt"
echo > $TI/set_event
TI=""
echo "uptime_end=$(cat /proc/uptime) aborted=$ABORTED final policy6=$(cat $P6/scaling_min_freq)/$(cat $P6/scaling_max_freq) dyntj=$(cat $DTJ) hwtrip=$(cat "$HT0" 2>/dev/null)/$(cat "$HT1" 2>/dev/null)" >> "$D/meta.txt"
echo "DONE $D rows=$(($(wc -l < "$D/fast.csv")-1)) aborted=$ABORTED"
[ $ABORTED = 0 ]
