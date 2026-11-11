#!/system/bin/sh
# trip_guard_observe.sh OUT_DIR DURATION_S TARGET_mC [BACKOFF_S=6]
# Prototype guard for cpu-hw-trip-0/1 trip_point_0_temp. Watches at 2 Hz.
# On an overwrite by another writer it does NOT fight back immediately: it
# waits BACKOFF_S seconds, then reapplies once. If overwritten again within
# 10 s of a reapply, the backoff doubles (max 64 s); it resets after 60 s quiet.
# Original values are restored on exit. dynamic_tj is never written.
# Safety: restore and exit if any CPU sensor >= 104000 or battery >= 470.
OUT=$1; DUR=$2; TGT=$3; B0=${4:-6}; ABT=${ABORT_TJ:-104000}
[ "$ABT" -le 106000 ] || exit 2
case "$DUR" in ''|*[!0-9]*) exit 2;; esac
case "$TGT" in ''|*[!0-9]*) exit 2;; esac
case "$B0" in ''|*[!0-9]*) exit 2;; esac
[ "$TGT" -ge 80000 ] && [ "$TGT" -le 105000 ] || exit 2
mkdir -p "$OUT" || exit 1
L=$OUT/guard.log
TM=/sys/class/thermal/thermal_message
HT0=""; HT1=""; SENS=""
for z in /sys/class/thermal/thermal_zone*; do
  case "$(cat "$z/type")" in
    cpu-hw-trip-0) HT0=$z/trip_point_0_temp;;
    cpu-hw-trip-1) HT1=$z/trip_point_0_temp;;
    cpu-0-*|cpu-1-*|cpullc-*) SENS="$SENS $z/temp";;
  esac
done
[ -n "$HT0" ] && [ -n "$HT1" ] || { echo "no hw-trip" >> "$L"; exit 1; }
O0=$(cat "$HT0"); O1=$(cat "$HT1")
up() { cut -d. -f1 /proc/uptime; }
now() { echo "$(cut -d' ' -f1 /proc/uptime) $(date +%T)"; }
ctx() { echo "dyntj=$(cat $TM/dynamic_tj) sconfig=$(cat $TM/sconfig) screen=$(cat $TM/screen_state) usb=$(cat /sys/class/power_supply/usb/online) mitd=$(pidof mi_thermald)"; }
apply() { echo "$TGT" > "$HT0" 2>>"$OUT/write.err"; echo "$TGT" > "$HT1" 2>>"$OUT/write.err"; }
restore() {
  echo "$O0" > "$HT0"; echo "$O1" > "$HT1"
  echo "$(now) RESTORE ht=$(cat "$HT0")/$(cat "$HT1") $(ctx)" >> "$L"
  sh /data/local/tmp/eta/trip_kprobe.sh stop "$OUT/kprobe.txt" >> "$OUT/kprobe.stop" 2>&1
}
trap 'restore; exit 0' INT TERM HUP
sh /data/local/tmp/eta/trip_kprobe.sh start reads > "$OUT/kprobe.start" 2>&1
echo "$(now) START orig=$O0/$O1 target=$TGT dur=$DUR backoff=$B0 abort_tj=$ABT $(ctx)" >> "$L"
apply
echo "$(now) SET ht=$(cat "$HT0")/$(cat "$HT1") $(ctx)" >> "$L"
END=$(( $(up) + DUR ))
PC=""; HB=0; N=0; R=0; BO=$B0; PEND=0; DUE=0; LASTAPPLY=$(up); LASTOW=0
while [ "$(up)" -lt "$END" ]; do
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
  m=0; for p in $SENS; do read -r v < "$p"; [ "$v" -gt "$m" ] && m=$v; done
  bt=$(cat /sys/class/power_supply/battery/temp)
  if [ "$m" -ge "$ABT" ] || [ "$bt" -ge 470 ]; then
    echo "$(now) ABORT cpu_max=$m batt=$bt" >> "$L"; restore; exit 0
  fi
  HB=$((HB+1)); [ $((HB % 60)) = 0 ] && echo "$(now) HB cpu_max=$m batt=$bt overwrites=$N reapplies=$R" >> "$L"
  usleep 500000
done
restore
echo "$(now) END overwrites=$N reapplies=$R" >> "$L"
