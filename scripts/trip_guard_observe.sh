#!/system/bin/sh
# trip_guard_observe.sh OUT_DIR DURATION_S TARGET_mC [BACKOFF_S=6]
# cpu-hw-trip-0/1 trip_point_0_temp 的保护脚本原型，按 2 Hz 轮询监控。
# 被其他写入方覆盖时不立即抢写：先等待 BACKOFF_S 秒，再重新写入一次。
# 若在重新写入后 10 秒内再次被覆盖，退避时间翻倍（上限 64 秒）；连续稳定 60 秒后重置。
# 退出时恢复原始值，全程不写入 dynamic_tj。
# 安全保护：任一 CPU 传感器 >= 104000 或电池温度 >= 470 时恢复原值并退出。
OUT=$1; DUR=$2; TGT=$3; B0=${4:-6}; ABT=${ABORT_TJ:-104000}
[ "$ABT" -le 106000 ] || exit 2
case "$DUR" in ''|*[!0-9]*) exit 2;; esac
case "$TGT" in ''|*[!0-9]*) exit 2;; esac
case "$B0" in ''|*[!0-9]*) exit 2;; esac
[ "$TGT" -ge 80000 ] && [ "$TGT" -le 105000 ] || exit 2
mkdir -p "$OUT" || exit 1
L=$OUT/guard.log
TM=/sys/class/thermal/thermal_message
HT0=""; HT1=""; SENS=""; C0=""; C1=""
for z in /sys/class/thermal/thermal_zone*; do
  case "$(cat "$z/type")" in
    cpu-hw-trip-0) HT0=$z/trip_point_0_temp;;
    cpu-hw-trip-1) HT1=$z/trip_point_0_temp;;
    cpu-0-*) C0=1; SENS="$SENS $z/temp";;
    cpu-1-*) C1=1; SENS="$SENS $z/temp";;
    cpullc-*) SENS="$SENS $z/temp";;
  esac
done
[ -n "$HT0" ] && [ -n "$HT1" ] || { echo "no hw-trip" >> "$L"; exit 1; }
O0=$(cat "$HT0"); O1=$(cat "$HT1")
number() { case "$1" in ''|*[!0-9]*) return 1;; esac; [ "$1" -ge 0 ] 2>/dev/null; }
number "$O0" && number "$O1" && [ -n "$C0" ] && [ -n "$C1" ] || exit 1
check_temps() {
  m=0
  for p in $SENS; do
    read -r v < "$p" && number "$v" || return 1
    [ "$v" -gt "$m" ] && m=$v
  done
  bt=$(cat /sys/class/power_supply/battery/temp) && number "$bt" &&
    [ "$m" -lt "$ABT" ] && [ "$bt" -lt 470 ]
}
up() { cut -d. -f1 /proc/uptime; }
now() { echo "$(cut -d' ' -f1 /proc/uptime) $(date +%T)"; }
ctx() { echo "dyntj=$(cat $TM/dynamic_tj) sconfig=$(cat $TM/sconfig) screen=$(cat $TM/screen_state) usb=$(cat /sys/class/power_supply/usb/online) mitd=$(pidof mi_thermald)"; }
wrote0=0 wrote1=0
apply() {
  wrote0=1
  echo "$TGT" > "$HT0" 2>>"$OUT/write.err" || exit 1
  wrote1=1
  echo "$TGT" > "$HT1" 2>>"$OUT/write.err" || exit 1
}
restore() {
  trap - EXIT
  trap '' INT TERM HUP
  if [ "$wrote0" = 1 ]; then echo "$O0" > "$HT0"; fi
  if [ "$wrote1" = 1 ]; then echo "$O1" > "$HT1"; fi
  if [ "$wrote0" = 1 ] || [ "$wrote1" = 1 ]; then
    echo "$(now) RESTORE ht=$(cat "$HT0")/$(cat "$HT1") $(ctx)" >> "$L"
  fi
  sh /data/local/tmp/eta/trip_kprobe.sh stop "$OUT/kprobe.txt" >> "$OUT/kprobe.stop" 2>&1
}
check_temps || exit 1
trap restore EXIT
trap 'exit 130' INT TERM HUP
sh /data/local/tmp/eta/trip_kprobe.sh start reads > "$OUT/kprobe.start" 2>&1
echo "$(now) START orig=$O0/$O1 target=$TGT dur=$DUR backoff=$B0 abort_tj=$ABT $(ctx)" >> "$L"
check_temps || exit 1
apply
echo "$(now) SET ht=$(cat "$HT0")/$(cat "$HT1") $(ctx)" >> "$L"
END=$(( $(up) + DUR ))
PC=""; HB=0; N=0; R=0; BO=$B0; PEND=0; DUE=0; LASTAPPLY=$(up); LASTOW=0
while [ "$(up)" -lt "$END" ]; do
  check_temps || { echo "$(now) ABORT 温度失读或超限" >> "$L"; exit 1; }
  a=$(cat "$HT0"); b=$(cat "$HT1"); c=$(ctx); t=$(up)
  if [ "$PEND" = 0 ] && { [ "$a" != "$TGT" ] || [ "$b" != "$TGT" ]; }; then
    N=$((N+1))
    if [ $((t - LASTAPPLY)) -le 10 ] && [ "$N" -gt 1 ]; then BO=$((BO*2)); [ $BO -gt 64 ] && BO=64; fi
    PEND=1; DUE=$((t + BO)); LASTOW=$t
    echo "$(now) OVERWRITE#$N ht=$a/$b $c backoff=${BO}s" >> "$L"
  fi
  if [ "$PEND" = 1 ] && [ "$t" -ge "$DUE" ]; then
    apply; R=$((R+1)); PEND=0; LASTAPPLY=$t
    echo "$(now) REAPPLY#$R ht=$(cat "$HT0")/$(cat "$HT1")" >> "$L"
  fi
  if [ "$PEND" = 0 ] && [ "$BO" -gt "$B0" ] && [ $((t - LASTOW)) -ge 60 ]; then BO=$B0; echo "$(now) BACKOFF_RESET" >> "$L"; fi
  if [ "$c" != "$PC" ]; then echo "$(now) CTX $c ht=$a/$b" >> "$L"; PC=$c; fi
  HB=$((HB+1)); [ $((HB % 60)) = 0 ] && echo "$(now) HB cpu_max=$m batt=$bt overwrites=$N reapplies=$R" >> "$L"
  usleep 500000
done
restore
echo "$(now) END overwrites=$N reapplies=$R" >> "$L"
